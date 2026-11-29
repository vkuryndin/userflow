package handlers

import (
	"net/http"
	"testing"
)

func TestStaticRouteMatching(t *testing.T) {
	h, _ := fixture(nil)
	cases := []struct {
		method, path string
		status       int
	}{
		{"GET", "/api/users", http.StatusOK},
		{"GET", "/api/users?filter=x", http.StatusOK},
		{"GET", "/api/%75sers", http.StatusOK},
		{"GET", "/api//users", http.StatusMovedPermanently},
		{"GET", "/api/users/", http.StatusNotFound},
		{"GET", "/api/users-extra", http.StatusNotFound},
		{"PATCH", "/api/users", http.StatusMethodNotAllowed},
		{"GET", "/api/users/123", http.StatusNotFound},
		{"GET", "/healthz", http.StatusOK},
		{"POST", "/healthz", http.StatusMethodNotAllowed},
		{"GET", "/metrics", http.StatusOK},
		{"POST", "/metrics", http.StatusMethodNotAllowed},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			w := request(h, tc.method, tc.path, "")
			assertStatus(t, w, tc.status)
			if tc.status == http.StatusMovedPermanently && w.Header().Get("Location") != "/api/users" {
				t.Fatalf("unexpected redirect %q", w.Header().Get("Location"))
			}
		})
	}
}
