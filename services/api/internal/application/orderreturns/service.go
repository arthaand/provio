// Package orderreturns receives goods of marketplace returns and failed
// deliveries back into stock after inspection (audit F-05).
package orderreturns

import (
	"context"
	"fmt"
	"strings"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/ports/repositories"
)

var statuses = map[string]bool{"": true, "AWAITING": true, "RECEIVED": true, "CLOSED": true}

type Service struct {
	repo repositories.OrderReturnRepository
}

func NewService(repo repositories.OrderReturnRepository) *Service {
	return &Service{repo: repo}
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{apperr.ErrInvalidInput}, args...)...)
}

func (s *Service) List(ctx context.Context, merchantID, status string, limit int) ([]repositories.OrderReturnView, error) {
	status = strings.ToUpper(strings.TrimSpace(status))
	if !statuses[status] {
		return nil, invalid("status must be AWAITING, RECEIVED or CLOSED")
	}
	if limit <= 0 || limit > 1000 {
		limit = 300
	}
	return s.repo.ListReturns(ctx, merchantID, status, limit)
}

// Receive books the inspected goods: sellable units back to on_hand, damaged
// units to the damaged bucket (not sellable).
func (s *Service) Receive(ctx context.Context, merchantID, returnID string, in repositories.ReceiveReturnInput) (repositories.OrderReturnView, error) {
	if in.Sellable < 0 || in.Damaged < 0 {
		return repositories.OrderReturnView{}, invalid("quantities cannot be negative")
	}
	if in.Sellable+in.Damaged == 0 {
		return repositories.OrderReturnView{}, invalid("enter at least one received unit, or close the return when nothing came back")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len(in.Note) > 500 {
		return repositories.OrderReturnView{}, invalid("note is up to 500 characters")
	}
	return s.repo.ReceiveReturn(ctx, merchantID, strings.TrimSpace(returnID), in)
}

// Close ends a return whose goods never came back; stock is not changed.
func (s *Service) Close(ctx context.Context, merchantID, returnID, note, actorID string) (repositories.OrderReturnView, error) {
	note = strings.TrimSpace(note)
	if note == "" || len(note) > 500 {
		return repositories.OrderReturnView{}, invalid("a reason (up to 500 characters) is required to close a return")
	}
	return s.repo.CloseReturn(ctx, merchantID, strings.TrimSpace(returnID), note, actorID)
}
