package crypto

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestPayloadCipherRoundTripReplayAndExpiry(t *testing.T) {
	priv, err := ParseOrDeriveP256Key("", "test-seed-sentrix-123", "sentrix-identity-login")
	if err != nil {
		t.Fatalf("derive key: %v", err)
	}
	now := time.Date(2026, 12, 7, 0, 30, 0, 0, time.UTC)
	c, err := NewPayloadCipher("login-enc-", priv)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	c.WithClock(func() time.Time { return now })

	env, err := c.EncryptJSON(map[string]string{
		"email":    "owner@sentrix.local",
		"password": "SuperSecretPassword123!",
	})
	if err != nil {
		t.Fatalf("EncryptJSON: %v", err)
	}
	raw, _ := json.Marshal(env)
	if !IsPayloadEnvelope(raw) {
		t.Fatalf("expected IsPayloadEnvelope true")
	}

	plain, err := c.Decrypt(raw)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	var decoded map[string]string
	if err := json.Unmarshal(plain, &decoded); err != nil || decoded["password"] != "SuperSecretPassword123!" {
		t.Fatalf("unexpected decrypted payload: %s", string(plain))
	}

	// Single-use anti-replay check
	if _, err := c.Decrypt(raw); !errors.Is(err, ErrPayloadReplay) {
		t.Fatalf("expected ErrPayloadReplay, got %v", err)
	}

	// Clock skew expiry check
	env2, _ := c.EncryptJSON(map[string]string{"new_password": "AnotherStrongPassword123!"})
	raw2, _ := json.Marshal(env2)
	now = now.Add(10 * time.Minute)
	if _, err := c.Decrypt(raw2); !errors.Is(err, ErrPayloadExpired) {
		t.Fatalf("expected ErrPayloadExpired, got %v", err)
	}
}
