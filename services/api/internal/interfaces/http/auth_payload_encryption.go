package httpapi

import (
	"bytes"
	"crypto/ecdh"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"

	"sentrix/api/internal/infrastructure/crypto"
)

// Auth payload encryption: browser encrypts login ({email, password}) and
// change-password ({current_password, new_password}) payloads using Loopa's
// ECDH P-256 + HKDF-SHA256 + AES-256-GCM single-use envelope so plaintext
// credentials never travel on the wire, Next.js proxy, or DevTools Payload tab.

var (
	authCipherOnce sync.Once
	authCipherInst *crypto.PayloadCipher
)

func authPayloadCipher() *crypto.PayloadCipher {
	authCipherOnce.Do(func() {
		seed := ""
		for _, candidate := range []string{
			os.Getenv("SENTRIX_LOGIN_PAYLOAD_SEED"),
			os.Getenv("LOGIN_PAYLOAD_SEED"),
			os.Getenv("SENTRIX_CREDENTIAL_KEYS"),
		} {
			if s := strings.TrimSpace(candidate); s != "" {
				seed = s
				break
			}
		}
		rawPriv := strings.TrimSpace(os.Getenv("SENTRIX_LOGIN_PAYLOAD_PRIVATE_KEY"))
		if rawPriv == "" {
			rawPriv = strings.TrimSpace(os.Getenv("LOGIN_PAYLOAD_PRIVATE_KEY"))
		}
		key, err := crypto.ParseOrDeriveP256Key(rawPriv, seed, "sentrix-identity-login")
		if err != nil {
			slog.Warn("invalid SENTRIX_LOGIN_PAYLOAD_PRIVATE_KEY; falling back to ephemeral P-256 key", "err", err)
			key = nil
		}
		var previous []*ecdh.PrivateKey
		for _, prevRaw := range []string{
			os.Getenv("SENTRIX_LOGIN_PAYLOAD_PREV_PRIVATE_KEY"),
			os.Getenv("LOGIN_PAYLOAD_PREV_PRIVATE_KEY"),
		} {
			if trimmed := strings.TrimSpace(prevRaw); trimmed != "" {
				if pk, pErr := crypto.ParseOrDeriveP256Key(trimmed, "", "sentrix-identity-login"); pErr == nil {
					previous = append(previous, pk)
				}
			}
		}
		c, err := crypto.NewPayloadCipher("login-enc-", key, previous...)
		if err != nil {
			c, _ = crypto.NewPayloadCipher("login-enc-", nil)
		}
		authCipherInst = c
	})
	return authCipherInst
}

func isProductionAuthEnv() bool {
	for _, k := range []string{"SENTRIX_ENV", "APP_ENV", "GO_ENV", "ENVIRONMENT"} {
		v := strings.ToLower(strings.TrimSpace(os.Getenv(k)))
		if v == "production" || v == "prod" {
			return true
		}
	}
	return false
}

// encryptedAuthPayloadRequired enforces mandatory ECDH P-256 + AES-256-GCM payload encryption
// by default (SENTRIX_AUTH_REQUIRE_ENCRYPTION=true, SEC-02). Plaintext fallback is permanently
// forbidden in production and only permitted in isolated local tests that explicitly set "false".
func encryptedAuthPayloadRequired(_ *http.Request) bool {
	if isProductionAuthEnv() {
		return true
	}
	v := strings.ToLower(strings.TrimSpace(os.Getenv("SENTRIX_AUTH_REQUIRE_ENCRYPTION")))
	if v == "" {
		v = strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_LOGIN_REQUIRE_ENCRYPTION")))
	}
	if v == "false" || v == "0" {
		return false
	}
	return true
}

// serveAuthEncryptionKey handles GET /api/v1/auth/encryption-key.
func serveAuthEncryptionKey(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"data": authPayloadCipher().PublicSpec(),
	})
}

// RequireEncryptedAuthPayload decrypts an encrypted ECDH P-256 + AES-256-GCM envelope
// in-place before the downstream auth handler decodes the inner JSON payload.
func RequireEncryptedAuthPayload(subject string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body == nil {
				writeError(w, http.StatusBadRequest, "invalid_json", "request body is required")
				return
			}
			raw, err := io.ReadAll(io.LimitReader(r.Body, crypto.MaxPayloadEnvelopeSize+1))
			_ = r.Body.Close()
			if err != nil || len(raw) > crypto.MaxPayloadEnvelopeSize {
				writeError(w, http.StatusBadRequest, "invalid_json", "request body exceeds size limit")
				return
			}

			if !crypto.IsPayloadEnvelope(raw) {
				if encryptedAuthPayloadRequired(r) {
					wipeBytes(raw)
					writeError(w, http.StatusBadRequest, "auth_payload_not_encrypted",
						subject+" wajib dienkripsi. Muat ulang halaman lalu coba lagi.")
					return
				}
				r.Body = io.NopCloser(bytes.NewReader(raw))
				r.ContentLength = int64(len(raw))
				next.ServeHTTP(w, r)
				return
			}

			plain, decErr := authPayloadCipher().Decrypt(raw)
			wipeBytes(raw)
			if decErr != nil {
				code := "auth_payload_invalid"
				msg := subject + " tidak dapat diproses. Muat ulang halaman lalu coba lagi."
				switch {
				case errors.Is(decErr, crypto.ErrPayloadKeyMismatch):
					code = "auth_payload_key_mismatch"
					msg = "Kunci enkripsi keamanan diperbarui. Silakan ulangi permintaan."
				case errors.Is(decErr, crypto.ErrPayloadExpired):
					code = "auth_payload_expired"
					msg = "Waktu perangkat tidak sesuai atau permintaan kadaluarsa. Periksa jam perangkat lalu coba lagi."
				case errors.Is(decErr, crypto.ErrPayloadReplay):
					code = "auth_payload_replay"
					msg = "Permintaan enkripsi sudah pernah digunakan. Silakan coba lagi."
				}
				writeError(w, http.StatusBadRequest, code, msg)
				return
			}

			r.Body = io.NopCloser(bytes.NewReader(plain))
			r.ContentLength = int64(len(plain))
			r.Header.Set("Content-Type", "application/json")
			next.ServeHTTP(w, r)
		})
	}
}

func wipeBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
