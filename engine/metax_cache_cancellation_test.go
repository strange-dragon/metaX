package engine

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

// A transient cancellation is shared by waiters on that load, but must not
// reserve the cache key or replace a later caller's successful result.
func TestTTLCacheRetriesAfterCoalescedCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newTTLCache[int](time.Hour, 2)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		const key = "movie"
		started := make(chan struct{})
		results := make(chan error, 2)
		go func() {
			_, err := c.do(key, func() (int, error) {
				close(started)
				<-ctx.Done()
				return 99, ctx.Err()
			})
			results <- err
		}()
		<-started
		duplicateLoad := errors.New("duplicate load ran")
		go func() {
			_, err := c.do(key, func() (int, error) { return 0, duplicateLoad })
			results <- err
		}()
		// Both calls have blocked: the loader on ctx and the waiter on the
		// same singleflight key. No wall-clock sleep or scheduling race.
		synctest.Wait()
		cancel()
		for range 2 {
			if err := <-results; !errors.Is(err, context.Canceled) {
				t.Fatalf("coalesced load error = %v; want context.Canceled", err)
			}
		}
		if got, ok := c.get(key); ok {
			t.Fatalf("cached unsuccessful load: %d", got)
		}

		got, err := c.do(key, func() (int, error) { return 7, nil })
		if got != 7 || err != nil {
			t.Fatalf("retry = (%d, %v); want (7, nil)", got, err)
		}
		if got, ok := c.get(key); !ok || got != 7 {
			t.Fatalf("cached retry = (%d, %t); want (7, true)", got, ok)
		}
	})
}
