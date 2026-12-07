package httpapi

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestRedirectPageIsBrandedEscapedAndCSPSafe(t *testing.T) {
	rec := httptest.NewRecorder()
	writeRedirectPage(rec, `/dashboard?a=1&b="x"`, redirectPage{
		Title: "Masuk ke PROViO", Badge: "Login berhasil", Heading: "Selamat datang di PROViO",
		Message: "Menyiapkan ruang kerja Anda…", LinkLabel: "Lanjutkan ke PROViO",
	})
	body := rec.Body.String()
	if out := os.Getenv("REDIRECT_PAGE_OUT"); out != "" {
		_ = os.WriteFile(out, rec.Body.Bytes(), 0o600)
	}

	if strings.Contains(body, "SENTRIX") || !strings.Contains(body, "Selamat datang di PROViO") {
		t.Fatal("page is not PROViO-branded")
	}
	if strings.Contains(body, `"x"`) || !strings.Contains(body, `/dashboard?a=1&amp;b=&#34;x&#34;`) {
		t.Fatalf("target not escaped: %s", body)
	}

	// The inline stylesheet must be the one the CSP hash allows.
	m := regexp.MustCompile(`(?s)<style>(.*?)</style>`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no stylesheet")
	}
	sum := sha256.Sum256([]byte(m[1]))
	want := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, want) || !strings.Contains(csp, "img-src data:") {
		t.Fatalf("CSP %q does not allow exactly this page", csp)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("page must not be cached")
	}
}

func TestRedirectPageWarningVariant(t *testing.T) {
	rec := httptest.NewRecorder()
	writeRedirectPage(rec, "/integrations?shopee_error=access_denied", redirectPage{Badge: "Otorisasi Shopee belum selesai", Warning: true})
	if !strings.Contains(rec.Body.String(), `class="badge warn"`) {
		t.Fatal("warning badge missing")
	}
}
