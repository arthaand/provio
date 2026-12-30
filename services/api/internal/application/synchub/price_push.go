package synchub

import (
	"context"
	"errors"
	"strings"
)

// ErrPricePushUnsupported: the channel cannot take a price from PROViO yet.
var ErrPricePushUnsupported = errors.New("channel belum mendukung update harga dari PROViO")

// VariantPricePusher is a channel adapter that can change the price of one listing variant.
type VariantPricePusher interface {
	PushVariantPrice(ctx context.Context, sellerID, channelAccountID, externalProductID, externalVariantID string, price float64) error
}

// PushVariantPrice sets the price of one listing variant on its marketplace.
func (s *Service) PushVariantPrice(ctx context.Context, channelCode, sellerID, channelAccountID, externalProductID, externalVariantID string, price float64) error {
	if !s.integrationEnabled() {
		return ErrIntegrationDisabled
	}
	a, ok := s.getAdapter(strings.ToUpper(strings.TrimSpace(channelCode)))
	if !ok {
		return ErrPricePushUnsupported
	}
	p, ok := a.(VariantPricePusher)
	if !ok {
		return ErrPricePushUnsupported
	}
	return p.PushVariantPrice(ctx, sellerID, channelAccountID, externalProductID, externalVariantID, price)
}
