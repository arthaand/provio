package shopee

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"sentrix/api/internal/domain/synchronization"
	"sentrix/api/internal/ports/providers"
	"sentrix/api/internal/ports/repositories"
)

// Pusher implements providers.StockPusher with v2.product.update_stock.
type Pusher struct {
	client *Client
	creds  providers.CredentialStore
	now    func() time.Time
}

func NewPusher(client *Client, creds providers.CredentialStore) *Pusher {
	return &Pusher{client: client, creds: creds, now: time.Now}
}

// PushStock sets seller_stock for one model and returns the quantity Shopee
// confirmed. Every failure is a *synchronization.ProviderFailure.
func (p *Pusher) PushStock(ctx context.Context, merchantID string, t providers.StockPushTarget) (providers.StockPushResult, error) {
	cred, err := p.creds.GetShopCredential(ctx, merchantID, t.StoreID)
	if errors.Is(err, repositories.ErrNotFound) {
		return providers.StockPushResult{}, fail(synchronization.FailureAuthRequired, "credential_missing",
			"store has no stored credential; authorize the store", "")
	}
	if err != nil {
		return providers.StockPushResult{}, fail(synchronization.FailureTransient, "credential_unavailable",
			"credential could not be loaded", "")
	}
	if !cred.AccessExpiresAt.IsZero() && !p.now().Before(cred.AccessExpiresAt) {
		return providers.StockPushResult{}, fail(synchronization.FailureAuthRequired, "access_token_expired",
			"access token expired; the store must be re-authorized", "")
	}
	shopID, err := strconv.ParseInt(t.ExternalStoreID, 10, 64)
	if err != nil || shopID <= 0 {
		return providers.StockPushResult{}, fail(synchronization.FailurePermanent, "invalid_shop_id",
			"store external id is not a Shopee shop id", "")
	}

	req := UpdateStockRequest{
		ItemID: t.ItemID,
		StockList: []StockItem{{
			ModelID:     t.ModelID,
			SellerStock: []SellerStock{{LocationID: t.LocationID, Stock: t.Quantity}},
		}},
	}
	res, err := p.client.UpdateStock(ctx, ShopAuth{ShopID: shopID, AccessToken: cred.AccessToken}, req)
	if err != nil {
		var apiErr *APIError
		switch {
		case errors.As(err, &apiErr):
			// For a partial failure the per-model reason is more precise than the
			// top-level "check failure_list" message.
			if apiErr.Class == ClassPartialFailure {
				if f, ok := findFailure(res.Failed, t.ModelID); ok {
					return providers.StockPushResult{}, fail(kindOf(Classify("", f.FailedReason)),
						apiErr.Code, f.FailedReason, apiErr.RequestID)
				}
			}
			return providers.StockPushResult{}, fail(kindOf(apiErr.Class), apiErr.Code, apiErr.Message, apiErr.RequestID)
		case errors.Is(err, ErrInvalidRequest):
			return providers.StockPushResult{}, fail(synchronization.FailurePermanent, "invalid_request", err.Error(), "")
		default:
			return providers.StockPushResult{}, fail(synchronization.FailureTransient, "decode_error",
				"response could not be read", "")
		}
	}

	for _, s := range res.Applied {
		if s.ModelID != t.ModelID {
			continue
		}
		if t.LocationID != "" && s.LocationID != t.LocationID {
			continue
		}
		if s.Stock != t.Quantity {
			// Do not treat a different value as success; someone must look at it.
			return providers.StockPushResult{}, fail(synchronization.FailureNeedsReview, "confirmed_qty_mismatch",
				"Shopee confirmed "+strconv.FormatInt(s.Stock, 10)+" instead of "+strconv.FormatInt(t.Quantity, 10), "")
		}
		return providers.StockPushResult{ConfirmedQty: s.Stock}, nil
	}
	if f, ok := findFailure(res.Failed, t.ModelID); ok {
		return providers.StockPushResult{}, fail(kindOf(Classify("", f.FailedReason)), "model_failed", f.FailedReason, "")
	}
	// No error, but the model is neither in success_list nor in failure_list.
	return providers.StockPushResult{}, fail(synchronization.FailureNeedsReview, "unconfirmed",
		"Shopee did not confirm the model in its response", "")
}

// kindOf maps a Shopee error class to the provider-independent failure kind.
func kindOf(c ErrorClass) synchronization.FailureKind {
	switch c {
	case ClassRetryable:
		return synchronization.FailureTransient
	case ClassStockBelowReserved, ClassBlocked, ClassNeedsModelID, ClassNeedsLocationID, ClassPartialFailure:
		return synchronization.FailureNeedsReview
	default: // ClassNotFound, ClassInvalidRequest, ClassUnknown
		return synchronization.FailurePermanent
	}
}

func findFailure(list []ModelFailure, modelID int64) (ModelFailure, bool) {
	for _, f := range list {
		if f.ModelID == modelID {
			return f, true
		}
	}
	return ModelFailure{}, false
}

func fail(kind synchronization.FailureKind, code, message, requestID string) error {
	code = strings.TrimSpace(code)
	if len(message) > 400 {
		message = message[:400]
	}
	return &synchronization.ProviderFailure{Kind: kind, Code: code, Message: message, RequestID: requestID}
}
