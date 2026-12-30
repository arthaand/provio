// Package health is the per-module health contract (architecture review:
// operability). Each module reports its own state; the worker serves the
// report on its internal port (/healthz/modules).
package health

import (
	"context"
	"sort"
	"sync"
	"time"
)

// Status of a module, from best to worst.
type Status string

const (
	OK       Status = "ok"       // working as expected
	Degraded Status = "degraded" // works, but needs a look (backlog, failures)
	Down     Status = "down"     // cannot do its job
)

func rank(s Status) int {
	switch s {
	case Down:
		return 2
	case Degraded:
		return 1
	}
	return 0
}

// Check is one module's report.
type Check struct {
	Module     string         `json:"module"`
	Status     Status         `json:"status"`
	Reason     string         `json:"reason,omitempty"`
	Detail     map[string]any `json:"detail,omitempty"`
	DurationMS int64          `json:"duration_ms"`
}

// Checker reports one module's health.
type Checker interface {
	HealthCheck(ctx context.Context) Check
}

// Func adapts a function to Checker.
type Func func(ctx context.Context) Check

func (f Func) HealthCheck(ctx context.Context) Check { return f(ctx) }

// Report is the state of every module; Status is the worst of them.
type Report struct {
	Status    Status    `json:"status"`
	Modules   []Check   `json:"modules"`
	CheckedAt time.Time `json:"checked_at"`
}

// Run asks every checker at once; a checker that does not answer within
// timeout is reported down.
func Run(ctx context.Context, timeout time.Duration, checkers map[string]Checker) Report {
	rep := Report{Status: OK, CheckedAt: time.Now().UTC()}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for name, c := range checkers {
		wg.Add(1)
		go func(name string, c Checker) {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			start := time.Now()
			done := make(chan Check, 1)
			go func() { done <- c.HealthCheck(cctx) }()
			var res Check
			select {
			case res = <-done:
			case <-cctx.Done():
				res = Check{Status: Down, Reason: "no answer within " + timeout.String()}
			}
			res.Module = name
			if res.Status == "" {
				res.Status = OK
			}
			res.DurationMS = time.Since(start).Milliseconds()
			mu.Lock()
			rep.Modules = append(rep.Modules, res)
			if rank(res.Status) > rank(rep.Status) {
				rep.Status = res.Status
			}
			mu.Unlock()
		}(name, c)
	}
	wg.Wait()
	sort.Slice(rep.Modules, func(i, j int) bool { return rep.Modules[i].Module < rep.Modules[j].Module })
	return rep
}

// Fail reports a module that could not read its own state.
func Fail(err error) Check {
	return Check{Status: Down, Reason: err.Error()}
}
