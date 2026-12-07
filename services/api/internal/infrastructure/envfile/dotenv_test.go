package envfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOptional(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	content := "# comment\nGOOGLE_CLIENT_ID=test-client-id\nexport QUOTED_VAL=\"hello world\"\nEXISTING_VAR=from-file\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	t.Setenv("EXISTING_VAR", "from-os")
	_ = os.Unsetenv("GOOGLE_CLIENT_ID")
	_ = os.Unsetenv("QUOTED_VAL")
	t.Cleanup(func() {
		_ = os.Unsetenv("GOOGLE_CLIENT_ID")
		_ = os.Unsetenv("QUOTED_VAL")
	})

	LoadOptional(filepath.Join(dir, "missing.env"), envPath)

	if got := os.Getenv("GOOGLE_CLIENT_ID"); got != "test-client-id" {
		t.Fatalf("GOOGLE_CLIENT_ID = %q, want test-client-id", got)
	}
	if got := os.Getenv("QUOTED_VAL"); got != "hello world" {
		t.Fatalf("QUOTED_VAL = %q, want hello world", got)
	}
	if got := os.Getenv("EXISTING_VAR"); got != "from-os" {
		t.Fatalf("EXISTING_VAR = %q, want from-os", got)
	}
}
