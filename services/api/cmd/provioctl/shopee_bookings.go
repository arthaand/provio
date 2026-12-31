package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"PROVIO/api/internal/infrastructure/channeladapters"
	"PROVIO/api/internal/infrastructure/crypto"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

// shopeeBookingsCLI prints the Shopee bookings ("Pesanan Kilat") of a connected
// shop as Shopee returns them. It only reads; nothing changes at Shopee.
//
//	provioctl shopee-bookings [-shop "Diamonic Mall"] [-days 14] [-sn SN1,SN2]
func shopeeBookingsCLI(args []string) error {
	fs := flag.NewFlagSet("shopee-bookings", flag.ExitOnError)
	shopName := fs.String("shop", "", "store name of the Shopee account (default: first connected)")
	days := fs.Int("days", 14, "days back to list (max 15)")
	sns := fs.String("sn", "", "booking_sn to read in detail, comma separated")
	doSync := fs.Bool("sync", false, "run the booking sync into PROViO's database instead of printing")
	param := fs.String("param", "", "print get_booking_shipping_parameter of this booking_sn (read only)")
	_ = fs.Parse(args)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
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

	var merchantID, accountID, name string
	if err := pool.QueryRow(ctx, `
		SELECT ca.merchant_id::text, ca.id::text, ca.store_name FROM commerce.channel_accounts ca
		JOIN commerce.sales_channels sc ON sc.id = ca.sales_channel_id
		WHERE sc.code = 'SHOPEE' AND ca.connection_status = 'CONNECTED' AND ($1 = '' OR ca.store_name ILIKE $1)
		ORDER BY ca.last_synced_at DESC NULLS LAST LIMIT 1`, *shopName).Scan(&merchantID, &accountID, &name); err != nil {
		return fmt.Errorf("no connected Shopee shop %q: %w", *shopName, err)
	}
	if *doSync {
		store := postgres.NewBookingStore(pool)
		if err := svc.WithShopeeBookings(store).SyncShopeeBookings(ctx, merchantID); err != nil {
			return err
		}
		views, err := store.ListBookings(ctx, merchantID, "")
		if err != nil {
			return err
		}
		counts := map[string]int{}
		for _, v := range views {
			counts[v.Status]++
		}
		fmt.Printf("synced: %d bookings stored, by status %v\n", len(views), counts)
		return nil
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
	bk := shopee.NewBookings(cli)
	fmt.Printf("shop: %s\n", name)
	if *param != "" {
		_, raw, err := bk.ShippingParameter(ctx, auth, *param)
		fmt.Printf("get_booking_shipping_parameter %s\nraw: %s\n", *param, truncateRunes(string(raw), 6000))
		return err
	}

	if *days < 1 || *days > 15 {
		*days = 14
	}
	to := time.Now().Unix()
	from := to - int64(*days)*86400
	found := map[string]bool{}
	for _, field := range []string{"create_time", "update_time"} {
		cursor := ""
		for page := 0; page < 10; page++ {
			rows, next, more, raw, err := bk.List(ctx, auth, field, from, to, 100, cursor)
			fmt.Printf("\n== get_booking_list %s page %d\nraw: %s\n", field, page+1, truncateRunes(string(raw), 3000))
			if err != nil {
				fmt.Printf("error: %v\n", err)
				break
			}
			for _, r := range rows {
				found[r.BookingSN] = true
			}
			if !more || next == "" {
				break
			}
			cursor = next
		}
	}
	list := []string{}
	for sn := range found {
		list = append(list, sn)
	}
	for _, sn := range strings.Split(*sns, ",") {
		if sn = strings.TrimSpace(sn); sn != "" && !found[sn] {
			list = append(list, sn)
		}
	}
	fmt.Printf("\nbookings found: %d\n", len(found))
	for i := 0; i < len(list); i += shopee.MaxBookingDetail {
		end := min(i+shopee.MaxBookingDetail, len(list))
		_, raw, err := bk.Detail(ctx, auth, list[i:end])
		fmt.Printf("\n== get_booking_detail %v\nraw: %s\n", list[i:end], truncateRunes(string(raw), 6000))
		if err != nil {
			fmt.Printf("error: %v\n", err)
		}
	}
	return nil
}
