package services

import (
	"sort"
	"sync"

	"github.com/vkuryndin/userflow/models"
)

// UserService owns the in-memory data and serializes mutations.
type UserService struct {
	mu     sync.RWMutex
	users  map[int]models.User
	nextID int
}

func NewUserService() *UserService {
	return &UserService{users: make(map[int]models.User)}
}

func (s *UserService) List() []models.User {
	s.mu.RLock()
	users := make([]models.User, 0, len(s.users))
	for _, user := range s.users {
		users = append(users, user)
	}
	s.mu.RUnlock()
	sort.Slice(users, func(i, j int) bool { return users[i].ID < users[j].ID })
	return users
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
	return user, true
}

func (s *UserService) Delete(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[id]; !ok {
		return false
	}
	delete(s.users, id)
	return true
}
