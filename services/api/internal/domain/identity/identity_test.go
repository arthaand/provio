package identity

import (
	"errors"
	"strings"
	"testing"
)

func init() {
	// Keep unit tests fast. Production uses the default in password.go.
	pbkdf2Iterations = 1_000
}

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("Correct-Horse-1!")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "pbkdf2_sha256$1000$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}

	ok, err := VerifyPassword("Correct-Horse-1!", hash)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword(correct) = %v, %v", ok, err)
	}
	ok, err = VerifyPassword("wrong-password-here", hash)
	if err != nil || ok {
		t.Fatalf("VerifyPassword(wrong) = %v, %v; want false, nil", ok, err)
	}
}

func TestHashPasswordRejectsShortPassword(t *testing.T) {
	if _, err := HashPassword("short"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("want ErrWeakPassword, got %v", err)
	}
}

func TestHashPasswordUsesUniqueSalt(t *testing.T) {
	a, err := HashPassword("Same-Password-1!")
	if err != nil {
		t.Fatalf("HashPassword(a): %v", err)
	}
	b, err := HashPassword("Same-Password-1!")
	if err != nil {
		t.Fatalf("HashPassword(b): %v", err)
	}
	if a == b {
		t.Fatal("two hashes of the same password must differ (random salt)")
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	for _, bad := range []string{"", "md5$x", "pbkdf2_sha256$abc$AAAA$AAAA", "pbkdf2_sha256$1000$$"} {
		if _, err := VerifyPassword("whatever-password", bad); !errors.Is(err, ErrInvalidHash) {
			t.Errorf("VerifyPassword(%q) err = %v, want ErrInvalidHash", bad, err)
		}
	}
}

func TestPrincipalDefaultDeny(t *testing.T) {
	p := NewPrincipal("user-1", "merchant-1", []Permission{PermMappingsRead})
	if !p.Can(PermMappingsRead) {
		t.Error("expected mappings:read")
	}
	if p.Can(PermSyncRun) {
		t.Error("sync:run must be denied when not granted")
	}
	var zero Principal
	if zero.Can(PermMappingsRead) {
		t.Error("zero principal must deny everything")
	}
}

func TestPrincipalPermissionsSorted(t *testing.T) {
	p := NewPrincipal("u", "m", []Permission{PermSyncRun, PermLogsRead, PermLogsRead})
	got := p.Permissions()
	if len(got) != 2 || got[0] != PermLogsRead || got[1] != PermSyncRun {
		t.Fatalf("Permissions() = %v", got)
	}
}

func TestSessionTokenHashing(t *testing.T) {
	raw, hash, err := NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if raw == hash {
		t.Fatal("stored form must differ from raw token")
	}
	if HashSessionToken(raw) != hash {
		t.Fatal("HashSessionToken must reproduce the stored hash")
	}
	raw2, _, _ := NewSessionToken()
	if raw == raw2 {
		t.Fatal("tokens must be random")
	}
}
