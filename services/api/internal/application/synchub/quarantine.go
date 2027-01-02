package synchub

import (
	"context"
	"strings"
	"time"
)

// Quarantine (audit F-10): a SKU whose stock push to a channel fails for a
// reason a retry cannot fix (product abnormal or deleted in the channel, SKU
// not mapped) is set aside for that channel. Automatic jobs (EVENT,
// SCHEDULED, RETRY) skip it until RetryAfter, so the same error no longer
// repeats in every job and slows the queue. A MANUAL push still tries it, and
// any successful push releases it. Its other channels keep being pushed.

// QuarantineRetryAfter is how long an automatic job leaves the SKU alone.
const QuarantineRetryAfter = 24 * time.Hour

type QuarantineInput struct {
	SellerID     string
	VariantID    string
	ChannelCode  string
	InternalSKU  string
	ErrorCode    string
	ErrorMessage string
	RetryAfter   time.Time
}

type QuarantineRow struct {
	ID            string     `json:"id"`
	VariantID     string     `json:"variant_id"`
	ChannelCode   string     `json:"channel_code"`
	InternalSKU   string     `json:"internal_sku"`
	ProductName   string     `json:"product_name"`
	ErrorCode     string     `json:"error_code"`
	ErrorMessage  string     `json:"error_message"`
	FailureCount  int        `json:"failure_count"`
	FirstFailedAt time.Time  `json:"first_failed_at"`
	LastFailedAt  time.Time  `json:"last_failed_at"`
	RetryAfter    time.Time  `json:"retry_after"`
	Status        string     `json:"status"`
	ReleasedAt    *time.Time `json:"released_at,omitempty"`
	ReleaseReason string     `json:"release_reason,omitempty"`
}

// IsPermanentPushError reports push errors that a retry cannot fix.
func IsPermanentPushError(msg string) bool {
	m := strings.ToLower(msg)
	for _, marker := range []string{
		"status is abnormal", "item_not_found", "model_not_found", "cannot_edit_vsku", "item_uneditable",
		"not_belong_shop", "has been deleted", "is deleted", "belum terpetakan", "membutuhkan item_id terdaftar",
	} {
		if strings.Contains(m, marker) {
			return true
		}
	}
	// Shopee answers "... not found" / "... not exist" for removed listings.
	return strings.HasPrefix(m, "shopee") && (strings.Contains(m, "not found") || strings.Contains(m, "not exist"))
}

func (s *Service) quarantine(ctx context.Context, claim *WorkerJobClaim, item WorkerClaimedItem, channel, code, msg string) {
	if item.VariantID == "" {
		return
	}
	if err := s.store.QuarantineSKU(ctx, QuarantineInput{
		SellerID: claim.SellerID, VariantID: item.VariantID, ChannelCode: channel, InternalSKU: item.InternalSKU,
		ErrorCode: code, ErrorMessage: msg, RetryAfter: time.Now().UTC().Add(QuarantineRetryAfter),
	}); err != nil {
		s.logger.Warn("synchub quarantine failed", "sku", item.InternalSKU, "channel", channel, "err", err)
		return
	}
	s.logger.Info("synchub sku quarantined", "sku", item.InternalSKU, "channel", channel, "code", code)
}

func (o *Operations) ListQuarantine(ctx context.Context, sellerID, status string, limit int) ([]QuarantineRow, error) {
	s := o.svc
	status = strings.ToUpper(strings.TrimSpace(status))
	if status != "" && status != "ACTIVE" && status != "RELEASED" {
		status = "ACTIVE"
	}
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	return s.store.ListQuarantine(ctx, sellerID, status, limit)
}

// ReleaseQuarantine lets automatic jobs push the SKU again and queues a push
// of its current stock.
func (o *Operations) ReleaseQuarantine(ctx context.Context, sellerID, id, actor string) (QuarantineRow, error) {
	s := o.svc
	row, err := s.store.ReleaseQuarantine(ctx, sellerID, id, actor)
	if err == nil && row.VariantID != "" {
		s.TriggerAutoInventorySync(ctx, sellerID, []string{row.VariantID}, "QUARANTINE_RELEASED")
	}
	return row, err
}
