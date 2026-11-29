package services

import (
	"github.com/vkuryndin/userflow/models"
	"sync"
	"testing"
)

func TestUserServiceCRUD(t *testing.T) {
	s := NewUserService()
	if list := s.List(); list == nil || len(list) != 0 {
		t.Fatalf("expected empty non-nil slice: %v", list)
	}
	input := models.UserInput{Name: "Alice", Email: "alice@example.com"}
	a, b := s.Create(input), s.Create(input)
	if a.ID != 1 || b.ID != 2 {
		t.Fatalf("unexpected IDs: %d %d", a.ID, b.ID)
	}
	if got, ok := s.Get(a.ID); !ok || got != a {
		t.Fatalf("get: %+v %v", got, ok)
	}
	if list := s.List(); len(list) != 2 || list[0] != a || list[1] != b {
		t.Fatalf("list: %v", list)
	}
	input.Name = "Bob"
	if got, ok := s.Update(a.ID, input); !ok || got.ID != a.ID || got.Name != "Bob" {
		t.Fatalf("update: %+v %v", got, ok)
	}
	if !s.Delete(a.ID) || s.Delete(a.ID) {
		t.Fatal("delete must succeed only once")
	}
	if _, ok := s.Get(a.ID); ok {
		t.Fatal("deleted user found")
	}
	if _, ok := s.Update(a.ID, input); ok {
		t.Fatal("missing user updated")
	}
	if c := s.Create(input); c.ID != 3 {
		t.Fatalf("ID reused: %d", c.ID)
	}
}

func TestUserServiceConcurrentCRUD(t *testing.T) {
	s := NewUserService()
	const n = 200
	ids := make(chan int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			u := s.Create(models.UserInput{Name: "Alice", Email: "a@example.com"})
			ids <- u.ID
			if _, ok := s.Get(u.ID); !ok {
				t.Error("created user missing")
			}
			if _, ok := s.Update(u.ID, models.UserInput{Name: "Bob", Email: "b@example.com"}); !ok {
				t.Error("update failed")
			}
			_ = s.List()
		}()
	}
	wg.Wait()
	close(ids)
	seen := map[int]bool{}
	for id := range ids {
		if id <= 0 || seen[id] {
			t.Fatalf("invalid or duplicate id %d", id)
		}
		seen[id] = true
	}
	if len(s.List()) != n {
		t.Fatal("incorrect user count")
	}
	for id := range seen {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			if !s.Delete(id) {
				t.Error("delete failed")
			}
		}(id)
	}
	wg.Wait()
	if len(s.List()) != 0 {
		t.Fatal("remaining users")
	}
}
