package synchronization

import (
	"context"
	"errors"
	"testing"
	"time"

	syncdomain "sentrix/api/internal/domain/synchronization"
	"sentrix/api/internal/ports/repositories"
)

type fakeOutbox struct {
	pending   []repositories.OutboxMessage
	published []string
	failed    map[string]bool // id -> dead
}

func (f *fakeOutbox) ClaimPending(context.Context, time.Time, time.Duration, int) ([]repositories.OutboxMessage, error) {
	out := f.pending
	f.pending = nil
	return out, nil
}
func (f *fakeOutbox) MarkPublished(_ context.Context, id string, _ time.Time) error {
	f.published = append(f.published, id)
	return nil
}
func (f *fakeOutbox) MarkFailed(_ context.Context, id string, _ time.Time, dead bool) error {
	f.failed[id] = dead
	return nil
}

type fakePublisher struct{ failIDs map[string]bool }

func (p fakePublisher) Publish(_ context.Context, e syncdomain.Event) error {
	if p.failIDs[e.ID] {
		return errors.New("broker unavailable")
	}
	return nil
}

func TestRelayPublishesAndDeadLetters(t *testing.T) {
	repo := &fakeOutbox{failed: map[string]bool{}, pending: []repositories.OutboxMessage{
		{Event: syncdomain.Event{ID: "ok"}, Attempts: 1},
		{Event: syncdomain.Event{ID: "retry"}, Attempts: 2},
		{Event: syncdomain.Event{ID: "dead"}, Attempts: 10},
	}}
	r := NewRelay(repo, fakePublisher{failIDs: map[string]bool{"retry": true, "dead": true}}, nil)

	n, err := r.RunOnce(context.Background(), 10)
	if err != nil || n != 1 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	if len(repo.published) != 1 || repo.published[0] != "ok" {
		t.Fatalf("published = %v", repo.published)
	}
	if dead, ok := repo.failed["retry"]; !ok || dead {
		t.Fatalf("retry event must be rescheduled, not dead: %v", repo.failed)
	}
	if dead := repo.failed["dead"]; !dead {
		t.Fatalf("event at max attempts must be dead-lettered: %v", repo.failed)
	}
}
