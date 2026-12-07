package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/xuri/excelize/v2"
)

const (
	maxSpreadsheetJSONBytes = 12 << 20 // 12 MiB base64 JSON envelope (~8 MiB binary spreadsheet)
	maxSpreadsheetRawBytes  = 8 << 20  // 8 MiB raw spreadsheet limit
	maxSpreadsheetRows      = 10000
	maxSpreadsheetCols      = 64
)

var plainNumberPattern = regexp.MustCompile(`^[+-]?\d+(?:[.,]\d+)?$`)

// SanitizeSpreadsheetCell neutralizes CSV / Excel formula injection payloads
// (cells starting with '=', '+', '-', '@', '\t', '\r', or leading whitespace before
// a formula prefix) while preserving legitimate numeric literals (OWASP A03 / SEC-09).
func SanitizeSpreadsheetCell(raw string) string {
	if raw == "" {
		return ""
	}
	if plainNumberPattern.MatchString(strings.TrimSpace(raw)) {
		return raw
	}
	first := raw[0]
	if first == '=' || first == '+' || first == '-' || first == '@' || first == '\t' || first == '\r' {
		return "'" + raw
	}
	trimmed := strings.TrimLeft(raw, " ")
	if trimmed != "" {
		tf := trimmed[0]
		if tf == '=' || tf == '+' || tf == '-' || tf == '@' {
			return "'" + raw
		}
	}
	return raw
}

type spreadsheetHandlers struct{}

type parseSpreadsheetRequest struct {
	Filename      string `json:"filename"`
	ContentBase64 string `json:"content_base64"`
}

func (h *spreadsheetHandlers) parse(w http.ResponseWriter, r *http.Request) {
	if _, ok := requirePrincipal(w, r); !ok {
		return
	}
	var req parseSpreadsheetRequest
	if !decodeJSONLimit(w, r, &req, maxSpreadsheetJSONBytes) {
		return
	}
	b64 := strings.TrimSpace(req.ContentBase64)
	if idx := strings.Index(b64, "base64,"); idx >= 0 {
		b64 = b64[idx+7:]
	}
	if b64 == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "content_base64 wajib diisi")
		return
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(b64)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "berkas base64 tidak valid")
		return
	}
	if len(raw) == 0 || len(raw) > maxSpreadsheetRawBytes {
		writeError(w, http.StatusBadRequest, "file_too_large", "ukuran berkas spreadsheet melebihi batas 8 MiB")
		return
	}

	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(req.Filename)))
	isXLSX := ext == ".xlsx" || ext == ".xlsm" || (len(raw) >= 4 && bytes.Equal(raw[:4], []byte("PK\x03\x04")))

	var (
		sheetName string
		rows      [][]string
	)
	if isXLSX {
		sheetName, rows, err = parseXLSXBytes(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_xlsx", "gagal membaca berkas Excel (.xlsx): "+err.Error())
			return
		}
	} else {
		sheetName = "CSV"
		rows, err = parseDelimitedBytes(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_csv", "gagal membaca berkas teks/CSV: "+err.Error())
			return
		}
	}

	var csvBuf bytes.Buffer
	cw := csv.NewWriter(&csvBuf)
	for _, row := range rows {
		_ = cw.Write(row)
	}
	cw.Flush()

	writeJSON(w, http.StatusOK, map[string]any{
		"sheet_name": sheetName,
		"row_count":  len(rows),
		"rows":       rows,
		"csv_text":   strings.TrimRight(csvBuf.String(), "\r\n"),
	})
}

func parseXLSXBytes(raw []byte) (string, [][]string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(raw), excelize.Options{
		UnzipSizeLimit:    64 << 20, // 64 MiB anti-zip-bomb ceiling
		UnzipXMLSizeLimit: 32 << 20,
	})
	if err != nil {
		return "", nil, errors.New("format workbook tidak dikenali atau rusak")
	}
	defer func() { _ = f.Close() }()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return "", [][]string{}, nil
	}
	sheet := sheets[0]
	iter, err := f.Rows(sheet)
	if err != nil {
		return "", nil, errors.New("gagal membaca baris worksheet")
	}
	defer func() { _ = iter.Close() }()

	out := make([][]string, 0, 64)
	for iter.Next() {
		if len(out) >= maxSpreadsheetRows {
			return "", nil, errors.New("jumlah baris melebihi batas maksimum 10.000 baris")
		}
		cols, cErr := iter.Columns()
		if cErr != nil {
			return "", nil, errors.New("gagal membaca kolom worksheet")
		}
		if len(cols) > maxSpreadsheetCols {
			cols = cols[:maxSpreadsheetCols]
		}
		clean := make([]string, len(cols))
		nonEmpty := false
		for i, c := range cols {
			v := strings.TrimSpace(c)
			clean[i] = v
			if v != "" {
				nonEmpty = true
			}
		}
		if nonEmpty {
			out = append(out, clean)
		}
	}
	return sheet, out, nil
}

func parseDelimitedBytes(raw []byte) ([][]string, error) {
	// Strip UTF-8 BOM if present.
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	sample := string(raw[:min(len(raw), 2048)])
	comma := ','
	if strings.Count(sample, ";") > strings.Count(sample, ",") {
		comma = ';'
	} else if strings.Count(sample, "\t") > strings.Count(sample, ",") {
		comma = '\t'
	}

	r := csv.NewReader(bytes.NewReader(raw))
	r.Comma = comma
	r.FieldsPerRecord = -1
	r.LazyQuotes = true

	out := make([][]string, 0, 64)
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errors.New("format baris CSV tidak valid")
		}
		if len(out) >= maxSpreadsheetRows {
			return nil, errors.New("jumlah baris melebihi batas maksimum 10.000 baris")
		}
		if len(rec) > maxSpreadsheetCols {
			rec = rec[:maxSpreadsheetCols]
		}
		nonEmpty := false
		for i := range rec {
			rec[i] = strings.TrimSpace(rec[i])
			if rec[i] != "" {
				nonEmpty = true
			}
		}
		if nonEmpty {
			out = append(out, rec)
		}
	}
	return out, nil
}

type exportXLSXRequest struct {
	Filename  string     `json:"filename"`
	SheetName string     `json:"sheet_name"`
	Headers   []string   `json:"headers"`
	Rows      [][]string `json:"rows"`
}

func (h *spreadsheetHandlers) exportXLSX(w http.ResponseWriter, r *http.Request) {
	if _, ok := requirePrincipal(w, r); !ok {
		return
	}
	var req exportXLSXRequest
	if !decodeJSONLimit(w, r, &req, maxSpreadsheetJSONBytes) {
		return
	}
	if len(req.Rows) > maxSpreadsheetRows || len(req.Headers) > maxSpreadsheetCols {
		writeError(w, http.StatusBadRequest, "invalid_input", "jumlah baris/kolom melebihi batas ekspor")
		return
	}

	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	sheet := strings.TrimSpace(req.SheetName)
	if sheet == "" {
		sheet = "SENTRIX"
	}
	if len(sheet) > 31 {
		sheet = sheet[:31]
	}
	if sheet != "Sheet1" {
		_ = f.SetSheetName("Sheet1", sheet)
	}

	rowIdx := 1
	if len(req.Headers) > 0 {
		for colIdx, hdr := range req.Headers {
			cellRef, _ := excelize.CoordinatesToCellName(colIdx+1, rowIdx)
			_ = f.SetCellStr(sheet, cellRef, SanitizeSpreadsheetCell(hdr))
		}
		rowIdx++
	}
	for _, row := range req.Rows {
		if len(row) > maxSpreadsheetCols {
			row = row[:maxSpreadsheetCols]
		}
		for colIdx, val := range row {
			cellRef, _ := excelize.CoordinatesToCellName(colIdx+1, rowIdx)
			_ = f.SetCellStr(sheet, cellRef, SanitizeSpreadsheetCell(val))
		}
		rowIdx++
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "export_failed", "gagal membuat berkas Excel")
		return
	}
	fname := strings.TrimSpace(req.Filename)
	if fname == "" {
		fname = "sentrix-export.xlsx"
	} else if !strings.HasSuffix(strings.ToLower(fname), ".xlsx") {
		fname += ".xlsx"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"filename":       fname,
		"content_base64": base64.StdEncoding.EncodeToString(buf.Bytes()),
	})
}
