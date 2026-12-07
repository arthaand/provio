package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// PROViO Insight no longer takes file uploads (the ads CSV and Product Upload
// were removed): every unsafe request must be JSON, multipart included.
func TestInsightRejectsMultipartUploads(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := requireJSONForUnsafeMethods(ok)
	for _, path := range []string{"/api/v1/insight/product-cost/upload", "/api/v1/insight/ads/upload", "/api/v1/products"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Errorf("%s: status %d, want %d", path, rec.Code, http.StatusUnsupportedMediaType)
		}
	}
}
