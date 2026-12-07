// Package crypto also provides browser-to-service request body encryption
// compatible with Loopa's identity-service / storefront wire protocol:
//
//	ephemeral ECDH P-256 -> HKDF-SHA256(salt = iv, info = "loopa-pin-payload-v1|<kid>") -> AES-256-GCM
//	AAD = "v1|<kid>|<epk>|<iv>|<ts>", envelope = {enc_v, kid, epk, iv, ts, ct}
//
// Each envelope uses a fresh single-use ephemeral keypair (forward secrecy),
// is bounded to ±5 minutes clock skew, and is rejected on replay.
package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	PayloadEncVersion          = "v1"
	payloadHKDFInfoPrefix      = "loopa-pin-payload-v1|"
	defaultPayloadSkew         = 5 * time.Minute
	MaxPayloadEnvelopeSize     = 64 * 1024
	maxPayloadReplayCacheItems = 16384
)

var (
	ErrPayloadNotEncrypted  = errors.New("payload permintaan wajib dienkripsi")
	ErrPayloadDecryptFailed = errors.New("dekripsi payload gagal atau integritas data tidak valid")
	ErrPayloadExpired       = errors.New("amplop enkripsi payload sudah kadaluarsa, silakan ulangi")
	ErrPayloadKeyMismatch   = errors.New("kunci enkripsi payload sudah diperbarui, silakan coba lagi")
	ErrPayloadReplay        = errors.New("amplop enkripsi payload sudah pernah digunakan")
)

// PublicKeySpec is returned by GET /api/v1/auth/encryption-key for WebCrypto clients.
type PublicKeySpec struct {
	EncV      string `json:"enc_v"`
	KID       string `json:"kid"`
	PublicKey string `json:"public_key"` // base64url, 65-byte uncompressed P-256 point
}

// PayloadEnvelope is the encrypted JSON wire format sent by the browser.
type PayloadEnvelope struct {
	EncV string `json:"enc_v"`
	KID  string `json:"kid"`
	EPK  string `json:"epk"`
	IV   string `json:"iv"`
	TS   int64  `json:"ts"`
	CT   string `json:"ct"`
}

// PayloadCipher decrypts single-use ECDH P-256 + AES-256-GCM payload envelopes.
type PayloadCipher struct {
	kidPrefix  string
	primaryKID string
	primaryPub []byte
	keys       map[string]*ecdh.PrivateKey
	maxSkew    time.Duration
	now        func() time.Time

	mu   sync.Mutex
	seen map[[32]byte]time.Time
}

func payloadKeyID(prefix string, pub []byte) string {
	sum := sha256.Sum256(pub)
	return prefix + hex.EncodeToString(sum[:8])
}

// ParseOrDeriveP256Key parses a 32-byte P-256 private scalar (hex/base64url/base64) or,
// when raw is empty, deterministically derives one from seed so multi-node API replicas
// and restarts share the same key ID without extra coordination.
func ParseOrDeriveP256Key(raw, seed, domainLabel string) (*ecdh.PrivateKey, error) {
	curve := ecdh.P256()
	if trimmed := strings.TrimSpace(raw); trimmed != "" {
		for _, dec := range []func(string) ([]byte, error){
			hex.DecodeString,
			base64.RawURLEncoding.DecodeString,
			base64.StdEncoding.DecodeString,
		} {
			if b, err := dec(trimmed); err == nil && len(b) == 32 {
				return curve.NewPrivateKey(b)
			}
		}
		return nil, fmt.Errorf("payloadcrypto: invalid 32-byte P-256 private key encoding")
	}
	seed = strings.TrimSpace(seed)
	if seed == "" {
		return curve.GenerateKey(rand.Reader)
	}
	for ctr := range 16 {
		scalar, err := hkdf.Key(
			sha256.New,
			[]byte(seed),
			[]byte("loopa-payload-salt-v1|"+domainLabel),
			fmt.Sprintf("loopa-payload-ecdh-p256-key-v1|%s|%d", domainLabel, ctr),
			32,
		)
		if err != nil {
			return nil, err
		}
		if priv, err := curve.NewPrivateKey(scalar); err == nil {
			return priv, nil
		}
	}
	return curve.GenerateKey(rand.Reader)
}

func NewPayloadCipher(kidPrefix string, primary *ecdh.PrivateKey, previous ...*ecdh.PrivateKey) (*PayloadCipher, error) {
	if primary == nil {
		var err error
		if primary, err = ecdh.P256().GenerateKey(rand.Reader); err != nil {
			return nil, err
		}
	}
	pub := primary.PublicKey().Bytes()
	kid := payloadKeyID(kidPrefix, pub)
	keys := map[string]*ecdh.PrivateKey{kid: primary}
	for _, p := range previous {
		if p != nil {
			keys[payloadKeyID(kidPrefix, p.PublicKey().Bytes())] = p
		}
	}
	return &PayloadCipher{
		kidPrefix:  kidPrefix,
		primaryKID: kid,
		primaryPub: pub,
		keys:       keys,
		maxSkew:    defaultPayloadSkew,
		now:        func() time.Time { return time.Now().UTC() },
		seen:       make(map[[32]byte]time.Time),
	}, nil
}

func (c *PayloadCipher) WithClock(fn func() time.Time) *PayloadCipher {
	if fn != nil {
		c.now = fn
	}
	return c
}

func (c *PayloadCipher) PublicSpec() PublicKeySpec {
	return PublicKeySpec{
		EncV:      PayloadEncVersion,
		KID:       c.primaryKID,
		PublicKey: base64.RawURLEncoding.EncodeToString(c.primaryPub),
	}
}

func payloadAAD(kid, epk, iv string, ts int64) []byte {
	return []byte(PayloadEncVersion + "|" + kid + "|" + epk + "|" + iv + "|" + strconv.FormatInt(ts, 10))
}

func payloadGCMFor(shared, iv []byte, kid string) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, shared, iv, payloadHKDFInfoPrefix+kid, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// IsPayloadEnvelope checks whether body carries an `enc_v` field without validating it.
func IsPayloadEnvelope(body []byte) bool {
	var probe struct {
		EncV *string `json:"enc_v"`
	}
	return json.Unmarshal(bytes.TrimSpace(body), &probe) == nil && probe.EncV != nil
}

// EncryptJSON produces the exact envelope structure emitted by the browser WebCrypto client.
func (c *PayloadCipher) EncryptJSON(plain any) (*PayloadEnvelope, error) {
	if plain == nil {
		plain = map[string]any{}
	}
	plainBytes, err := json.Marshal(plain)
	if err != nil {
		return nil, err
	}
	serverPub, err := ecdh.P256().NewPublicKey(c.primaryPub)
	if err != nil {
		return nil, err
	}
	eph, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	shared, err := eph.ECDH(serverPub)
	if err != nil {
		return nil, err
	}
	iv := make([]byte, 12)
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}
	gcm, err := payloadGCMFor(shared, iv, c.primaryKID)
	if err != nil {
		return nil, err
	}
	epk := base64.RawURLEncoding.EncodeToString(eph.PublicKey().Bytes())
	ivB64 := base64.RawURLEncoding.EncodeToString(iv)
	ts := c.now().Unix()
	ct := gcm.Seal(nil, iv, plainBytes, payloadAAD(c.primaryKID, epk, ivB64, ts))
	return &PayloadEnvelope{
		EncV: PayloadEncVersion,
		KID:  c.primaryKID,
		EPK:  epk,
		IV:   ivB64,
		TS:   ts,
		CT:   base64.RawURLEncoding.EncodeToString(ct),
	}, nil
}

// Decrypt validates freshness, anti-replay, and AEAD integrity, returning plaintext JSON object bytes.
func (c *PayloadCipher) Decrypt(rawBody []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(rawBody)
	if len(trimmed) == 0 || len(trimmed) > MaxPayloadEnvelopeSize {
		return nil, ErrPayloadNotEncrypted
	}
	var env PayloadEnvelope
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&env); err != nil || dec.More() {
		return nil, ErrPayloadNotEncrypted
	}
	if env.EncV != PayloadEncVersion || strings.TrimSpace(env.KID) == "" || strings.TrimSpace(env.EPK) == "" ||
		strings.TrimSpace(env.IV) == "" || strings.TrimSpace(env.CT) == "" || env.TS <= 0 {
		return nil, ErrPayloadNotEncrypted
	}
	now := c.now()
	diff := now.Sub(time.Unix(env.TS, 0).UTC())
	if diff < 0 {
		diff = -diff
	}
	if diff > c.maxSkew {
		return nil, ErrPayloadExpired
	}
	priv, ok := c.keys[env.KID]
	if !ok {
		return nil, ErrPayloadKeyMismatch
	}
	epk, err := base64.RawURLEncoding.DecodeString(env.EPK)
	if err != nil || len(epk) != 65 {
		return nil, ErrPayloadDecryptFailed
	}
	clientPub, err := ecdh.P256().NewPublicKey(epk)
	if err != nil {
		return nil, ErrPayloadDecryptFailed
	}
	iv, err := base64.RawURLEncoding.DecodeString(env.IV)
	if err != nil || len(iv) != 12 {
		return nil, ErrPayloadDecryptFailed
	}
	ct, err := base64.RawURLEncoding.DecodeString(env.CT)
	if err != nil || len(ct) < 18 || len(ct) > MaxPayloadEnvelopeSize {
		return nil, ErrPayloadDecryptFailed
	}
	shared, err := priv.ECDH(clientPub)
	if err != nil {
		return nil, ErrPayloadDecryptFailed
	}
	gcm, err := payloadGCMFor(shared, iv, env.KID)
	if err != nil {
		return nil, ErrPayloadDecryptFailed
	}
	plain, err := gcm.Open(nil, iv, ct, payloadAAD(env.KID, env.EPK, env.IV, env.TS))
	if err != nil {
		return nil, ErrPayloadDecryptFailed
	}
	if !c.markOnce(epk, iv, now) {
		return nil, ErrPayloadReplay
	}
	plain = bytes.TrimSpace(plain)
	if len(plain) == 0 {
		return []byte(`{}`), nil
	}
	if !json.Valid(plain) || plain[0] != '{' {
		return nil, ErrPayloadDecryptFailed
	}
	return plain, nil
}

func (c *PayloadCipher) markOnce(epk, iv []byte, now time.Time) bool {
	h := sha256.New()
	h.Write(epk)
	h.Write(iv)
	var digest [32]byte
	h.Sum(digest[:0])

	c.mu.Lock()
	defer c.mu.Unlock()
	if exp, ok := c.seen[digest]; ok && exp.After(now) {
		return false
	}
	if len(c.seen) >= maxPayloadReplayCacheItems {
		for k, exp := range c.seen {
			if !exp.After(now) {
				delete(c.seen, k)
			}
		}
		for k := range c.seen {
			if len(c.seen) < maxPayloadReplayCacheItems {
				break
			}
			delete(c.seen, k)
		}
	}
	c.seen[digest] = now.Add(c.maxSkew * 2)
	return true
}
