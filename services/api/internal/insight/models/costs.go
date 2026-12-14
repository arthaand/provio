package models

import "time"

type CostCategory struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	CreatedAt   *time.Time `json:"created_at"`
}

type CalculationType struct {
	ID          int64      `json:"id"`
	Code        string     `json:"code"`
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	CreatedAt   *time.Time `json:"created_at"`
}

type CostSourceType struct {
	ID          int64      `json:"id"`
	Code        string     `json:"code"`
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	IsActive    bool       `json:"is_active"`
	CreatedAt   *time.Time `json:"created_at"`
	UpdatedAt   *time.Time `json:"updated_at"`
}

type Cost struct {
	ID                  int64      `json:"id"`
	MerchantID          string     `json:"merchant_id"`
	SellerStoreID       *string    `json:"seller_store_id"`
	StoreCode           *string    `json:"store_code"`
	StoreName           *string    `json:"store_name"`
	Name                string     `json:"name"`
	CategoryID          int64      `json:"category_id"`
	CategoryName        string     `json:"category_name"` // Hasil Join
	CalculationTypeID   int64      `json:"calculation_type_id"`
	CalculationTypeName string     `json:"calculation_type_name"` // Hasil Join
	CostSourceTypeID    *int64     `json:"cost_source_type_id"`
	CostSourceTypeName  *string    `json:"cost_source_type_name"` // Hasil Join
	Value               float64    `json:"value"`
	ValueType           string     `json:"value_type"`
	TargetParentSKUs    []string   `json:"target_parent_skus"`
	Notes               *string    `json:"notes"`
	IsActive            bool       `json:"is_active"`
	CreatedAt           *time.Time `json:"created_at"`
	UpdatedAt           *time.Time `json:"updated_at"`
}
