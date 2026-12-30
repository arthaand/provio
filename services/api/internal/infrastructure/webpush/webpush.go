// Package webpush sends Web Push messages without a library: the message is
// encrypted for the browser (RFC 8291, aes128gcm) and the request is signed
// with the server's VAPID key (RFC 8292). It implements pushnotify.PushSender.
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"PROVIO/api/internal/pushnotify"
)

// errGone: the browser dropped the subscription.
var errGone = errors.New("subscription gone")

var b64 = base64.RawURLEncoding

func decodeB64(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(s)
}

// encrypt returns the aes128gcm body of payload for the browser key p256dh and secret auth.
func encrypt(payload []byte, p256dh, auth string) ([]byte, error) {
	uaPub, err := decodeB64(p256dh)
	if err != nil {
		return nil, fmt.Errorf("p256dh: %w", err)
	}
	authSecret, err := decodeB64(auth)
	if err != nil || len(authSecret) != 16 {
		return nil, fmt.Errorf("auth secret")
	}
	curve := ecdh.P256()
	uaKey, err := curve.NewPublicKey(uaPub)
	if err != nil {
		return nil, fmt.Errorf("p256dh: %w", err)
	}
	asKey, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	asPub := asKey.PublicKey().Bytes()
	shared, err := asKey.ECDH(uaKey)
	if err != nil {
		return nil, err
	}
	keyInfo := "WebPush: info\x00" + string(uaPub) + string(asPub)
	ikm, err := hkdf.Key(sha256.New, shared, authSecret, keyInfo, 32)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// One record: the payload and the last-record delimiter.
	sealed := gcm.Seal(nil, nonce, append(append([]byte{}, payload...), 0x02), nil)
	var body bytes.Buffer
	body.Write(salt)
	_ = binary.Write(&body, binary.BigEndian, uint32(4096))
	body.WriteByte(byte(len(asPub)))
	body.Write(asPub)
	body.Write(sealed)
	return body.Bytes(), nil
}

// vapidKey is the server's signing key.
type vapidKey struct {
	priv *ecdsa.PrivateKey
	pub  []byte // uncompressed point
}

func newVAPIDKey() (vapidKey, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return vapidKey{}, err
	}
	pub, err := priv.PublicKey.Bytes()
	if err != nil {
		return vapidKey{}, err
	}
	return vapidKey{priv: priv, pub: pub}, nil
}

func vapidFrom(pub, priv []byte) (vapidKey, error) {
	k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), priv)
	if err != nil {
		return vapidKey{}, err
	}
	return vapidKey{priv: k, pub: pub}, nil
}

func (k vapidKey) privateBytes() ([]byte, error) { return k.priv.Bytes() }

// authorization is the VAPID header for a push service at endpoint.
func (k vapidKey) authorization(endpoint, subject string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	header := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, _ := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": subject})
	signing := header + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, k.priv, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return fmt.Sprintf("vapid t=%s.%s, k=%s", signing, b64.EncodeToString(sig), b64.EncodeToString(k.pub)), nil
}

// Sender implements pushnotify.PushSender.
type Sender struct{ client *http.Client }

var _ pushnotify.PushSender = Sender{}

// New returns a sender; nil client uses a 15-second timeout.
func New(client *http.Client) Sender {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return Sender{client: client}
}

// NewKey makes a VAPID key pair (P-256) as raw bytes for storage.
func (Sender) NewKey() (pushnotify.PushKey, error) {
	k, err := newVAPIDKey()
	if err != nil {
		return pushnotify.PushKey{}, err
	}
	priv, err := k.privateBytes()
	if err != nil {
		return pushnotify.PushKey{}, err
	}
	return pushnotify.PushKey{Public: k.pub, Private: priv}, nil
}

// Send delivers one encrypted message; a dropped subscription is
// pushnotify.ErrSubscriptionGone.
func (s Sender) Send(ctx context.Context, key pushnotify.PushKey, subject string, to pushnotify.PushTarget, payload []byte) error {
	k, err := vapidFrom(key.Public, key.Private)
	if err != nil {
		return err
	}
	err = send(ctx, s.client, k, subject, to, payload)
	if errors.Is(err, errGone) {
		return fmt.Errorf("%w: %w", pushnotify.ErrSubscriptionGone, err)
	}
	return err
}

// send delivers one encrypted message to a browser's push service.
func send(ctx context.Context, client *http.Client, key vapidKey, subject string, sub pushnotify.PushTarget, payload []byte) error {
	body, err := encrypt(payload, sub.P256dh, sub.Auth)
	if err != nil {
		return err
	}
	auth, err := key.authorization(sub.Endpoint, subject, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", "3600")
	req.Header.Set("Urgency", "normal")
	req.Header.Set("Authorization", auth)
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return errGone
	case res.StatusCode >= 300:
		return fmt.Errorf("push service answered %d", res.StatusCode)
	}
	return nil
}
