package handlers

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vkuryndin/userflow/metrics"
	"github.com/vkuryndin/userflow/models"
	"github.com/vkuryndin/userflow/services"
	"golang.org/x/time/rate"
)

type benchmarkWriter struct {
	header http.Header
	status int
}

func (w *benchmarkWriter) Header() http.Header               { return w.header }
func (w *benchmarkWriter) WriteHeader(status int)            { w.status = status }
func (w *benchmarkWriter) Write(p []byte) (int, error)       { return len(p), nil }
func (w *benchmarkWriter) WriteString(s string) (int, error) { return len(s), nil }

// Benchmark the complete in-process routing, limiter, handler and metrics path.
// The high benchmark-only limit avoids throttling and does not change config.
func BenchmarkListHTTP(b *testing.B) {
	for _, n := range []int{0, 100} {
		b.Run(fmt.Sprintf("users=%d", n), func(b *testing.B) {
			users := services.NewUserService()
			for i := 0; i < n; i++ {
				users.Create(models.UserInput{Name: "Alice", Email: "a@example.com"})
			}
			h := NewRouter(users, &recordingPublisher{}, metrics.New(), rate.NewLimiter(1e9, 5000), slog.New(slog.NewTextHandler(io.Discard, nil)))
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/users", nil))
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				w := &benchmarkWriter{header: make(http.Header)}
				r := httptest.NewRequest("GET", "/api/users", nil)
				for pb.Next() {
					w.status = 0
					h.ServeHTTP(w, r)
					if w.status != http.StatusOK {
						b.Errorf("unexpected status %d", w.status)
						return
					}
				}
			})
		})
	}
}
