package wait

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestRealClockSleepCompletes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		if err := (RealClock{}).Sleep(t.Context(), 50*time.Millisecond); err != nil {
			t.Fatalf("Sleep returned unexpected error: %v", err)
		}
		if got := time.Since(start); got != 50*time.Millisecond {
			t.Fatalf("elapsed = %s, want 50ms", got)
		}
	})
}

func TestRealClockSleepCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		start := time.Now()
		go func() {
			done <- (RealClock{}).Sleep(ctx, time.Minute)
		}()
		synctest.Wait()
		cancel()
		err := <-done
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Sleep err = %v, want context.Canceled", err)
		}
		if got := time.Since(start); got != 0 {
			t.Fatalf("elapsed = %s, want 0", got)
		}
	})
}
