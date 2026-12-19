package engine

import (
	"context"
	"testing"
	"time"
)

func TestFanoutCanceledWaitDoesNotUseReleasedSlot(t *testing.T) {
	limiter := newFanoutLimiter(1)
	release := limiter.acquire()
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	result := make(chan bool, 1)
	go func() {
		close(started)
		free, ok := limiter.acquireContext(ctx)
		if ok {
			free()
		}
		result <- ok
	}()
	<-started
	cancel()
	release()
	select {
	case ok := <-result:
		if ok {
			t.Fatal("canceled waiter obtained a slot")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceled waiter did not exit")
	}
	free, ok := limiter.acquireContext(context.Background())
	if !ok {
		t.Fatal("normal waiter could not acquire slot")
	}
	free()
}

func TestTTLCacheKeepsOneQueueEntryAcrossRefills(t *testing.T) {
	c := newTTLCache[int](time.Hour, 2)
	for i := 0; i < 6; i++ {
		c.put("a", i)
		current := c.entries["a"]
		current.expiresAt = time.Now().Add(-time.Hour)
		c.entries["a"] = current
		if _, ok := c.get("a"); ok {
			t.Fatal("expired item returned")
		}
		if len(c.order) != 0 {
			t.Fatalf("expired queue entry retained: %v", c.order)
		}
	}
	c.put("a", 6)
	c.put("b", 7)
	c.put("c", 8)
	if _, ok := c.get("a"); ok {
		t.Fatal("oldest live entry should have been evicted")
	}
	if _, ok := c.get("b"); !ok {
		t.Fatal("newer live entry was evicted")
	}
}
