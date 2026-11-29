package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestWrapMethodConcurrentMetrics(t *testing.T) {
	m := New()
	const endpoint = "/api/users"
	h := m.WrapMethod(endpoint, http.MethodGet, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("reject") {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte("[]\n"))
	}))
	readMetrics := func() string {
		w := httptest.NewRecorder()
		m.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
		return w.Body.String()
	}
	if strings.Contains(readMetrics(), `http_requests_total{`) {
		t.Fatal("unused series created")
	}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			url, want := endpoint, 200
			if i%2 == 0 {
				url, want = endpoint+"?reject", 429
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
			if w.Code != want {
				t.Errorf("status %d, want %d", w.Code, want)
			}
		}(i)
	}
	wg.Wait()
	body := readMetrics()
	for _, want := range []string{
		`http_requests_total{endpoint="/api/users",method="GET",status="200"} 50`,
		`http_requests_total{endpoint="/api/users",method="GET",status="429"} 50`,
		`http_errors_total{endpoint="/api/users",method="GET",status="429"} 50`,
		`http_request_duration_seconds_count{endpoint="/api/users",method="GET"} 100`,
	} {
		if !strings.Contains(body, want+"\n") {
			t.Errorf("missing metric %s", want)
		}
	}
	if strings.Contains(body, `http_errors_total{endpoint="/api/users",method="GET",status="200"}`) {
		t.Fatal("successful request recorded as error")
	}
}

func TestStatusWriterReuse(t *testing.T) {
	m := New()
	h := m.WrapMethod("/api/users", http.MethodGet, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("reject") {
			w.WriteHeader(429)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	for i := 0; i < 100; i++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/users?reject", nil))
		if w.Code != 429 {
			t.Fatalf("status = %d", w.Code)
		}
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/users", nil))
		if w.Code != 200 || w.Body.String() != "ok" {
			t.Fatalf("status = %d, body = %q", w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	for _, want := range []string{`http_requests_total{endpoint="/api/users",method="GET",status="200"} 100`, `http_errors_total{endpoint="/api/users",method="GET",status="429"} 100`, `http_request_duration_seconds_count{endpoint="/api/users",method="GET"} 200`} {
		if !strings.Contains(w.Body.String(), want+"\n") {
			t.Errorf("missing metric %s", want)
		}
	}
}
