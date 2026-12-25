package wait

import (
	"context"
	"testing"
	"time"

	"github.com/Hedronite/scry/internal/exitcode"
	"github.com/Hedronite/scry/internal/report"
)

func TestDefaultTimeoutAndFailFastGuards(t *testing.T) {
	if DefaultTimeout != 60*time.Second {
		t.Fatalf("DefaultTimeout = %s, want 60s", DefaultTimeout)
	}
	if failFast(report.Document{Observed: false, Error: nil}) {
		t.Fatal("unobserved nil-error document must not fail fast")
	}
	if failFast(report.Document{Observed: true, Error: &report.ErrorBody{Code: exitcode.AuthRejected}}) {
		t.Fatal("observed document must not fail fast")
	}
}

func TestRunZeroTimeoutAndExactDeadline(t *testing.T) {
	start := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	clk := &fakeClock{now: start}
	d := Run(t.Context(), 0, &script{obs: []report.Observation{notReady(), ready(1, 1)}}, clk)
	if d.Wait == nil || d.Wait.Outcome != report.WaitReady || d.Wait.Polls != 2 {
		t.Fatalf("zero-timeout run wait = %+v, want ready after 2 polls", d.Wait)
	}

	exactClk := &fakeClock{now: start}
	o := &advancingObserver{clk: exactClk, step: time.Second, obs: notReady()}
	d = Run(t.Context(), time.Second, o, exactClk)
	if d.Wait == nil || d.Wait.Outcome != report.WaitTimeout || d.Wait.Polls != 1 || len(exactClk.sleeps) != 0 {
		t.Fatalf("exact-deadline run wait=%+v sleeps=%v, want timeout after 1 poll with no sleep", d.Wait, exactClk.sleeps)
	}

	cancelCtx, cancel := context.WithCancel(t.Context())
	cancel()
	cancelClk := &fakeClock{now: start}
	d = Run(cancelCtx, time.Minute, &script{obs: []report.Observation{notReady()}}, cancelClk)
	if d.Wait == nil || d.Wait.Outcome != report.WaitTimeout || len(cancelClk.sleeps) != 0 {
		t.Fatalf("canceled run wait=%+v sleeps=%v, want timeout with no sleep", d.Wait, cancelClk.sleeps)
	}
}

type advancingObserver struct {
	clk  *fakeClock
	step time.Duration
	obs  report.Observation
}

func (a *advancingObserver) Observe(context.Context) report.Observation {
	a.clk.now = a.clk.now.Add(a.step)
	return a.obs
}
