package utils

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
)

type testSink struct {
	mu     sync.Mutex
	events []Event
	fail   bool
}

func (s *testSink) Store(_ context.Context, e Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, e)
	if s.fail {
		return errors.New("storage error")
	}
	return nil
}
func TestWorkerPoolDrainsEvents(t *testing.T) {
	sink := &testSink{}
	pool := NewWorkerPool(4, 8, sink, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	var wg sync.WaitGroup
	for id := 1; id <= 100; id++ {
		wg.Add(1)
		go func(id int) { defer wg.Done(); pool.Publish(Event{Action: "CREATE", UserID: id}) }(id)
	}
	wg.Wait()
	pool.Publish(Event{Action: "ERROR", Status: 400})
	pool.Close()
	pool.Close()
	pool.Publish(Event{Action: "DELETE", UserID: 999})
	if len(sink.events) != 100 {
		t.Fatalf("stored %d events", len(sink.events))
	}
	seen := map[int]bool{}
	for _, e := range sink.events {
		if e.UserID <= 0 || seen[e.UserID] || e.Timestamp.IsZero() {
			t.Fatalf("invalid event %+v", e)
		}
		seen[e.UserID] = true
	}
}
func TestWorkerPoolReportsStorageError(t *testing.T) {
	var count atomic.Int32
	pool := NewWorkerPool(1, 1, &testSink{fail: true}, slog.New(slog.NewTextHandler(io.Discard, nil)), func() { count.Add(1) })
	pool.Publish(Event{Action: "UPDATE", UserID: 1})
	pool.Close()
	if count.Load() != 1 {
		t.Fatal("storage failure not reported")
	}
}
