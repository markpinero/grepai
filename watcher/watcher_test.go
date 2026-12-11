package watcher

import (
	"fmt"
	"testing"
	"time"
)

// A burst larger than the channel buffer must be delivered, not dropped.
func TestFlushDoesNotDropEventsWhenChannelFull(t *testing.T) {
	const n = 5
	w := &Watcher{
		events:  make(chan FileEvent, 1),
		done:    make(chan struct{}),
		pending: make(map[string]FileEvent),
	}
	for i := 0; i < n; i++ {
		p := fmt.Sprintf("f%d", i)
		w.pending[p] = FileEvent{Type: EventModify, Path: p}
	}

	go w.flush()

	for i := 0; i < n; i++ {
		select {
		case <-w.events:
		case <-time.After(time.Second):
			t.Fatalf("got %d of %d events, rest were dropped", i, n)
		}
	}
}
