package services

import (
	"encoding/json"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/vkuryndin/userflow/models"
)

// UserService owns the in-memory data and serializes mutations.
type UserService struct {
	mu       sync.RWMutex
	users    map[int]models.User
	nextID   int
	listJSON atomic.Pointer[string]
}

func NewUserService() *UserService {
	return &UserService{users: make(map[int]models.User)}
}

// copyLocked builds a copy. The caller holds mu for reading or writing.
func (s *UserService) copyLocked() []models.User {
	users := make([]models.User, 0, len(s.users))
	for _, user := range s.users {
		users = append(users, user)
	}
	return users
}

func sortUsers(users []models.User) {
	sort.Slice(users, func(i, j int) bool { return users[i].ID < users[j].ID })
}

func (s *UserService) List() []models.User {
	s.mu.RLock()
	users := s.copyLocked()
	s.mu.RUnlock()
	sortUsers(users)
	return users
}

// ListJSON returns an immutable JSON snapshot of the sorted list. It is built
// lazily after a successful mutation; repeated reads need no mutex or encoding.
// The trailing newline preserves the original json.Encoder response format.
func (s *UserService) ListJSON() (string, error) {
	if cached := s.listJSON.Load(); cached != nil {
		return *cached, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if cached := s.listJSON.Load(); cached != nil {
		return *cached, nil
	}
	users := s.copyLocked()
	sortUsers(users)
	data, err := json.Marshal(users)
	if err != nil {
		return "", err
	}
	body := string(data) + "\n"
	s.listJSON.Store(&body)
	return body, nil
}

func (s *UserService) Get(id int) (models.User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, ok := s.users[id]
	return user, ok
}

func (s *UserService) Create(input models.UserInput) models.User {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	user := models.User{ID: s.nextID, Name: input.Name, Email: input.Email}
	s.users[user.ID] = user
	s.listJSON.Store(nil)
	return user
}

func (s *UserService) Update(id int, input models.UserInput) (models.User, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[id]; !ok {
		return models.User{}, false
	}
	user := models.User{ID: id, Name: input.Name, Email: input.Email}
	s.users[id] = user
	s.listJSON.Store(nil)
	return user, true
}

func (s *UserService) Delete(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[id]; !ok {
		return false
	}
	delete(s.users, id)
	s.listJSON.Store(nil)
	return true
}
