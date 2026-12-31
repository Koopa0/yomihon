package snapshot

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

// TestRunScanner holds the loop's clock: one scan each interval, none once it is
// told to stop.
func TestRunScanner(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var at []time.Duration
		start := time.Now()
		done := make(chan struct{})
		go func() {
			defer close(done)
			runScanner(ctx, func() { at = append(at, time.Since(start)) })
		}()
		time.Sleep(2*scanInterval + time.Second)
		cancel()
		<-done
		if len(at) != 2 || at[0] != scanInterval || at[1] != 2*scanInterval {
			t.Errorf("scans at %v, want one each %v", at, scanInterval)
		}
	})
}
