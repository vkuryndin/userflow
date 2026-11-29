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
