package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/vkuryndin/userflow/metrics"
	"github.com/vkuryndin/userflow/models"
	"github.com/vkuryndin/userflow/services"
	"github.com/vkuryndin/userflow/utils"
	"golang.org/x/time/rate"
)

type recordingPublisher struct {
	mu     sync.Mutex
	events []utils.Event
}

func (p *recordingPublisher) Publish(e utils.Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, e)
}
func fixture(limiter *rate.Limiter) (http.Handler, *recordingPublisher) {
	p := &recordingPublisher{}
	return NewRouter(services.NewUserService(), p, metrics.New(), limiter, slog.New(slog.NewTextHandler(io.Discard, nil))), p
}
func request(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(w, r)
	return w
}
func assertStatus(t *testing.T, w *httptest.ResponseRecorder, code int) {
	t.Helper()
	if w.Code != code {
		t.Fatalf("status %d, want %d: %s", w.Code, code, w.Body.String())
	}
}
func TestCRUDHTTP(t *testing.T) {
	h, p := fixture(nil)
	w := request(h, "GET", "/api/users", "")
	assertStatus(t, w, 200)
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatal(w.Body.String())
	}
	w = request(h, "POST", "/api/users", `{"name":" Alice ","email":"alice@example.com"}`)
	assertStatus(t, w, 201)
	var user models.User
	if err := json.Unmarshal(w.Body.Bytes(), &user); err != nil || user.ID != 1 || user.Name != "Alice" {
		t.Fatalf("create: %+v %v", user, err)
	}
	if w.Header().Get("Location") != "/api/users/1" {
		t.Fatal("missing location")
	}
	w = request(h, "GET", "/api/users/1", "")
	assertStatus(t, w, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &user); err != nil || user.Email != "alice@example.com" {
		t.Fatal("wrong user")
	}
	w = request(h, "GET", "/api/users", "")
	assertStatus(t, w, 200)
	var list []models.User
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatal("wrong list")
	}
	w = request(h, "PUT", "/api/users/1", `{"name":"Bob","email":"bob@example.com"}`)
	assertStatus(t, w, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &user); err != nil || user.ID != 1 || user.Name != "Bob" {
		t.Fatal("wrong update")
	}
	w = request(h, "DELETE", "/api/users/1", "")
	assertStatus(t, w, 204)
	if w.Body.Len() != 0 {
		t.Fatal("DELETE body must be empty")
	}
	assertStatus(t, request(h, "GET", "/api/users/1", ""), 404)
	if len(p.events) != 4 {
		t.Fatalf("unexpected events %+v", p.events)
	}
	for i, action := range []string{"CREATE", "UPDATE", "DELETE"} {
		if p.events[i].Action != action || p.events[i].UserID != 1 {
			t.Fatalf("invalid audit event %+v", p.events[i])
		}
	}
	if p.events[3].Action != "ERROR" || p.events[3].Status != 404 {
		t.Fatal("error event missing")
	}
}
func TestHTTPValidation(t *testing.T) {
	h, _ := fixture(nil)
	cases := []struct {
		method, path, body string
		code               int
	}{
		{"POST", "/api/users", "", 400}, {"POST", "/api/users", `{`, 400}, {"POST", "/api/users", `null`, 400}, {"POST", "/api/users", `[]`, 400}, {"POST", "/api/users", `{}`, 400}, {"POST", "/api/users", `{"name":" ","email":"a@example.com"}`, 400}, {"POST", "/api/users", `{"name":"A","email":"wrong"}`, 400}, {"POST", "/api/users", `{"id":7,"name":"A","email":"a@example.com"}`, 400}, {"POST", "/api/users", `{"name":"A","email":"a@example.com"} {}`, 400}, {"POST", "/api/users", `{"name":"` + strings.Repeat("a", 17000) + `","email":"a@example.com"}`, 413},
		{"GET", "/api/users/abc", "", 400}, {"GET", "/api/users/0", "", 400}, {"DELETE", "/api/users/-1", "", 400}, {"GET", "/api/users/999999999999999999999999", "", 400}, {"GET", "/api/users/999", "", 404}, {"PUT", "/api/users/999", `{"name":"A","email":"a@example.com"}`, 404}, {"DELETE", "/api/users/999", "", 404}, {"PATCH", "/api/users/1", "", 405}, {"GET", "/missing", "", 404},
	}
	for i, tc := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			w := request(h, tc.method, tc.path, tc.body)
			assertStatus(t, w, tc.code)
			var response errorResponse
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || response.Error == "" {
				t.Fatalf("invalid error response %s", w.Body.String())
			}
		})
	}
}
func TestRateLimitAndMetricsHTTP(t *testing.T) {
	h, _ := fixture(rate.NewLimiter(0, 1))
	assertStatus(t, request(h, "GET", "/api/users/123", ""), 404)
	w := request(h, "GET", "/api/users/456", "")
	assertStatus(t, w, 429)
	assertStatus(t, request(h, "GET", "/healthz", ""), 200)
	w = request(h, "GET", "/metrics", "")
	assertStatus(t, w, 200)
	text := w.Body.String()
	for _, want := range []string{`http_requests_total{endpoint="/api/users/{id}",method="GET",status="404"} 1`, `http_requests_total{endpoint="/api/users/{id}",method="GET",status="429"} 1`, `http_errors_total{endpoint="/api/users/{id}",method="GET",status="429"} 1`, `http_request_duration_seconds_count{endpoint="/api/users/{id}",method="GET"} 2`, `audit_storage_errors_total 0`} {
		if !strings.Contains(text, want) {
			t.Errorf("missing metric %s", want)
		}
	}
	if strings.Contains(text, `endpoint="/api/users/123"`) {
		t.Fatal("unbounded metric labels")
	}
}
func TestConcurrentHTTP(t *testing.T) {
	h, _ := fixture(nil)
	server := httptest.NewServer(h)
	defer server.Close()
	const n = 50
	var wg sync.WaitGroup
	ids := make(chan int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := server.Client().Post(server.URL+"/api/users", "application/json", strings.NewReader(`{"name":"Alice","email":"a@example.com"}`))
			if err != nil {
				t.Error(err)
				return
			}
			defer resp.Body.Close()
			var u models.User
			if err := json.NewDecoder(resp.Body).Decode(&u); err != nil || resp.StatusCode != 201 || u.ID <= 0 {
				t.Errorf("create: %d %+v %v", resp.StatusCode, u, err)
				return
			}
			ids <- u.ID
		}()
	}
	wg.Wait()
	close(ids)
	seen := map[int]bool{}
	for id := range ids {
		if seen[id] {
			t.Errorf("duplicate ID %d", id)
		}
		seen[id] = true
	}
	if len(seen) != n {
		t.Fatalf("created %d users", len(seen))
	}
}
