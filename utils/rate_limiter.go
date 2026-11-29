package utils

import (
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// orderedLimiter serializes the clock read and the token reservation. In
// x/time/rate v0.7.0, Allow() reads the clock before its internal mutex;
// a delayed goroutine can otherwise move the token bucket's timestamp back.
// The underlying limiter is owned by this middleware, not used elsewhere.
type orderedLimiter struct {
	mu      sync.Mutex
	limiter *rate.Limiter
}

func (l *orderedLimiter) allow() bool {
	l.mu.Lock()
	ok := l.limiter.AllowN(time.Now(), 1)
	l.mu.Unlock()
	return ok
}

func RateLimitMiddleware(limiter *rate.Limiter, rejected http.HandlerFunc) func(http.Handler) http.Handler {
	if limiter == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	// One wrapper per router, shared by ALL CRUD routes. Never shard the burst.
	ordered := &orderedLimiter{limiter: limiter}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !ordered.allow() {
				w.Header().Set("Retry-After", "1")
				rejected(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
