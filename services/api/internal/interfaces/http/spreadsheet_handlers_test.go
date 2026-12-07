package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestSanitizeSpreadsheetCell(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"SKU-100", "SKU-100"},
		{"-150", "-150"},
		{"12500.50", "12500.50"},
		{"=CMD|' /C calc'!A0", "'=CMD|' /C calc'!A0"},
		{"+SUM(A1:A2)", "'+SUM(A1:A2)"},
		{"-1+1", "'-1+1"},
		{"@SUM(1,2)", "'@SUM(1,2)"},
		{"\t=1+1", "'\t=1+1"},
		{"  =HYPERLINK(\"https://evil.test\")", "'  =HYPERLINK(\"https://evil.test\")"},
	}
	for _, tc := range cases {
		if got := SanitizeSpreadsheetCell(tc.in); got != tc.want {
			t.Errorf("SanitizeSpreadsheetCell(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSpreadsheetParseAndExportXLSX(t *testing.T) {
	h := NewRouter(Deps{Identity: newTestService(t)})

	login := httptest.NewRecorder()
	h.ServeHTTP(login, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		loginBody(testEmail, testPassword, testMerchant)))
	cookie := sessionCookie(t, login)

	// 1. Build a real .xlsx workbook in memory and parse it via POST /api/v1/spreadsheets/parse
	wb := excelize.NewFile()
	_ = wb.SetCellValue("Sheet1", "A1", "SKU")
	_ = wb.SetCellValue("Sheet1", "B1", "HPP")
	_ = wb.SetCellValue("Sheet1", "A2", "SKU-HOODIE-01")
	_ = wb.SetCellValue("Sheet1", "B2", 135000)
	buf, err := wb.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	_ = wb.Close()

	parseBody, _ := json.Marshal(map[string]string{
		"filename":       "hpp-import.xlsx",
		"content_base64": base64.StdEncoding.EncodeToString(buf.Bytes()),
	})
	reqParse := httptest.NewRequest(http.MethodPost, "/api/v1/spreadsheets/parse", bytes.NewReader(parseBody))
	reqParse.Header.Set("Content-Type", "application/json")
	reqParse.AddCookie(cookie)
	recParse := httptest.NewRecorder()
	h.ServeHTTP(recParse, reqParse)
	if recParse.Code != http.StatusOK {
		t.Fatalf("parse xlsx failed: %d %s", recParse.Code, recParse.Body.String())
	}
	var parsed struct {
		RowCount int        `json:"row_count"`
		Rows     [][]string `json:"rows"`
		CSVText  string     `json:"csv_text"`
	}
	if err := json.Unmarshal(recParse.Body.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.RowCount != 2 || parsed.Rows[1][0] != "SKU-HOODIE-01" || !strings.Contains(parsed.CSVText, "SKU-HOODIE-01,135000") {
		t.Fatalf("unexpected parsed xlsx result: %+v", parsed)
	}

	// 2. Export XLSX via POST /api/v1/spreadsheets/export-xlsx sanitizes formula injection cells
	expBody, _ := json.Marshal(map[string]any{
		"filename":   "audit-export",
		"sheet_name": "Produk",
		"headers":    []string{"SKU", "Nama Produk"},
		"rows":       [][]string{{"SKU-01", "=HYPERLINK(\"http://evil.test\",\"Click\")"}},
	})
	reqExp := httptest.NewRequest(http.MethodPost, "/api/v1/spreadsheets/export-xlsx", bytes.NewReader(expBody))
	reqExp.Header.Set("Content-Type", "application/json")
	reqExp.AddCookie(cookie)
	recExp := httptest.NewRecorder()
	h.ServeHTTP(recExp, reqExp)
	if recExp.Code != http.StatusOK {
		t.Fatalf("export xlsx failed: %d %s", recExp.Code, recExp.Body.String())
	}
	var exported struct {
		Filename      string `json:"filename"`
		ContentBase64 string `json:"content_base64"`
	}
	if err := json.Unmarshal(recExp.Body.Bytes(), &exported); err != nil {
		t.Fatal(err)
	}
	rawOut, err := base64.StdEncoding.DecodeString(exported.ContentBase64)
	if err != nil {
		t.Fatal(err)
	}
	outWb, err := excelize.OpenReader(bytes.NewReader(rawOut))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = outWb.Close() }()
	cellVal, _ := outWb.GetCellValue("Produk", "B2")
	if !strings.HasPrefix(cellVal, "'=HYPERLINK") {
		t.Fatalf("expected formula-sanitized cell in exported xlsx, got %q", cellVal)
	}
}
