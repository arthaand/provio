// Package runtimeguard enforces fail-closed startup configuration invariants in
// production environments (OWASP A02/A05 & ISO/IEC 27001:2022 A.8.9 / A.8.24 SEC-06).
package runtimeguard

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInsecureProductionConfig = errors.New("runtimeguard: insecure production configuration refused at startup")
	kvSSLModePattern            = regexp.MustCompile(`(?i)(?:^|\s)sslmode\s*=\s*([^\s']+|'[^']*')`)
)

// IsProduction reports whether SENTRIX_ENV, APP_ENV, GO_ENV, or ENVIRONMENT
// designates a production deployment ("production" or "prod").
func IsProduction() bool {
	for _, key := range []string{"SENTRIX_ENV", "APP_ENV", "GO_ENV", "ENVIRONMENT"} {
		v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
		if v == "production" || v == "prod" {
			return true
		}
	}
	return false
}

// EnforceAuthEncryptionDefault ensures SENTRIX_AUTH_REQUIRE_ENCRYPTION=true is active
// in process environment when unset (and unconditionally in production).
func EnforceAuthEncryptionDefault() {
	cur := strings.ToLower(strings.TrimSpace(os.Getenv("SENTRIX_AUTH_REQUIRE_ENCRYPTION")))
	if cur == "" || IsProduction() {
		if cur != "false" && cur != "0" {
			_ = os.Setenv("SENTRIX_AUTH_REQUIRE_ENCRYPTION", "true")
		}
	}
}

func extractSSLMode(dsn string) string {
	trimmed := strings.TrimSpace(dsn)
	if strings.HasPrefix(strings.ToLower(trimmed), "postgres://") || strings.HasPrefix(strings.ToLower(trimmed), "postgresql://") {
		if u, err := url.Parse(trimmed); err == nil {
			return strings.ToLower(strings.TrimSpace(u.Query().Get("sslmode")))
		}
	}
	if m := kvSSLModePattern.FindStringSubmatch(trimmed); len(m) == 2 {
		return strings.ToLower(strings.Trim(m[1], "'\" "))
	}
	return ""
}

// ValidateDatabaseTLS ensures a PostgreSQL DSN enforces encrypted transport
// (sslmode=require, verify-ca, or verify-full) and parses with a non-nil TLSConfig.
func ValidateDatabaseTLS(dsn string) error {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" {
		return fmt.Errorf("%w: SENTRIX_DATABASE_URL wajib disetel di lingkungan produksi", ErrInsecureProductionConfig)
	}
	sslMode := extractSSLMode(trimmed)
	switch sslMode {
	case "require", "verify-ca", "verify-full":
		// approved encrypted TLS modes
	case "":
		return fmt.Errorf("%w: SENTRIX_DATABASE_URL wajib menetapkan sslmode=verify-full (atau require/verify-ca) di produksi", ErrInsecureProductionConfig)
	default:
		return fmt.Errorf("%w: PostgreSQL sslmode=%q tidak diizinkan di produksi (wajib require, verify-ca, atau verify-full)", ErrInsecureProductionConfig, sslMode)
	}

	cfg, err := pgxpool.ParseConfig(trimmed)
	if err != nil {
		return fmt.Errorf("%w: SENTRIX_DATABASE_URL tidak valid: %v", ErrInsecureProductionConfig, err)
	}
	if cfg.ConnConfig == nil || cfg.ConnConfig.TLSConfig == nil {
		return fmt.Errorf("%w: PostgreSQL TLSConfig tidak aktif untuk SENTRIX_DATABASE_URL di produksi", ErrInsecureProductionConfig)
	}
	return nil
}

// ValidateAPIRuntime enforces mandatory security invariants for cmd/api startup (SEC-02 & SEC-06):
//   - Forces SENTRIX_AUTH_REQUIRE_ENCRYPTION=true by default.
//   - In production (SENTRIX_ENV=production): fatally rejects SENTRIX_COOKIE_SECURE=false,
//     SENTRIX_AUTH_REQUIRE_ENCRYPTION=false, or non-TLS PostgreSQL connections.
func ValidateAPIRuntime(cookieSecure bool, databaseURL string) error {
	rawEnc := strings.ToLower(strings.TrimSpace(os.Getenv("SENTRIX_AUTH_REQUIRE_ENCRYPTION")))
	if rawEnc == "" {
		_ = os.Setenv("SENTRIX_AUTH_REQUIRE_ENCRYPTION", "true")
		rawEnc = "true"
	}

	if !IsProduction() {
		return nil
	}

	if !cookieSecure {
		return fmt.Errorf("%w: SENTRIX_COOKIE_SECURE=true wajib aktif saat mode produksi", ErrInsecureProductionConfig)
	}
	if rawEnc != "true" && rawEnc != "1" {
		return fmt.Errorf("%w: SENTRIX_AUTH_REQUIRE_ENCRYPTION=true wajib aktif saat mode produksi", ErrInsecureProductionConfig)
	}
	return ValidateDatabaseTLS(databaseURL)
}

// ValidateWorkerRuntime enforces PostgreSQL TLS in production for cmd/worker (SEC-06).
func ValidateWorkerRuntime(databaseURL string) error {
	if !IsProduction() {
		return nil
	}
	return ValidateDatabaseTLS(databaseURL)
}
