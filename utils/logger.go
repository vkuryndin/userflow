package utils

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Event describes a mutation or a rejected request without storing personal data.
type Event struct {
	Action    string    `json:"action"`
	UserID    int       `json:"userId,omitempty"`
	Status    int       `json:"status,omitempty"`
	Message   string    `json:"message,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type AuditSink interface {
	Store(context.Context, Event) error
}
type Publisher interface{ Publish(Event) }

// WorkerPool bounds asynchronous work. A full queue applies backpressure rather
// than silently dropping audit events. Close drains all accepted events.
type WorkerPool struct {
	mu           sync.Mutex
	publishers   sync.WaitGroup
	closeOnce    sync.Once
	closed       bool
	queue        chan Event
	wg           sync.WaitGroup
	sink         AuditSink
	logger       *slog.Logger
	onAuditError func()
}

func NewWorkerPool(workers, capacity int, sink AuditSink, logger *slog.Logger, onAuditError func()) *WorkerPool {
	if workers < 1 || capacity < 1 {
		panic("worker and queue sizes must be positive")
	}
	p := &WorkerPool{queue: make(chan Event, capacity), sink: sink, logger: logger, onAuditError: onAuditError}
	for i := 0; i < workers; i++ {
		p.wg.Add(1)
		go p.run()
	}
	return p
}

func (p *WorkerPool) Publish(event Event) {
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	// Admission is synchronized with Close; the potentially blocking send is not.
	p.publishers.Add(1)
	p.mu.Unlock()
	defer p.publishers.Done()
	p.queue <- event
}

func (p *WorkerPool) Close() {
	p.closeOnce.Do(func() {
		p.mu.Lock()
		p.closed = true
		p.mu.Unlock()
		// No publisher can be admitted after closed becomes true. Wait before
		// closing the channel, so admitted events are never lost or sent to a closed channel.
		p.publishers.Wait()
		close(p.queue)
	})
	p.wg.Wait()
}

func (p *WorkerPool) run() {
	defer p.wg.Done()
	for event := range p.queue {
		if event.Action == "ERROR" {
			p.logger.Warn("request rejected", "status", event.Status, "message", event.Message)
			continue
		}
		p.logger.Info("audit", "action", event.Action, "user_id", event.UserID, "timestamp", event.Timestamp)
		if p.sink != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err := p.sink.Store(ctx, event)
			cancel()
			if err != nil {
				p.logger.Error("audit storage failed", "action", event.Action, "user_id", event.UserID, "error", err)
				if p.onAuditError != nil {
					p.onAuditError()
				}
			}
		}
		// Local notification delivery: the assignment does not specify an external provider.
		p.logger.Info("notification", "action", event.Action, "user_id", event.UserID)
	}
}
