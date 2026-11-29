package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"testing"

	"github.com/vkuryndin/userflow/models"
)

func TestListJSONInvalidation(t *testing.T) {
	s := NewUserService()
	check := func() string {
		t.Helper()
		var expected bytes.Buffer
		if err := json.NewEncoder(&expected).Encode(s.List()); err != nil {
			t.Fatal(err)
		}
		got, err := s.ListJSON()
		if err != nil || got != expected.String() {
			t.Fatalf("got %q (%v), want %q", got, err, expected.String())
		}
		if again, err := s.ListJSON(); err != nil || again != got {
			t.Fatalf("cached response %q (%v)", again, err)
		}
		return got
	}
	empty := check()
	a := s.Create(models.UserInput{Name: "Алиса <&>", Email: "a@example.com"})
	b := s.Create(models.UserInput{Name: "Bob", Email: "b@example.com"})
	before := check()
	if before == empty {
		t.Fatal("create did not invalidate")
	}
	s.Update(a.ID, models.UserInput{Name: "Updated", Email: "u@example.com"})
	if check() == before {
		t.Fatal("update did not invalidate")
	}
	if _, ok := s.Update(999, models.UserInput{}); ok || s.Delete(999) {
		t.Fatal("unexpected mutation")
	}
	check()
	s.Delete(a.ID)
	check()
	s.Delete(b.ID)
	if check() != empty {
		t.Fatal("delete did not invalidate")
	}
}

func TestListJSONConcurrent(t *testing.T) {
	s := NewUserService()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				body, err := s.ListJSON()
				var users []models.User
				if err != nil || json.Unmarshal([]byte(body), &users) != nil || users == nil {
					t.Errorf("invalid snapshot: %q, %v", body, err)
					return
				}
				for k := 1; k < len(users); k++ {
					if users[k-1].ID >= users[k].ID {
						t.Error("snapshot not sorted")
						return
					}
				}
			}
		}()
	}
	for i := 0; i < 100; i++ {
		u := s.Create(models.UserInput{Name: "A", Email: "a@example.com"})
		s.Update(u.ID, models.UserInput{Name: "B", Email: "b@example.com"})
		s.Delete(u.ID)
	}
	wg.Wait()
	body, err := s.ListJSON()
	if err != nil || body != "[]\n" {
		t.Fatalf("stale final snapshot: %q (%v)", body, err)
	}
}

// Compare the original list+encoder path with the cached path under identical
// read-only workloads. This isolates the list layer, not network latency.
func BenchmarkListJSON(b *testing.B) {
	for _, n := range []int{0, 100} {
		b.Run(fmt.Sprintf("users=%d", n), func(b *testing.B) {
			s := NewUserService()
			for i := 0; i < n; i++ {
				s.Create(models.UserInput{Name: "Alice", Email: "a@example.com"})
			}
			if _, err := s.ListJSON(); err != nil {
				b.Fatal(err)
			}
			b.Run("uncached", func(b *testing.B) {
				b.ReportAllocs()
				b.RunParallel(func(pb *testing.PB) {
					for pb.Next() {
						if err := json.NewEncoder(io.Discard).Encode(s.List()); err != nil {
							b.Error(err)
						}
					}
				})
			})
			b.Run("cached", func(b *testing.B) {
				b.ReportAllocs()
				b.RunParallel(func(pb *testing.PB) {
					for pb.Next() {
						body, err := s.ListJSON()
						if err != nil {
							b.Error(err)
						}
						if _, err := io.WriteString(io.Discard, body); err != nil {
							b.Error(err)
						}
					}
				})
			})
		})
	}
}
