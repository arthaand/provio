package channelintegration

import (
	"context"
	"errors"
	"strings"
	"testing"

	"PROVIO/api/internal/infrastructure/providers/shopee"
)

func TestUpdateSellerStore(t *testing.T) {
	cfg := NewShopeeAppConfig(2009988, "shpk_test", ShopeeStaging, "https://partner.shopeemobile.com",
		"https://openplatform.sandbox.test-stable.shopee.sg", "http://localhost:5000/api/v1/integrations/shopee/callback",
		ShopeeAppLive, nil)
	signer, _ := shopee.NewSigner(cfg.PartnerID, cfg.PartnerKey)
	svc := NewService(cfg, newMemRepo(), stubShopee{signer: signer}, nil)
	ctx := context.Background()
	a, err := svc.CreateSellerStore(ctx, CreateSellerStoreInput{SellerID: "seller-1", StoreCode: "STR-A", StoreName: "Toko A"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateSellerStore(ctx, CreateSellerStoreInput{SellerID: "seller-1", StoreCode: "STR-B", StoreName: "Toko B"}); err != nil {
		t.Fatal(err)
	}
	str := func(v string) *string { return &v }

	got, err := svc.UpdateSellerStore(ctx, UpdateSellerStoreInput{SellerID: "seller-1", StoreID: a.ID, StoreName: str("  Toko A Baru  ")})
	if err != nil || got.StoreName != "Toko A Baru" || got.StoreCode != "STR-A" {
		t.Fatalf("rename: got %+v err %v", got, err)
	}
	if _, err := svc.UpdateSellerStore(ctx, UpdateSellerStoreInput{SellerID: "seller-1", StoreID: a.ID, StoreCode: str("str-b")}); !errors.Is(err, ErrStoreCodeConflict) {
		t.Fatalf("code clash: want ErrStoreCodeConflict, got %v", err)
	}
	if _, err := svc.UpdateSellerStore(ctx, UpdateSellerStoreInput{SellerID: "seller-1", StoreID: a.ID, Status: str("ARCHIVED")}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("status: want ErrInvalidInput, got %v", err)
	}
	if _, err := svc.UpdateSellerStore(ctx, UpdateSellerStoreInput{SellerID: "seller-2", StoreID: a.ID, StoreName: str("Bukan milikku")}); !errors.Is(err, ErrStoreNotFound) {
		t.Fatalf("other seller: want ErrStoreNotFound, got %v", err)
	}
	if _, err := svc.UpdateSellerStore(ctx, UpdateSellerStoreInput{SellerID: "seller-1", StoreID: a.ID, LogoURL: str("data:text/html;base64,PHNjcmlwdD4=")}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("non-image logo: want ErrInvalidInput, got %v", err)
	}
	if _, err := svc.UpdateSellerStore(ctx, UpdateSellerStoreInput{SellerID: "seller-1", StoreID: a.ID, LogoURL: str("data:image/png;base64," + strings.Repeat("A", maxStoreLogoChars))}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("huge logo: want ErrInvalidInput, got %v", err)
	}
	if _, err := svc.UpdateSellerStore(ctx, UpdateSellerStoreInput{SellerID: "seller-1", StoreID: a.ID, LogoURL: str("data:image/png;base64,iVBORw0KGgo=")}); err != nil {
		t.Fatalf("png logo: %v", err)
	}
	got, err = svc.UpdateSellerStore(ctx, UpdateSellerStoreInput{SellerID: "seller-1", StoreID: a.ID, Status: str("suspended")})
	if err != nil || got.Status != "SUSPENDED" {
		t.Fatalf("suspend: got %+v err %v", got, err)
	}
}
