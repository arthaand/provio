// Package identity holds authentication and authorization domain rules.
// It uses only the standard library.
package identity

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// pbkdf2Iterations is a variable so that tests can lower it. Production keeps
// the OWASP-recommended count for PBKDF2-HMAC-SHA256.
var pbkdf2Iterations = 600_000

const (
	minPasswordLength = 12
	saltLength        = 16
	keyLength         = 32
	hashScheme        = "pbkdf2_sha256"
	maxStoredIters    = 10_000_000 // guards against a malicious stored hash causing huge CPU use
)

var (
	ErrWeakPassword = errors.New("identity: password must be at least 12 characters with uppercase, lowercase, digit, and symbol")
	ErrInvalidHash  = errors.New("identity: malformed password hash")
)

// ValidatePasswordPolicy checks the unified password rule: at least 12 runes,
// containing uppercase (A-Z), lowercase (a-z), digit (0-9), and symbol.
func ValidatePasswordPolicy(password string) bool {
	if len([]rune(password)) < minPasswordLength {
		return false
	}
	var up, low, dig, sym bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			up = true
		case unicode.IsLower(r):
			low = true
		case unicode.IsDigit(r):
			dig = true
		case !unicode.IsSpace(r):
			sym = true
		}
	}
	return up && low && dig && sym
}

// HashPassword returns "pbkdf2_sha256$<iterations>$<salt>$<key>" with base64 raw encoding.
func HashPassword(password string) (string, error) {
	if !ValidatePasswordPolicy(password) {
		return "", ErrWeakPassword
	}
	return hashPassword(password)
}

// HashPasswordWithPolicy hashes with the same scheme as HashPassword but leaves
// the strength rules to the caller (the backoffice applies its own complexity
// policy). The caller must validate password before calling it.
func HashPasswordWithPolicy(password string, validate func(string) error) (string, error) {
	if validate == nil {
		return HashPassword(password)
	}
	if err := validate(password); err != nil {
		return "", err
	}
	return hashPassword(password)
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("password salt: %w", err)
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, keyLength)
	if err != nil {
		return "", fmt.Errorf("password derive: %w", err)
	}
	return fmt.Sprintf("%s$%d$%s$%s", hashScheme, pbkdf2Iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword reports whether password matches the encoded hash.
// A malformed hash returns ErrInvalidHash; a wrong password returns (false, nil).
func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != hashScheme {
		return false, ErrInvalidHash
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1 || iter > maxStoredIters {
		return false, ErrInvalidHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false, ErrInvalidHash
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(want) == 0 {
		return false, ErrInvalidHash
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
	if err != nil {
		return false, fmt.Errorf("password derive: %w", err)
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
