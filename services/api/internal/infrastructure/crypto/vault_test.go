package crypto

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func key(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, keySize)
	if _, err := rand.Read(k); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestSealOpenRoundTrip(t *testing.T) {
	v, err := NewVault("k1", map[string][]byte{"k1": key(t)})
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte(`{"access_token":"tok-123"}`)
	id, nonce, ct, err := v.Seal(secret, []byte("merchant-a|store-1|1"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ct, []byte("tok-123")) {
		t.Fatal("ciphertext contains plaintext")
	}
	got, err := v.Open(id, nonce, ct, []byte("merchant-a|store-1|1"))
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("Open = %q, %v", got, err)
	}
}

func TestOpenRejectsTamperingAndWrongOwner(t *testing.T) {
	v, _ := NewVault("k1", map[string][]byte{"k1": key(t)})
	id, nonce, ct, _ := v.Seal([]byte("secret"), []byte("merchant-a|store-1|1"))

	// Ciphertext moved to another merchant's row: AAD differs.
	if _, err := v.Open(id, nonce, ct, []byte("merchant-b|store-1|1")); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("wrong AAD: want ErrDecrypt, got %v", err)
	}
	tampered := append([]byte(nil), ct...)
	tampered[0] ^= 0xff
	if _, err := v.Open(id, nonce, tampered, []byte("merchant-a|store-1|1")); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("tampered: want ErrDecrypt, got %v", err)
	}
	if _, err := v.Open("k9", nonce, ct, []byte("merchant-a|store-1|1")); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("unknown key: want ErrDecrypt, got %v", err)
	}
}

func TestKeyRotation(t *testing.T) {
	k1, k2 := key(t), key(t)
	old, _ := NewVault("k1", map[string][]byte{"k1": k1})
	id, nonce, ct, _ := old.Seal([]byte("secret"), nil)

	rotated, _ := NewVault("k2", map[string][]byte{"k1": k1, "k2": k2})
	if got, err := rotated.Open(id, nonce, ct, nil); err != nil || string(got) != "secret" {
		t.Fatalf("old data must stay readable after rotation: %q %v", got, err)
	}
	if newID, _, _, _ := rotated.Seal([]byte("x"), nil); newID != "k2" {
		t.Fatalf("new data must use the active key, got %s", newID)
	}
}

func TestParseKeysAndValidation(t *testing.T) {
	k := key(t)
	spec := fmt.Sprintf("k1:%s, k2:%s", base64.StdEncoding.EncodeToString(k), base64.StdEncoding.EncodeToString(k))
	keys, err := ParseKeys(spec)
	if err != nil || len(keys) != 2 {
		t.Fatalf("ParseKeys = %v, %v", keys, err)
	}
	if _, err := NewVault("k3", keys); err == nil {
		t.Fatal("missing active key must be rejected")
	}
	if _, err := NewVault("k1", map[string][]byte{"k1": []byte("short")}); err == nil {
		t.Fatal("short key must be rejected")
	}
	v, _ := NewVault("k1", keys)
	if strings.Contains(fmt.Sprintf("%v %+v", v, v), base64.StdEncoding.EncodeToString(k)) {
		t.Fatal("vault leaked key material")
	}
}

func TestOpenAnyReadsLegacyAAD(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	v, err := NewVault("k1", map[string][]byte{"k1": key})
	if err != nil {
		t.Fatal(err)
	}
	legacy := []byte("sentrix-shopee-partner-key|seller|STAGING|1")
	current := []byte("PROVIO-shopee-partner-key|seller|STAGING|1")
	kid, nonce, ct, err := v.Seal([]byte("secret"), legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Open(kid, nonce, ct, current); err == nil {
		t.Fatal("current AAD must not open data sealed with the legacy AAD")
	}
	got, err := v.OpenAny(kid, nonce, ct, current, legacy)
	if err != nil || string(got) != "secret" {
		t.Fatalf("OpenAny = %q, %v", got, err)
	}
	if _, err := v.OpenAny(kid, nonce, ct, current, []byte("other")); err == nil {
		t.Fatal("OpenAny must fail when no AAD matches")
	}
}
