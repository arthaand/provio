package health

import (
	"context"
	"testing"
	"time"
)

func TestRunReportsWorstStatusAndTimeouts(t *testing.T) {
	rep := Run(context.Background(), 50*time.Millisecond, map[string]Checker{
		"a": Func(func(context.Context) Check { return Check{} }),
		"b": Func(func(context.Context) Check { return Check{Status: Degraded, Reason: "backlog"} }),
		"c": Func(func(ctx context.Context) Check { <-ctx.Done(); time.Sleep(10 * time.Millisecond); return Check{} }),
	})
	if rep.Status != Down || len(rep.Modules) != 3 {
		t.Fatalf("report %+v", rep)
	}
	got := map[string]Status{}
	for _, m := range rep.Modules {
		got[m.Module] = m.Status
	}
	if got["a"] != OK || got["b"] != Degraded || got["c"] != Down {
		t.Fatalf("statuses %v", got)
	}
}
