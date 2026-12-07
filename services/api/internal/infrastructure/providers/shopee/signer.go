package shopee

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Signer computes official Shopee Open Platform v2 HMAC-SHA256 signatures:
//
//   - Public / Partner APIs (auth_partner, token/get, access_token/get):
//     hex(HMAC-SHA256(partner_key, partner_id + api_path + timestamp))
//   - Shop APIs (get_shop_info, update_stock, get_order_list, get_escrow_detail, ...):
//     hex(HMAC-SHA256(partner_key, partner_id + api_path + timestamp + access_token + shop_id))
//   - Push Mechanism Webhooks:
//     hex(HMAC-SHA256(partner_key, callback_url + "|" + raw_body))
type Signer struct {
	partnerID  int64
	partnerKey []byte
}

func NewSigner(partnerID int64, partnerKey string) (*Signer, error) {
	if partnerID <= 0 || partnerKey == "" {
		return nil, errors.New("shopee: partner id and partner key are required")
	}
	return &Signer{partnerID: partnerID, partnerKey: []byte(partnerKey)}, nil
}

func (s *Signer) PartnerID() int64 { return s.partnerID }

// SignPublic signs partner/public-level calls (/api/v2/shop/auth_partner,
// /api/v2/auth/token/get, /api/v2/auth/access_token/get).
func (s *Signer) SignPublic(apiPath string, timestamp int64) string {
	base := strconv.FormatInt(s.partnerID, 10) + apiPath + strconv.FormatInt(timestamp, 10)
	mac := hmac.New(sha256.New, s.partnerKey)
	_, _ = mac.Write([]byte(base))
	return hex.EncodeToString(mac.Sum(nil))
}

// SignShop signs a call made on behalf of one authorized Shopee shop.
func (s *Signer) SignShop(apiPath string, timestamp int64, accessToken string, shopID int64) string {
	base := strconv.FormatInt(s.partnerID, 10) + apiPath + strconv.FormatInt(timestamp, 10) +
		accessToken + strconv.FormatInt(shopID, 10)
	mac := hmac.New(sha256.New, s.partnerKey)
	_, _ = mac.Write([]byte(base))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyPushSignature verifies a Shopee Push Mechanism webhook signature sent
// in the Authorization header against HMAC-SHA256(partner_key, callbackURL + "|" + rawBody).
func (s *Signer) VerifyPushSignature(callbackURL string, rawBody []byte, authorizationHeader string) bool {
	gotHex := strings.TrimSpace(authorizationHeader)
	if gotHex == "" || callbackURL == "" {
		return false
	}
	gotBytes, err := hex.DecodeString(gotHex)
	if err != nil {
		return false
	}
	// Shopee Console issues a dedicated "Live Push Partner Key" for Push Mechanism;
	// accept it (SHOPEE_LIVE_PUSH_PARTNER_KEY) alongside the app partner key.
	keys := [][]byte{s.partnerKey}
	if pk := strings.TrimSpace(os.Getenv("SHOPEE_LIVE_PUSH_PARTNER_KEY")); pk != "" {
		keys = append([][]byte{[]byte(pk)}, keys...)
	}
	for _, key := range keys {
		mac := hmac.New(sha256.New, key)
		_, _ = mac.Write([]byte(callbackURL))
		_, _ = mac.Write([]byte("|"))
		_, _ = mac.Write(rawBody)
		if hmac.Equal(mac.Sum(nil), gotBytes) {
			return true
		}
	}
	return false
}

// String and GoString never print the partner key.
func (s *Signer) String() string {
	return fmt.Sprintf("Signer{PartnerID:%d PartnerKey:[REDACTED]}", s.partnerID)
}
func (s *Signer) GoString() string { return s.String() }

// ShopAuth identifies the shop a call is made for. It never prints the token.
type ShopAuth struct {
	ShopID      int64
	AccessToken string
}

func (a ShopAuth) String() string {
	return fmt.Sprintf("ShopAuth{ShopID:%d AccessToken:[REDACTED]}", a.ShopID)
}
func (a ShopAuth) GoString() string { return a.String() }
