package handlers

import (
	"encoding/json"
	"testing"

	"github.com/vkuryndin/userflow/models"
)

func TestListHTTPAfterMutations(t *testing.T) {
	h, _ := fixture(nil)
	check := func(want ...models.User) {
		t.Helper()
		w := request(h, "GET", "/api/users", "")
		assertStatus(t, w, 200)
		if w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatal("unexpected content type")
		}
		if len(want) == 0 {
			want = []models.User{}
		}
		body, err := json.Marshal(want)
		if err != nil || w.Body.String() != string(body)+"\n" {
			t.Fatalf("unexpected list: %q, want %q", w.Body.String(), body)
		}
	}
	check()
	check()
	a := models.User{ID: 1, Name: "Алиса", Email: "a@example.com"}
	b := models.User{ID: 2, Name: "Bob", Email: "b@example.com"}
	assertStatus(t, request(h, "POST", "/api/users", `{"name":"Алиса","email":"a@example.com"}`), 201)
	check(a)
	assertStatus(t, request(h, "POST", "/api/users", `{"name":"Bob","email":"b@example.com"}`), 201)
	check(a, b)
	assertStatus(t, request(h, "PUT", "/api/users/1", `{"name":"Updated","email":"u@example.com"}`), 200)
	a.Name, a.Email = "Updated", "u@example.com"
	check(a, b)
	assertStatus(t, request(h, "DELETE", "/api/users/1", ""), 204)
	check(b)
	assertStatus(t, request(h, "DELETE", "/api/users/2", ""), 204)
	check()
}
