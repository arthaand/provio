package channelintegration

import (
	"context"
	"fmt"
	"strings"
)

// UpdateSellerStoreInput edits an existing store. Nil fields are left unchanged.
type UpdateSellerStoreInput struct {
	SellerID           string
	StoreID            string
	StoreCode          *string
	StoreName          *string
	Description        *string
	InventoryMode      *string
	DefaultWarehouseID *string // "" clears the default warehouse
	Status             *string // ACTIVE | SUSPENDED
	LogoURL            *string // data:image/... URL; "" removes the logo
}

// maxStoreLogoChars caps the stored data URL (~290 KB image); the web app sends a <= 256px image.
const maxStoreLogoChars = 400_000

// validateStoreLogo accepts "" (no logo) or a base64 PNG/JPEG/WebP data URL within the size cap.
func validateStoreLogo(v string) error {
	if v == "" {
		return nil
	}
	if len(v) > maxStoreLogoChars {
		return fmt.Errorf("%w: logo is too large (max ~290 KB)", ErrInvalidInput)
	}
	for _, prefix := range []string{"data:image/png;base64,", "data:image/jpeg;base64,", "data:image/webp;base64,"} {
		if strings.HasPrefix(v, prefix) {
			return nil
		}
	}
	return fmt.Errorf("%w: logo must be a PNG, JPEG or WebP image", ErrInvalidInput)
}

// UpdateSellerStore validates and saves changes to one of the seller's stores.
func (s *Service) UpdateSellerStore(ctx context.Context, in UpdateSellerStoreInput) (SellerStore, error) {
	in.SellerID = strings.TrimSpace(in.SellerID)
	in.StoreID = strings.TrimSpace(in.StoreID)
	if in.SellerID == "" || in.StoreID == "" {
		return SellerStore{}, fmt.Errorf("%w: seller_id and store id are required", ErrInvalidInput)
	}
	if in.StoreCode != nil {
		v := strings.ToUpper(strings.TrimSpace(*in.StoreCode))
		if !storeCodePattern.MatchString(v) {
			return SellerStore{}, fmt.Errorf("%w: store_code must be 2..50 uppercase letters, digits, '-' or '_'", ErrInvalidInput)
		}
		in.StoreCode = &v
	}
	if in.StoreName != nil {
		v := strings.TrimSpace(*in.StoreName)
		if len(v) < 2 || len(v) > 200 {
			return SellerStore{}, fmt.Errorf("%w: store_name must be between 2 and 200 characters", ErrInvalidInput)
		}
		in.StoreName = &v
	}
	if in.Description != nil {
		v := strings.TrimSpace(*in.Description)
		if len(v) > 500 {
			return SellerStore{}, fmt.Errorf("%w: description must be at most 500 characters", ErrInvalidInput)
		}
		in.Description = &v
	}
	if in.InventoryMode != nil {
		v := strings.ToUpper(strings.TrimSpace(*in.InventoryMode))
		switch v {
		case "INHERIT_SELLER", "CENTRALIZED", "BY_STORE_WAREHOUSE":
		default:
			return SellerStore{}, fmt.Errorf("%w: invalid inventory_mode", ErrInvalidInput)
		}
		in.InventoryMode = &v
	}
	if in.DefaultWarehouseID != nil {
		v := strings.TrimSpace(*in.DefaultWarehouseID)
		in.DefaultWarehouseID = &v
	}
	if in.Status != nil {
		v := strings.ToUpper(strings.TrimSpace(*in.Status))
		if v != "ACTIVE" && v != "SUSPENDED" {
			return SellerStore{}, fmt.Errorf("%w: status must be ACTIVE or SUSPENDED", ErrInvalidInput)
		}
		in.Status = &v
	}
	if in.LogoURL != nil {
		v := strings.TrimSpace(*in.LogoURL)
		if err := validateStoreLogo(v); err != nil {
			return SellerStore{}, err
		}
		in.LogoURL = &v
	}
	return s.repo.UpdateSellerStore(ctx, in)
}

// DeleteSellerStoreResult summarizes a store deletion.
type DeleteSellerStoreResult struct {
	StoreCode       string `json:"store_code"`
	AccountsRemoved int    `json:"accounts_removed"`
	OrdersDeleted   int64  `json:"orders_deleted"`
	RecordsDeleted  int64  `json:"records_deleted"`
	RecordsDetached int64  `json:"records_detached"`
}

// DeleteSellerStore permanently deletes a store with its configuration and sales data (orders, payments,
// shipments, customers, offline transactions, finance/report rows). confirmCode must equal the store code.
func (s *Service) DeleteSellerStore(ctx context.Context, sellerID, storeID, confirmCode string) (DeleteSellerStoreResult, error) {
	sellerID = strings.TrimSpace(sellerID)
	storeID = strings.TrimSpace(storeID)
	if sellerID == "" || storeID == "" {
		return DeleteSellerStoreResult{}, fmt.Errorf("%w: seller_id and store id are required", ErrInvalidInput)
	}
	if strings.TrimSpace(confirmCode) == "" {
		return DeleteSellerStoreResult{}, fmt.Errorf("%w: type the store code to confirm", ErrInvalidInput)
	}
	return s.repo.DeleteSellerStore(ctx, sellerID, storeID, confirmCode)
}
