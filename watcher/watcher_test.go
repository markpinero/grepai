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

// While flush #1 is blocked on a full queue, flush #2 must not overtake it:
// a stale delete delivered after a newer create would drop a live file.
func TestFlushKeepsBatchOrderWhenChannelFull(t *testing.T) {
	w := &Watcher{
		events:  make(chan FileEvent, 1),
		done:    make(chan struct{}),
		pending: make(map[string]FileEvent),
	}
	for i := 0; i < 200; i++ {
		p := fmt.Sprintf("f%d", i)
		w.pending[p] = FileEvent{Type: EventModify, Path: p}
	}
	w.pending["x"] = FileEvent{Type: EventDelete, Path: "x"}

	go w.flush()
	time.Sleep(50 * time.Millisecond)
	w.pendingMu.Lock()
	w.pending["x"] = FileEvent{Type: EventCreate, Path: "x"}
	w.pendingMu.Unlock()
	go w.flush()
	time.Sleep(50 * time.Millisecond)

	var xs []EventType
	for i := 0; i < 201+1; i++ {
		select {
		case e := <-w.events:
			if e.Path == "x" {
				xs = append(xs, e.Type)
			}
		case <-time.After(time.Second):
			t.Fatalf("timed out after %d events", i)
		}
	}
	if len(xs) != 2 || xs[0] != EventDelete || xs[1] != EventCreate {
		t.Fatalf("x events = %v, want [delete create]", xs)
	}
}
