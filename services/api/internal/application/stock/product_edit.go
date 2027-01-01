package stock

import (
	"context"
	"errors"
	"strings"

	"PROVIO/api/internal/ports/repositories"
)

// productUpdater is implemented by the PostgreSQL store.
type productUpdater interface {
	UpdateProduct(ctx context.Context, merchantID, productID string, in repositories.ProductUpdate) error
}

// UpdateProduct edits a master product and its variants (Master SKU > Edit). It is a package function,
// not a Service method, to keep Service within its size limit. SKU codes stay as they are.
func UpdateProduct(ctx context.Context, s *Service, merchantID, productID string, in repositories.ProductUpdate) (repositories.ProductView, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 300 {
		return repositories.ProductView{}, invalid("name must be 1-300 characters")
	}
	in.Brand = strings.TrimSpace(in.Brand)
	in.Barcode = strings.TrimSpace(in.Barcode)
	in.Category = strings.TrimSpace(in.Category)
	in.Subcategory = strings.TrimSpace(in.Subcategory)
	in.CategoryID = strings.TrimSpace(in.CategoryID)
	in.SubcategoryID = strings.TrimSpace(in.SubcategoryID)
	in.CategoryCode = strings.ToUpper(strings.TrimSpace(in.CategoryCode))
	in.UOM = strings.ToUpper(strings.TrimSpace(in.UOM))
	in.ImageURL = strings.TrimSpace(in.ImageURL)
	if len(in.Brand) > 120 || len(in.Barcode) > 100 || len(in.UOM) > 20 {
		return repositories.ProductView{}, invalid("brand, barcode or unit is too long")
	}
	if len(in.ImageURL) > 2048 || (in.ImageURL != "" && !strings.HasPrefix(in.ImageURL, "https://") && !strings.HasPrefix(in.ImageURL, "http://")) {
		return repositories.ProductView{}, invalid("image_url must be an http(s) URL")
	}
	if in.UOM == "" {
		in.UOM = "PCS"
	}
	switch in.Status = strings.ToUpper(strings.TrimSpace(in.Status)); in.Status {
	case "":
		in.Status = "ACTIVE"
	case "DRAFT", "ACTIVE", "INACTIVE":
	default:
		return repositories.ProductView{}, invalid("status must be DRAFT, ACTIVE or INACTIVE")
	}
	if len(in.Variants) > maxVariants {
		return repositories.ProductView{}, invalid("a product has at most %d variants", maxVariants)
	}
	for i := range in.Variants {
		v := &in.Variants[i]
		v.ID = strings.TrimSpace(v.ID)
		v.Barcode = strings.TrimSpace(v.Barcode)
		v.ImageURL = strings.TrimSpace(v.ImageURL)
		if v.ID == "" {
			return repositories.ProductView{}, invalid("variant %d: id is required", i+1)
		}
		if len(v.ImageURL) > 2048 || (v.ImageURL != "" && !strings.HasPrefix(v.ImageURL, "https://") && !strings.HasPrefix(v.ImageURL, "http://")) {
			return repositories.ProductView{}, invalid("variant %d: image_url must be an http(s) URL", i+1)
		}
		if v.Unit == "" {
			v.Unit = in.UOM
		}
		if len(v.Attributes) > maxAttributes {
			return repositories.ProductView{}, invalid("variant %d: at most %d attributes", i+1, maxAttributes)
		}
		for k, val := range v.Attributes {
			if k == "" || len(k) > 50 || len(val) > 100 {
				return repositories.ProductView{}, invalid("variant %d: attribute names 1-50 and values up to 100 characters", i+1)
			}
		}
		for _, d := range []*int{v.WeightGrams, v.LengthMM, v.WidthMM, v.HeightMM} {
			if d != nil && *d < 0 {
				return repositories.ProductView{}, invalid("variant %d: weight and dimensions cannot be negative", i+1)
			}
		}
	}
	u, ok := s.master.(productUpdater)
	if !ok {
		return repositories.ProductView{}, errors.New("product editing is not available")
	}
	if err := u.UpdateProduct(ctx, merchantID, productID, in); err != nil {
		return repositories.ProductView{}, err
	}
	return s.master.GetProduct(ctx, merchantID, productID)
}
