package httpapi

import (
	"net/http"

	stockapp "PROVIO/api/internal/application/stock"
	"PROVIO/api/internal/ports/repositories"
)

type productEditDTO struct {
	Name          string `json:"name"`
	Brand         string `json:"brand"`
	Barcode       string `json:"barcode"`
	Category      string `json:"category"`
	Subcategory   string `json:"subcategory"`
	CategoryID    string `json:"category_id"`
	SubcategoryID string `json:"subcategory_id"`
	CategoryCode  string `json:"category_code"`
	UOM           string `json:"uom"`
	ImageURL      string `json:"image_url"`
	Status        string `json:"status"`
	Variants      []struct {
		ID          string            `json:"id"`
		Barcode     string            `json:"barcode"`
		ImageURL    string            `json:"image_url"`
		Attributes  map[string]string `json:"attributes"`
		Unit        string            `json:"unit"`
		WeightGrams *int              `json:"weight_grams"`
		LengthMM    *int              `json:"length_mm"`
		WidthMM     *int              `json:"width_mm"`
		HeightMM    *int              `json:"height_mm"`
	} `json:"variants"`
}

// updateProduct edits a Master SKU (PUT /api/v1/products/{productId}). SKU codes cannot be changed.
func (h *stockHandlers) updateProduct(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("productId")
	if !uuidPattern.MatchString(id) {
		writeError(w, http.StatusBadRequest, "validation_error", "productId must be a UUID")
		return
	}
	var req productEditDTO
	if !decodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	in := repositories.ProductUpdate{
		Name: req.Name, Brand: req.Brand, Barcode: req.Barcode, Category: req.Category,
		Subcategory: req.Subcategory, CategoryID: req.CategoryID, SubcategoryID: req.SubcategoryID,
		CategoryCode: req.CategoryCode, UOM: req.UOM, ImageURL: req.ImageURL, Status: req.Status,
	}
	for _, v := range req.Variants {
		in.Variants = append(in.Variants, repositories.VariantUpdate{
			ID: v.ID, Barcode: v.Barcode, ImageURL: v.ImageURL, Attributes: v.Attributes, Unit: v.Unit,
			WeightGrams: v.WeightGrams, LengthMM: v.LengthMM, WidthMM: v.WidthMM, HeightMM: v.HeightMM,
		})
	}
	prod, err := stockapp.UpdateProduct(r.Context(), h.svc, p.MerchantID, id, in)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, productJSON(prod))
}
