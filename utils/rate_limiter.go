package utils

import (
	"net/http"

	"golang.org/x/time/rate"
)

func RateLimitMiddleware(limiter *rate.Limiter, rejected http.HandlerFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if limiter != nil && !limiter.Allow() {
				w.Header().Set("Retry-After", "1")
				rejected(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
