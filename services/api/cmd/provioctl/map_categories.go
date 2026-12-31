package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"PROVIO/api/internal/infrastructure/channeladapters"
	"PROVIO/api/internal/infrastructure/crypto"
	"PROVIO/api/internal/infrastructure/persistence/postgres"

	"github.com/jackc/pgx/v5/pgxpool"
)

// mapShopeeCategoriesCLI fills the platform default Shopee category of every
// PROViO category that has none, using Shopee's own category recommendation
// for the category name. It only reads from Shopee; existing mappings (default
// or a merchant's) are left alone. Run sync-marketplace-categories first.
//
//	provioctl map-shopee-categories [-dry-run]
func mapShopeeCategoriesCLI(args []string) error {
	fs := flag.NewFlagSet("map-shopee-categories", flag.ExitOnError)
	dry := fs.Bool("dry-run", false, "print the proposed mappings without saving")
	_ = fs.Parse(args)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	pool, err := postgres.Connect(ctx, os.Getenv("PROVIO_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	keys, err := crypto.ParseKeys(os.Getenv("PROVIO_CREDENTIAL_KEYS"))
	if err != nil {
		return err
	}
	vault, err := crypto.NewVault(os.Getenv("PROVIO_CREDENTIAL_ACTIVE_KEY"), keys)
	if err != nil {
		return err
	}
	repo := postgres.NewChannelIntegrationStore(pool, postgres.NewOAuthStore(pool), postgres.NewCredentialStore(pool, vault))
	svc := newChannelService(channeladapters.ShopeeEnvConfig(), repo, nil, nil)

	var merchantID, accountID string
	if err := pool.QueryRow(ctx, `
		SELECT ca.merchant_id::text, ca.id::text FROM commerce.channel_accounts ca
		JOIN commerce.sales_channels sc ON sc.id = ca.sales_channel_id
		WHERE sc.code = 'SHOPEE' AND ca.connection_status = 'CONNECTED'
		ORDER BY ca.last_synced_at DESC NULLS LAST LIMIT 1`).Scan(&merchantID, &accountID); err != nil {
		return fmt.Errorf("no connected Shopee store: %w", err)
	}
	cfg, shopAuth, err := svc.ShopeeAccess(ctx, merchantID, accountID)
	if err != nil {
		return err
	}
	cli, _, err := channeladapters.NewShopeeClient(cfg)
	if err != nil {
		return err
	}
	auth := channeladapters.ShopeeAuth(shopAuth)

	rows, err := pool.Query(ctx, `
		SELECT c.id::text, COALESCE(p.name, ''), c.name
		FROM inventory.product_categories c
		LEFT JOIN inventory.product_categories p ON p.id = c.parent_id
		WHERE c.is_active AND NOT EXISTS (
			SELECT 1 FROM inventory.category_channel_mappings m
			WHERE m.category_id = c.id AND m.channel_code = 'SHOPEE' AND m.merchant_id IS NULL)
		ORDER BY p.sort_order NULLS FIRST, c.sort_order`)
	if err != nil {
		return err
	}
	type cat struct{ id, parent, name string }
	var cats []cat
	for rows.Next() {
		var c cat
		if err := rows.Scan(&c.id, &c.parent, &c.name); err != nil {
			rows.Close()
			return err
		}
		cats = append(cats, c)
	}
	rows.Close()

	tree, err := loadShopeeTree(ctx, pool)
	if err != nil {
		return err
	}
	mapped, missed := 0, 0
	for _, c := range cats {
		label := c.name
		if c.parent != "" {
			label = c.parent + " > " + c.name
		}
		extID, path := pickShopeeCategory(ctx, c.name, c.parent, func(q string) int64 {
			id, err := cli.RecommendCategory(ctx, auth, q)
			time.Sleep(150 * time.Millisecond)
			if err != nil {
				return 0
			}
			return id
		}, tree)
		if extID == "" {
			missed++
			fmt.Printf("-  %-55s (no recommendation)\n", label)
			continue
		}
		mapped++
		fmt.Printf("✓  %-55s → %s\n", label, path)
		if *dry {
			continue
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO inventory.category_channel_mappings (merchant_id, category_id, channel_code, external_category_id, external_category_path)
			VALUES (NULL, $1::uuid, 'SHOPEE', $2, $3)
			ON CONFLICT (category_id, channel_code) WHERE merchant_id IS NULL DO NOTHING`, c.id, extID, path); err != nil {
			return err
		}
	}
	fmt.Printf("mapped %d, without recommendation %d, dry-run %v\n", mapped, missed, *dry)
	return nil
}

type shopeeNode struct {
	id, parent, name, path string
	leaf                   bool
}

type shopeeTree struct {
	byID     map[string]shopeeNode
	children map[string][]shopeeNode
	leaves   []shopeeNode
}

func loadShopeeTree(ctx context.Context, pool *pgxpool.Pool) (shopeeTree, error) {
	t := shopeeTree{byID: map[string]shopeeNode{}, children: map[string][]shopeeNode{}}
	rows, err := pool.Query(ctx, `SELECT external_id, parent_external_id, name, path, is_leaf
		FROM inventory.marketplace_categories WHERE channel_code = 'SHOPEE'`)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var n shopeeNode
		if err := rows.Scan(&n.id, &n.parent, &n.name, &n.path, &n.leaf); err != nil {
			return t, err
		}
		t.byID[n.id] = n
		t.children[n.parent] = append(t.children[n.parent], n)
		if n.leaf {
			t.leaves = append(t.leaves, n)
		}
	}
	if len(t.byID) == 0 {
		return t, fmt.Errorf("no Shopee categories cached: run sync-marketplace-categories first")
	}
	return t, rows.Err()
}

var categoryStopwords = map[string]bool{"lainnya": true, "dan": true, "untuk": true, "perlengkapan": true, "peralatan": true, "aksesoris": true}

// keyWords are the meaningful words of a category name, lowercased.
func keyWords(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if len([]rune(w)) >= 4 && !categoryStopwords[w] {
			out = append(out, w)
		}
	}
	return out
}

// sharesWord reports whether text has one of the words (or a word sharing
// its first five letters: "sprei"/"spreii", "kemeja"/"kemejas").
func sharesWord(text string, words []string) bool {
	for _, t := range keyWords(text) {
		for _, w := range words {
			a, b := []rune(t), []rune(w)
			n := 5
			if len(a) < n || len(b) < n {
				if t == w {
					return true
				}
				continue
			}
			if string(a[:n]) == string(b[:n]) {
				return true
			}
		}
	}
	return false
}

// otherLeaf is the "... Lainnya" leaf among a node's children, if any.
func (t shopeeTree) otherLeaf(parentID string) (shopeeNode, bool) {
	for _, c := range t.children[parentID] {
		if c.leaf && strings.HasSuffix(strings.ToLower(c.name), "lainnya") {
			return c, true
		}
	}
	return shopeeNode{}, false
}

// pickShopeeCategory chooses the Shopee leaf for a PROViO category:
//  1. Shopee's recommendation when its name matches the PROViO name;
//  2. else the "... Lainnya" leaf of the recommendation's parent when that
//     parent matches (a generic PROViO category gets the generic leaf);
//  3. else the shortest leaf path matching every word of the name,
//     preferring a "... Lainnya" leaf.
func pickShopeeCategory(_ context.Context, name, parent string, recommend func(string) int64, t shopeeTree) (string, string) {
	words := keyWords(name)
	if len(words) == 0 {
		words = keyWords(parent)
	}
	var rec shopeeNode
	for _, q := range []string{name, strings.TrimSpace(name + " " + parent)} {
		if n, ok := t.byID[strconv.FormatInt(recommend(q), 10)]; ok && n.leaf {
			rec = n
			break
		}
	}
	if rec.id != "" {
		if sharesWord(rec.name, words) {
			return rec.id, rec.path
		}
		if p, ok := t.byID[rec.parent]; ok && sharesWord(p.name, words) {
			if o, ok := t.otherLeaf(p.id); ok {
				return o.id, o.path
			}
		}
	}
	var best shopeeNode
	for _, l := range t.leaves {
		all := true
		for _, w := range words {
			if !sharesWord(l.path, []string{w}) {
				all = false
				break
			}
		}
		if !all {
			continue
		}
		other := strings.HasSuffix(strings.ToLower(l.name), "lainnya")
		bestOther := strings.HasSuffix(strings.ToLower(best.name), "lainnya")
		if best.id == "" || (other && !bestOther) || (other == bestOther && len(l.path) < len(best.path)) {
			best = l
		}
	}
	if best.id != "" {
		return best.id, best.path
	}
	if rec.id != "" {
		return rec.id, rec.path
	}
	return "", ""
}
