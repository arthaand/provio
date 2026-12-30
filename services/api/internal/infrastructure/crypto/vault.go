// Package crypto encrypts provider credentials at rest with AES-256-GCM.
//
// Keys are identified by an ID so they can be rotated: new data is sealed with
// the active key, old data stays readable with the key that sealed it.
// Additional authenticated data (AAD) binds each ciphertext to its owner, so a
// ciphertext copied into another merchant's row fails to decrypt.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

const keySize = 32 // AES-256

var ErrDecrypt = errors.New("crypto: decryption failed")

type Vault struct {
	activeID string
	aeads    map[string]cipher.AEAD
}

// NewVault builds a vault from raw keys. activeID must be one of the keys.
func NewVault(activeID string, keys map[string][]byte) (*Vault, error) {
	if len(keys) == 0 {
		return nil, errors.New("crypto: at least one key is required")
	}
	v := &Vault{activeID: activeID, aeads: make(map[string]cipher.AEAD, len(keys))}
	for id, k := range keys {
		if id == "" || strings.ContainsAny(id, ":,") {
			return nil, fmt.Errorf("crypto: invalid key id %q", id)
		}
		if len(k) != keySize {
			return nil, fmt.Errorf("crypto: key %q must be %d bytes", id, keySize)
		}
		block, err := aes.NewCipher(k)
		if err != nil {
			return nil, fmt.Errorf("crypto: key %q: %w", id, err)
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, fmt.Errorf("crypto: key %q: %w", id, err)
		}
		v.aeads[id] = aead
	}
	if _, ok := v.aeads[activeID]; !ok {
		return nil, fmt.Errorf("crypto: active key %q not provided", activeID)
	}
	return v, nil
}

// ParseKeys reads "id1:base64key,id2:base64key" (standard base64, 32 bytes each).
func ParseKeys(spec string) (map[string][]byte, error) {
	keys := make(map[string][]byte)
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, enc, ok := strings.Cut(part, ":")
		if !ok {
			return nil, errors.New("crypto: key entry must be id:base64")
		}
		raw, err := base64.StdEncoding.DecodeString(enc)
		if err != nil {
			return nil, fmt.Errorf("crypto: key %q is not valid base64", id)
		}
		keys[id] = raw
	}
	return keys, nil
}

// Seal encrypts plaintext with the active key.
func (v *Vault) Seal(plaintext, aad []byte) (keyID string, nonce, ciphertext []byte, err error) {
	aead := v.aeads[v.activeID]
	nonce = make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", nil, nil, fmt.Errorf("crypto: nonce: %w", err)
	}
	return v.activeID, nonce, aead.Seal(nil, nonce, plaintext, aad), nil
}

// Open decrypts with the key that sealed the data.
func (v *Vault) Open(keyID string, nonce, ciphertext, aad []byte) ([]byte, error) {
	aead, ok := v.aeads[keyID]
	if !ok {
		return nil, fmt.Errorf("%w: unknown key id %q", ErrDecrypt, keyID)
	}
	if len(nonce) != aead.NonceSize() {
		return nil, ErrDecrypt
	}
	out, err := aead.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, ErrDecrypt
	}
	return out, nil
}

// OpenAny tries each AAD in order and returns the first successful decryption.
// It lets a renamed AAD format stay readable for data sealed under the old
// format (pass the current AAD first, legacy ones after). A wrong key or a
// tampered ciphertext still fails for every candidate.
func (v *Vault) OpenAny(keyID string, nonce, ciphertext []byte, aads ...[]byte) ([]byte, error) {
	err := ErrDecrypt
	for _, aad := range aads {
		var out []byte
		if out, err = v.Open(keyID, nonce, ciphertext, aad); err == nil {
			return out, nil
		}
	}
	return nil, err
}

// String never prints key material.
func (v *Vault) String() string {
	return fmt.Sprintf("Vault{active:%s keys:%d}", v.activeID, len(v.aeads))
}
