package main

// provioctl import-provio-insight copies one PROViO user's analytics data from the
// PROViO database into the PROVIO "insight" schema of one merchant:
//
//	PROViO shopee.orders_detail   -> insight.orders_detail
//	PROViO public.costs           -> insight.costs (lookups matched by name/code)
//
//	provioctl import-provio-insight -list
//	    lists PROViO users that have analytics data
//	provioctl import-provio-insight -provio-user ID -merchant UUID [-dry-run]
//	    replaces the merchant's PROViO Insight data with the user's data
//
// The PROViO connection string is read from PROVIO_DATABASE_URL.

import (
	"PROVIO/api/internal/infrastructure/persistence/migrate"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

)

var provioOrderColumns = []string{
	"no_pesanan", "status_pesanan", "shipped_by_advance_fulfilment", "status_pembatalan_pengembalian", "no_resi",
	"opsi_pengiriman", "metode_pengiriman", "batas_kirim", "waktu_pengiriman_diatur", "waktu_pesanan_dibuat",
	"waktu_pembayaran", "waktu_pesanan_selesai", "metode_pembayaran", "sku_induk", "nama_produk",
	"nomor_referensi_sku", "nama_variasi", "harga_awal", "harga_setelah_diskon", "jumlah", "returned_quantity",
	"dibayar_pembeli", "total_diskon", "diskon_dari_penjual", "diskon_dari_shopee", "voucher_penjual",
	"voucher_shopee", "cashback_koin", "paket_diskon_flag", "paket_diskon_shopee", "paket_diskon_penjual",
	"potongan_koin_shopee", "diskon_kartu_kredit", "ongkir_dibayar_pembeli", "estimasi_potongan_ongkir",
	"ongkir_pengembalian", "perkiraan_ongkir", "total_pembayaran", "berat_produk_gram", "jumlah_produk_dipesan",
	"total_berat_gram", "username_pembeli", "nama_penerima", "no_telepon", "alamat_pengiriman", "kota",
	"provinsi", "catatan_pembeli", "catatan", "created_at", "allocated_processing_fee",
}

func importProvioInsight(args []string) error {
	fs := flag.NewFlagSet("import-provio-insight", flag.ExitOnError)
	list := fs.Bool("list", false, "list PROViO users with analytics data")
	provioUser := fs.Int64("provio-user", 0, "PROViO user ID to import")
	merchantID := fs.String("merchant", "", "PROVIO merchant ID that receives the data")
	dryRun := fs.Bool("dry-run", false, "count the rows without writing")
	_ = fs.Parse(args)

	provioDSN := os.Getenv("PROVIO_DATABASE_URL")
	if provioDSN == "" {
		return errors.New("PROVIO_DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	src, err := pgxpool.New(ctx, provioDSN)
	if err != nil {
		return fmt.Errorf("connect PROViO: %w", err)
	}
	defer src.Close()

	if *list {
		return listProvioUsers(ctx, src)
	}
	var merchant pgtype.UUID
	if *provioUser <= 0 || merchant.Scan(strings.TrimSpace(*merchantID)) != nil {
		return errors.New("-provio-user and a valid -merchant UUID are required (or use -list)")
	}

	PROVIODSN := os.Getenv("PROVIO_DATABASE_URL")
	if PROVIODSN == "" {
		return errors.New("PROVIO_DATABASE_URL is required")
	}
	dst, err := pgxpool.New(ctx, PROVIODSN)
	if err != nil {
		return fmt.Errorf("connect PROVIO: %w", err)
	}
	defer dst.Close()
	if err := migrate.ApplyOnStartup(ctx, PROVIODSN, slog.Default()); err != nil {
		return err
	}
	var merchantName string
	if err := dst.QueryRow(ctx, `SELECT name FROM merchants WHERE id = $1`, merchant).Scan(&merchantName); err != nil {
		return fmt.Errorf("merchant %s not found: %w", *merchantID, err)
	}

	orders, err := readRows(ctx, src, "shopee.orders_detail", provioOrderColumns, *provioUser)
	if err != nil {
		return err
	}
	costs, err := readProvioCosts(ctx, src, *provioUser)
	if err != nil {
		return err
	}
	fmt.Printf("PROViO user %d -> merchant %q (%s)\n  orders: %d\n  costs: %d\n",
		*provioUser, merchantName, *merchantID, len(orders), len(costs))
	if *dryRun {
		fmt.Println("dry run: nothing written")
		return nil
	}

	tx, err := dst.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, table := range []string{"orders_detail", "costs"} {
		if _, err := tx.Exec(ctx, "DELETE FROM insight."+table+" WHERE merchant_id = $1", merchant); err != nil {
			return fmt.Errorf("clear insight.%s: %w", table, err)
		}
	}
	if err := copyRows(ctx, tx, "orders_detail", provioOrderColumns, orders, merchant); err != nil {
		return err
	}
	for _, c := range costs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO insight.costs (merchant_id, name, category_id, calculation_type_id, cost_source_type_id,
			                           value, notes, is_active, created_at, updated_at, value_type)
			SELECT $1, $2, cat.id, ct.id, cst.id, $6, $7, $8, $9, $10, $11
			FROM insight.cost_categories cat
			JOIN insight.calculation_types ct ON ct.code = $4
			LEFT JOIN insight.cost_source_types cst ON cst.code = $5
			WHERE cat.name = $3`,
			merchant, c.name, c.category, c.calcType, c.sourceType, c.value, c.notes, c.isActive, c.createdAt, c.updatedAt, c.valueType); err != nil {
			return fmt.Errorf("insert cost %q: %w", c.name, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Println("imported. Restart the API (or upload again) to clear its analytics cache.")
	return nil
}

func listProvioUsers(ctx context.Context, src *pgxpool.Pool) error {
	rows, err := src.Query(ctx, `
		WITH ids AS (
			SELECT user_id FROM shopee.orders_detail UNION SELECT user_id FROM shopee.ads_performance
			UNION SELECT user_id FROM shopee.product_cost UNION SELECT user_id FROM public.costs
		)
		SELECT ids.user_id, COALESCE(u.email, ''),
		       (SELECT count(*) FROM shopee.orders_detail o WHERE o.user_id = ids.user_id),
		       (SELECT count(*) FROM shopee.ads_performance a WHERE a.user_id = ids.user_id),
		       (SELECT count(*) FROM shopee.product_cost p WHERE p.user_id = ids.user_id),
		       (SELECT count(*) FROM public.costs c WHERE c.user_id = ids.user_id)
		FROM ids LEFT JOIN public.users u ON u.id = ids.user_id
		WHERE ids.user_id IS NOT NULL
		ORDER BY ids.user_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	fmt.Printf("%-8s %-36s %8s %6s %9s %6s\n", "USER", "EMAIL", "ORDERS", "ADS", "PRODUCTS", "COSTS")
	for rows.Next() {
		var id, orders, ads, products, costs int64
		var email string
		if err := rows.Scan(&id, &email, &orders, &ads, &products, &costs); err != nil {
			return err
		}
		fmt.Printf("%-8d %-36s %8d %6d %9d %6d\n", id, email, orders, ads, products, costs)
	}
	return rows.Err()
}

func readRows(ctx context.Context, src *pgxpool.Pool, table string, columns []string, userID int64) ([][]any, error) {
	rows, err := src.Query(ctx, "SELECT "+strings.Join(columns, ", ")+" FROM "+table+" WHERE user_id = $1 ORDER BY id", userID)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", table, err)
	}
	defer rows.Close()
	var out [][]any
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", table, err)
		}
		out = append(out, vals)
	}
	return out, rows.Err()
}

func copyRows(ctx context.Context, tx pgx.Tx, table string, columns []string, rows [][]any, merchant pgtype.UUID) error {
	if len(rows) == 0 {
		return nil
	}
	withMerchant := make([][]any, len(rows))
	for i, r := range rows {
		withMerchant[i] = append(append([]any{}, r...), merchant)
	}
	cols := append(append([]string{}, columns...), "merchant_id")
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"insight", table}, cols, pgx.CopyFromRows(withMerchant))
	if err != nil {
		return fmt.Errorf("copy insight.%s: %w", table, err)
	}
	fmt.Printf("  copied %d rows into insight.%s\n", n, table)
	return nil
}

type provioCost struct {
	name, category, calcType, valueType string
	sourceType, notes                   *string
	value                               pgtype.Numeric
	isActive                            *bool
	createdAt, updatedAt                pgtype.Timestamp
}

func readProvioCosts(ctx context.Context, src *pgxpool.Pool, userID int64) ([]provioCost, error) {
	rows, err := src.Query(ctx, `
		SELECT c.name, cat.name, ct.code, cst.code, c.value, c.notes, c.is_active, c.created_at, c.updated_at,
		       COALESCE(c.value_type, 'amount')
		FROM public.costs c
		JOIN public.cost_categories cat ON cat.id = c.category_id
		JOIN public.calculation_types ct ON ct.id = c.calculation_type_id
		LEFT JOIN public.cost_source_types cst ON cst.id = c.cost_source_type_id
		WHERE c.user_id = $1
		ORDER BY c.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("read public.costs: %w", err)
	}
	defer rows.Close()
	var out []provioCost
	for rows.Next() {
		var c provioCost
		if err := rows.Scan(&c.name, &c.category, &c.calcType, &c.sourceType, &c.value, &c.notes, &c.isActive,
			&c.createdAt, &c.updatedAt, &c.valueType); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
