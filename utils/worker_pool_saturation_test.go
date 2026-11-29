package utils

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type gatedSink struct {
	entered chan int
	release chan struct{}
}

func (s *gatedSink) Store(ctx context.Context, event Event) error {
	select {
	case s.entered <- event.UserID:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-s.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func waitEvent(t *testing.T, ch <-chan int, want int) {
	t.Helper()
	select {
	case got := <-ch:
		if got != want {
			t.Fatalf("event %d, want %d", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timeout waiting for event %d", want)
	}
}
func waitDone(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("operation did not complete")
	}
}

func TestWorkerPoolFullQueueBackpressure(t *testing.T) {
	sink := &gatedSink{entered: make(chan int, 4), release: make(chan struct{})}
	pool := NewWorkerPool(1, 1, sink, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	var release sync.Once
	defer func() { release.Do(func() { close(sink.release) }); pool.Close() }()
	pool.Publish(Event{Action: "CREATE", UserID: 1})
	waitEvent(t, sink.entered, 1)
	pool.Publish(Event{Action: "UPDATE", UserID: 2}) // fills the sole queue slot
	started, done := make(chan struct{}), make(chan struct{})
	go func() { close(started); pool.Publish(Event{Action: "DELETE", UserID: 3}); close(done) }()
	waitDone(t, started)
	select {
	case <-done:
		t.Fatal("full queue silently accepted/dropped event without waiting")
	case <-time.After(30 * time.Millisecond):
	}
	release.Do(func() { close(sink.release) })
	waitDone(t, done)
	pool.Close()
	waitEvent(t, sink.entered, 2)
	waitEvent(t, sink.entered, 3)
	select {
	case id := <-sink.entered:
		t.Fatalf("unexpected event %d", id)
	default:
	}
}

func TestWorkerPoolCloseWhileQueueFull(t *testing.T) {
	sink := &gatedSink{entered: make(chan int, 4), release: make(chan struct{})}
	pool := NewWorkerPool(1, 1, sink, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	var release sync.Once
	defer func() { release.Do(func() { close(sink.release) }); pool.Close() }()
	pool.Publish(Event{Action: "CREATE", UserID: 1})
	waitEvent(t, sink.entered, 1)
	pool.Publish(Event{Action: "UPDATE", UserID: 2})
	done := make(chan struct{})
	go func() { pool.Close(); close(done) }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		pool.mu.Lock()
		closed := pool.closed
		pool.mu.Unlock()
		if closed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("pool did not close admission")
		}
		time.Sleep(time.Millisecond)
	}
	late := make(chan struct{})
	go func() { pool.Publish(Event{Action: "DELETE", UserID: 3}); close(late) }()
	waitDone(t, late)
	select {
	case <-done:
		t.Fatal("Close returned before draining queued events")
	default:
	}
	release.Do(func() { close(sink.release) })
	waitDone(t, done)
	waitEvent(t, sink.entered, 2)
	select {
	case id := <-sink.entered:
		t.Fatalf("unexpected event %d", id)
	default:
	}
}
