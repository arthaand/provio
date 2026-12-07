package runtimeguard

import (
	"errors"
	"os"
	"testing"
)

func TestValidateAPIRuntime_DevelopmentAllowsLocalDefaultsAndForcesAuthEncryption(t *testing.T) {
	t.Setenv("SENTRIX_ENV", "development")
	t.Setenv("APP_ENV", "")
	t.Setenv("SENTRIX_AUTH_REQUIRE_ENCRYPTION", "")

	err := ValidateAPIRuntime(false, "postgres://postgres:password@localhost:5432/provio-db?sslmode=disable")
	if err != nil {
		t.Fatalf("expected development config to pass, got %v", err)
	}
	if got := os.Getenv("SENTRIX_AUTH_REQUIRE_ENCRYPTION"); got != "true" {
		t.Fatalf("expected SENTRIX_AUTH_REQUIRE_ENCRYPTION forced to true when unset, got %q", got)
	}
}

func TestValidateAPIRuntime_ProductionFatalGuards(t *testing.T) {
	t.Setenv("SENTRIX_ENV", "production")
	t.Setenv("SENTRIX_AUTH_REQUIRE_ENCRYPTION", "true")

	const tlsDSN = "postgres://sentrix:secret@db.internal:5432/sentrix_prod?sslmode=require"

	// 1. Rejects cookie_secure=false in production
	if err := ValidateAPIRuntime(false, tlsDSN); !errors.Is(err, ErrInsecureProductionConfig) {
		t.Fatalf("expected fatal error when cookieSecure=false in production, got %v", err)
	}

	// 2. Rejects sslmode=disable, prefer, allow, or missing sslmode in production
	badDSNs := []string{
		"",
		"postgres://sentrix:secret@db.internal:5432/sentrix_prod",
		"postgres://sentrix:secret@db.internal:5432/sentrix_prod?sslmode=disable",
		"postgres://sentrix:secret@db.internal:5432/sentrix_prod?sslmode=prefer",
		"postgres://sentrix:secret@db.internal:5432/sentrix_prod?sslmode=allow",
		"host=db.internal port=5432 dbname=sentrix_prod user=sentrix sslmode=disable",
	}
	for _, bad := range badDSNs {
		if err := ValidateAPIRuntime(true, bad); !errors.Is(err, ErrInsecureProductionConfig) {
			t.Fatalf("expected fatal error for DSN %q in production, got %v", bad, err)
		}
		if err := ValidateWorkerRuntime(bad); !errors.Is(err, ErrInsecureProductionConfig) {
			t.Fatalf("expected worker fatal error for DSN %q in production, got %v", bad, err)
		}
	}

	// 3. Rejects SENTRIX_AUTH_REQUIRE_ENCRYPTION=false in production
	t.Setenv("SENTRIX_AUTH_REQUIRE_ENCRYPTION", "false")
	if err := ValidateAPIRuntime(true, tlsDSN); !errors.Is(err, ErrInsecureProductionConfig) {
		t.Fatalf("expected fatal error when SENTRIX_AUTH_REQUIRE_ENCRYPTION=false in production, got %v", err)
	}

	// 4. Passes when cookieSecure=true, SENTRIX_AUTH_REQUIRE_ENCRYPTION=true, and sslmode=require / verify-full
	t.Setenv("SENTRIX_AUTH_REQUIRE_ENCRYPTION", "true")
	for _, goodDSN := range []string{
		"postgres://sentrix:secret@db.internal:5432/sentrix_prod?sslmode=require",
		"postgres://sentrix:secret@db.internal:5432/sentrix_prod?sslmode=verify-full",
		"host=db.internal port=5432 dbname=sentrix_prod user=sentrix password=secret sslmode=require",
	} {
		if err := ValidateAPIRuntime(true, goodDSN); err != nil {
			t.Fatalf("expected valid production config (%s) to pass, got %v", goodDSN, err)
		}
		if err := ValidateWorkerRuntime(goodDSN); err != nil {
			t.Fatalf("expected valid worker production config (%s) to pass, got %v", goodDSN, err)
		}
	}
}
