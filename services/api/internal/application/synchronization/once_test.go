package synchronization

import (
	"context"
	"errors"
	"testing"

	syncdomain "PROVIO/api/internal/domain/synchronization"
)

type memInbox map[string]bool

func (m memInbox) Seen(_ context.Context, consumer, id string) (bool, error) {
	return m[consumer+"|"+id], nil
}

func (m memInbox) MarkProcessed(_ context.Context, consumer string, e syncdomain.Event) error {
	m[consumer+"|"+e.ID] = true
	return nil
}

func TestOnceMarksOnlyAfterSuccess(t *testing.T) {
	inbox := memInbox{}
	calls, fail := 0, true
	h := Once("c", inbox, func(context.Context, syncdomain.Event) error {
		calls++
		if fail {
			return errors.New("down")
		}
		return nil
	})
	e := syncdomain.Event{ID: "e1"}
	if err := h(context.Background(), e); err == nil || inbox["c|e1"] {
		t.Fatal("a failure must surface and leave the event unmarked")
	}
	fail = false
	if err := h(context.Background(), e); err != nil || !inbox["c|e1"] {
		t.Fatalf("success must mark: err=%v", err)
	}
	if err := h(context.Background(), e); err != nil || calls != 2 {
		t.Fatalf("a handled event must be skipped: calls=%d", calls)
	}
}
