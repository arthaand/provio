package shopee

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAuthorizationURLAndExchangeCodeAndGetShopInfo(t *testing.T) {
	const (
		partnerID  = int64(2009988)
		partnerKey = "shpk_test_secret_key_for_hmac_only"
		fixedTS    = int64(1764800000)
	)
	signer, err := NewSigner(partnerID, partnerKey)
	if err != nil {
		t.Fatal(err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case GetAccessTokenPath:
			wantSign := signer.SignPublic(GetAccessTokenPath, fixedTS)
			if q.Get("sign") != wantSign {
				t.Errorf("token/get sign = %s, want %s", q.Get("sign"), wantSign)
			}
			body, _ := io.ReadAll(r.Body)
			var payload map[string]any
			_ = json.Unmarshal(body, &payload)
			if payload["code"] != "auth_code_123" || int64(payload["shop_id"].(float64)) != 88112233 {
				t.Errorf("unexpected token/get body: %s", string(body))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":         "",
				"message":       "",
				"request_id":    "req-tok-1",
				"access_token":  "acc_live_abc",
				"refresh_token": "ref_live_xyz",
				"expire_in":     14400,
				"shop_id":       88112233,
			})
		case RefreshAccessTokenPath:
			wantSign := signer.SignPublic(RefreshAccessTokenPath, fixedTS)
			if q.Get("sign") != wantSign {
				t.Errorf("access_token/get sign = %s, want %s", q.Get("sign"), wantSign)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":         "",
				"request_id":    "req-ref-1",
				"access_token":  "acc_rotated_2",
				"refresh_token": "ref_rotated_2",
				"expire_in":     14400,
				"shop_id":       88112233,
			})
		case GetShopInfoPath:
			wantSign := signer.SignShop(GetShopInfoPath, fixedTS, "acc_live_abc", 88112233)
			if q.Get("sign") != wantSign {
				t.Errorf("get_shop_info sign = %s, want %s", q.Get("sign"), wantSign)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":       "",
				"request_id":  "req-shop-1",
				"shop_name":   "Official Brand Indonesia",
				"region":      "ID",
				"status":      "NORMAL",
				"auth_time":   1764800000,
				"expire_time": 1796336000,
			})
		default:
			http.NotFound(w, r)
		}
	})
	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, r)
			return rec.Result(), nil
		}),
	}

	client, err := NewClient("https://openplatform.sandbox.test-stable.shopee.sg", httpClient, signer)
	if err != nil {
		t.Fatal(err)
	}
	client.now = func() time.Time { return time.Unix(fixedTS, 0) }

	// 1. Authorization URL
	authURL, err := client.AuthorizationURL("http://localhost:5000/api/v1/integrations/shopee/callback", "state-opaque-99")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Path != AuthPartnerPath {
		t.Fatalf("path = %s, want %s", parsed.Path, AuthPartnerPath)
	}
	if parsed.Query().Get("sign") != signer.SignPublic(AuthPartnerPath, fixedTS) {
		t.Fatal("auth_partner signature mismatch")
	}
	if !strings.Contains(parsed.Query().Get("redirect"), "state=state-opaque-99") {
		t.Fatalf("redirect missing state: %s", parsed.Query().Get("redirect"))
	}

	// 2. Token Exchange
	tok, err := client.ExchangeCode(context.Background(), "auth_code_123", 88112233)
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "acc_live_abc" || tok.RefreshToken != "ref_live_xyz" || tok.ExpireInSec != 14400 {
		t.Fatalf("unexpected token response: %+v", tok)
	}
	if strings.Contains(tok.String(), "acc_live_abc") || strings.Contains(tok.String(), "ref_live_xyz") {
		t.Fatal("TokenResponse.String leaked raw secret")
	}

	// 3. Get Shop Info
	info, err := client.GetShopInfo(context.Background(), ShopAuth{ShopID: 88112233, AccessToken: tok.AccessToken})
	if err != nil {
		t.Fatal(err)
	}
	if info.ShopName != "Official Brand Indonesia" || info.Region != "ID" || info.Status != "NORMAL" {
		t.Fatalf("unexpected shop info: %+v", info)
	}

	// 4. Refresh Access Token
	refTok, err := client.RefreshAccessToken(context.Background(), tok.RefreshToken, 88112233)
	if err != nil {
		t.Fatal(err)
	}
	if refTok.AccessToken != "acc_rotated_2" || refTok.RefreshToken != "ref_rotated_2" {
		t.Fatalf("unexpected refreshed token: %+v", refTok)
	}
}

func TestVerifyPushSignature(t *testing.T) {
	const key = "shpk_webhook_key"
	signer, _ := NewSigner(1001, key)
	cbURL := "https://api.sentrix.id/api/v1/webhooks/shopee"
	body := []byte(`{"code":3,"shop_id":88112233,"data":{"ordersn":"261204SPX1"}}`)

	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte(cbURL + "|"))
	_, _ = mac.Write(body)
	validHex := hex.EncodeToString(mac.Sum(nil))

	if !signer.VerifyPushSignature(cbURL, body, validHex) {
		t.Fatal("expected valid Shopee push signature to pass")
	}
	if signer.VerifyPushSignature(cbURL, body, "0000deadbeef") {
		t.Fatal("expected forged signature to be rejected")
	}
}
