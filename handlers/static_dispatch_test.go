package handlers

import (
	"golang.org/x/time/rate"
	"net/http"
	"strings"
	"testing"
)

// Compare the optimized path to Gorilla ServeHTTP, including canonicalization,
// method mismatch, decoded path, query strings and dynamic IDs.
func TestStaticDispatcherPreservesMuxResponses(t *testing.T) {
	fast, _ := fixture(nil)
	other, _ := fixture(nil)
	normal := other.(*staticDispatcher).router
	cases := []struct{ method, path, body string }{
		{"GET", "/api/users", ""},
		{"POST", "/api/users", `{"name":"Alice","email":"alice@example.com"}`},
		{"GET", "/api/users?filter=x", ""},
		{"GET", "/api/%75sers", ""},
		{"GET", "/api//users?filter=x", ""},
		{"GET", "/api/users/", ""},
		{"HEAD", "/api/users", ""},
		{"PATCH", "/api/users", ""},
		{"GET", "/api/users/1", ""},
		{"PUT", "/api/users/1", `{"name":"Bob","email":"bob@example.com"}`},
		{"DELETE", "/api/users/1", ""},
		{"GET", "/api/users/1", ""},
		{"GET", "/healthz", ""},
		{"POST", "/healthz", ""},
		{"GET", "/missing", ""},
	}
	for _, tc := range cases {
		a := request(fast, tc.method, tc.path, tc.body)
		b := request(normal, tc.method, tc.path, tc.body)
		if a.Code != b.Code || a.Body.String() != b.Body.String() {
			t.Errorf("%s %s: optimized %d %q, normal %d %q", tc.method, tc.path, a.Code, a.Body.String(), b.Code, b.Body.String())
		}
		for _, key := range []string{"Content-Type", "Location", "Retry-After"} {
			if a.Header().Get(key) != b.Header().Get(key) {
				t.Errorf("%s %s: header %s mismatch", tc.method, tc.path, key)
			}
		}
	}
	// Metrics contain runtime-dependent data, compare contract rather than body.
	assertStatus(t, request(fast, http.MethodGet, "/metrics", ""), 200)
}

func TestStaticDispatcherSharedRateLimit(t *testing.T) {
	h, p := fixture(rate.NewLimiter(0, 2))
	assertStatus(t, request(h, "GET", "/api/users", ""), 200)
	assertStatus(t, request(h, "POST", "/api/users", `{"name":"Alice","email":"alice@example.com"}`), 201)
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/api/users", ""},
		{"GET", "/api/users/1", ""},
		{"DELETE", "/api/users/1", ""},
	} {
		w := request(h, tc.method, tc.path, tc.body)
		assertStatus(t, w, 429)
		if w.Body.String() != "{\"error\":\"too many requests\"}\n" || w.Header().Get("Retry-After") != "1" || w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatalf("incorrect 429 response: %q %v", w.Body.String(), w.Header())
		}
	}
	if len(p.events) != 1 || p.events[0].Action != "CREATE" {
		t.Fatalf("unexpected events: %+v", p.events)
	}
	assertStatus(t, request(h, "GET", "/healthz", ""), 200)
	w := request(h, "GET", "/metrics", "")
	assertStatus(t, w, 200)
	for _, want := range []string{
		`http_requests_total{endpoint="/api/users",method="GET",status="200"} 1`,
		`http_errors_total{endpoint="/api/users",method="GET",status="429"} 1`,
		`http_errors_total{endpoint="/api/users/{id}",method="GET",status="429"} 1`,
		`http_errors_total{endpoint="/api/users/{id}",method="DELETE",status="429"} 1`,
		`http_request_duration_seconds_count{endpoint="/api/users",method="GET"} 2`,
	} {
		if !strings.Contains(w.Body.String(), want+"\n") {
			t.Errorf("missing metric %s", want)
		}
	}
}
