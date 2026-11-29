package utils

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

func TestRateLimitMiddleware(t *testing.T) {
	limiter := rate.NewLimiter(0, 2)
	handler := RateLimitMiddleware(limiter, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) })(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	for i, want := range []int{200, 200, 429, 429} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		if w.Code != want {
			t.Fatalf("request %d: %d, want %d", i, w.Code, want)
		}
		if want == 429 && w.Header().Get("Retry-After") != "1" {
			t.Fatal("missing retry header")
		}
	}
}
func TestRateLimitRefill(t *testing.T) {
	limiter := rate.NewLimiter(1000, 5000)
	start := time.Now()
	if !limiter.AllowN(start, 5000) || limiter.AllowN(start, 1) {
		t.Fatal("burst not enforced")
	}
	if !limiter.AllowN(start.Add(time.Second), 1000) || limiter.AllowN(start.Add(time.Second), 1) {
		t.Fatal("refill rate not enforced")
	}
}
func TestRateLimitDisabled(t *testing.T) {
	h := RateLimitMiddleware(nil, func(http.ResponseWriter, *http.Request) { t.Error("unexpected rejection") })(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
}
