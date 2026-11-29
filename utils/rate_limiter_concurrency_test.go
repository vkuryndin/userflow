package utils

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

// A single factory must share the same global budget across CRUD routes.
func TestRateLimiterSharedBurstConcurrent(t *testing.T) {
	const burst = 32
	middleware := RateLimitMiddleware(rate.NewLimiter(0, burst), func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) })
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	routes := []http.Handler{middleware(next), middleware(next)}
	var wg sync.WaitGroup
	var accepted atomic.Int64
	start := make(chan struct{})
	for i := 0; i < 256; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			w := httptest.NewRecorder()
			routes[i%2].ServeHTTP(w, httptest.NewRequest("GET", "/api/users", nil))
			switch w.Code {
			case 200:
				accepted.Add(1)
			case 429:
			default:
				t.Errorf("unexpected status %d", w.Code)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if n := accepted.Load(); n != burst {
		t.Fatalf("accepted %d, want exactly %d globally", n, burst)
	}
}

func TestRateLimiterConcurrentRefillBound(t *testing.T) {
	const rps = 1000
	const burst = 32
	limiter := &orderedLimiter{limiter: rate.NewLimiter(rps, burst)}
	var wg sync.WaitGroup
	var accepted, rejected atomic.Int64
	start := time.Now()
	deadline := start.Add(400 * time.Millisecond)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(deadline) {
				if limiter.allow() {
					accepted.Add(1)
				} else {
					rejected.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)
	// Include all elapsed wall-clock time and one token for rounding.
	max := int64(burst) + int64(elapsed.Seconds()*rps) + 1
	if n := accepted.Load(); n > max || n <= burst || rejected.Load() == 0 {
		t.Fatalf("accepted=%d rejected=%d theoretical max=%d elapsed=%v", n, rejected.Load(), max, elapsed)
	}
	t.Logf("accepted=%d rejected=%d theoretical max=%d elapsed=%v", accepted.Load(), rejected.Load(), max, elapsed)
}

func BenchmarkRateLimiterParallel(b *testing.B) {
	for _, name := range []string{"library", "ordered"} {
		b.Run(name, func(b *testing.B) {
			limiter := rate.NewLimiter(1e9, 5000)
			allow := limiter.Allow
			if name == "ordered" {
				allow = (&orderedLimiter{limiter: limiter}).allow
			}
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					allow()
				}
			})
		})
	}
}
