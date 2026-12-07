package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/ports/repositories"
)

func TestWritePurchaseErrorShowsRuleMessage(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
		msg    string
	}{
		{fmt.Errorf("%w: pilih supplier", apperr.ErrInvalidInput), http.StatusBadRequest, "invalid_input", "pilih supplier"},
		{fmt.Errorf("%w: PO-202612-0001 berstatus APPROVED dan tidak bisa diedit lagi", repositories.ErrPrecondition),
			http.StatusConflict, "precondition_failed", "PO-202612-0001 berstatus APPROVED dan tidak bisa diedit lagi"},
		{repositories.ErrNotFound, http.StatusNotFound, "not_found", "resource not found"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		writePurchaseError(rec, c.err)
		var body struct {
			Error struct{ Code, Message string } `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if rec.Code != c.status || body.Error.Code != c.code || body.Error.Message != c.msg {
			t.Errorf("%v -> %d %+v", c.err, rec.Code, body.Error)
		}
	}
}
