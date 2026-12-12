package pushnotify

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A browser decrypts what the server encrypted (RFC 8291).
func TestEncryptDecrypts(t *testing.T) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	msg := []byte(`{"title":"Duit Datang! 💸","body":"Profit Rp12.300 masuk"}`)
	body, err := encrypt(msg, b64.EncodeToString(ua.PublicKey().Bytes()), b64.EncodeToString(auth))
	if err != nil {
		t.Fatal(err)
	}
	got := decrypt(t, body, ua, auth)
	if string(got) != string(msg) {
		t.Fatalf("decrypted %q", got)
	}
}

func decrypt(t *testing.T, body []byte, ua *ecdh.PrivateKey, auth []byte) []byte {
	t.Helper()
	salt, rs, idlen := body[:16], binary.BigEndian.Uint32(body[16:20]), int(body[20])
	if rs != 4096 || idlen != 65 {
		t.Fatalf("header rs %d idlen %d", rs, idlen)
	}
	asPub := body[21 : 21+idlen]
	as, err := ecdh.P256().NewPublicKey(asPub)
	if err != nil {
		t.Fatal(err)
	}
	shared, _ := ua.ECDH(as)
	ikm, _ := hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(ua.PublicKey().Bytes())+string(asPub), 32)
	prk, _ := hkdf.Extract(sha256.New, ikm, salt)
	cek, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, body[21+idlen:], nil)
	if err != nil {
		t.Fatal(err)
	}
	if plain[len(plain)-1] != 0x02 {
		t.Fatal("missing last-record delimiter")
	}
	return plain[:len(plain)-1]
}

// The VAPID token is signed with the server key and names the push service.
func TestVAPIDAuthorization(t *testing.T) {
	k, err := newVAPIDKey()
	if err != nil {
		t.Fatal(err)
	}
	priv, _ := k.privateBytes()
	k2, err := vapidFrom(k.pub, priv) // as stored and loaded
	if err != nil {
		t.Fatal(err)
	}
	h, err := k2.authorization("https://fcm.googleapis.com/fcm/send/abc", subject, time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(strings.TrimPrefix(h, "vapid t="), ", k=", 2)
	jwt := strings.Split(parts[0], ".")
	claims, _ := b64.DecodeString(jwt[1])
	var c map[string]any
	_ = json.Unmarshal(claims, &c)
	if c["aud"] != "https://fcm.googleapis.com" || c["sub"] != subject {
		t.Errorf("claims %v", c)
	}
	sig, _ := b64.DecodeString(jwt[2])
	sum := sha256.Sum256([]byte(jwt[0] + "." + jwt[1]))
	if !ecdsa.Verify(&k.priv.PublicKey, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Error("signature does not verify")
	}
	if parts[1] != b64.EncodeToString(k.pub) {
		t.Error("k is not the public key")
	}
}

// A push service answer 410 means the subscription is gone.
func TestSendStatus(t *testing.T) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	k, _ := newVAPIDKey()
	var gotBody []byte
	status := http.StatusCreated
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") {
			t.Errorf("headers %v", r.Header)
		}
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
	}))
	defer srv.Close()
	sub := Subscription{Endpoint: srv.URL + "/push/1", P256dh: b64.EncodeToString(ua.PublicKey().Bytes()), Auth: b64.EncodeToString(auth)}
	if err := send(context.Background(), srv.Client(), k, subject, sub, []byte(`{"title":"x"}`)); err != nil {
		t.Fatal(err)
	}
	if string(decrypt(t, gotBody, ua, auth)) != `{"title":"x"}` {
		t.Error("body")
	}
	status = http.StatusGone
	if err := send(context.Background(), srv.Client(), k, subject, sub, []byte(`{}`)); err != errGone {
		t.Errorf("410: %v", err)
	}
}

func TestMessage(t *testing.T) {
	if m := Message(12300, "duit-datang"); m.Title != "Duit Datang! 💸" || !strings.Contains(m.Body, "Rp12.300") {
		t.Errorf("%+v", m)
	}
	if m := Message(-5000, "duit-datang"); !strings.Contains(m.Title, "turun") || !strings.Contains(m.Body, "Rp5.000") {
		t.Errorf("%+v", m)
	}
	if choiceOrDefault("nope") != "yey" || choiceOrDefault("random") != "random" {
		t.Error("choice")
	}
}
