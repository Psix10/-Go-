package auth

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrUserExists         = errors.New("user already exists")
	ErrUserNotFound       = errors.New("user not found")
	ErrInvalidCredentials = errors.New("invalid username or password")
)

type User struct {
	ID           int64
	Username     string
	PasswordHash string
}

type UserStore interface {
	Create(ctx context.Context, username, passwordHash string) (User, error)
	FindByUsername(ctx context.Context, username string) (User, error)
}

type MemoryStore struct {
	mu     sync.Mutex
	nextID int64
	users  map[string]User
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{users: make(map[string]User)}
}

func (s *MemoryStore) Create(
	ctx context.Context,
	username, passwordHash string,
) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.users[username]; exists {
		return User{}, ErrUserExists
	}

	s.nextID++

	user := User{
		ID:           s.nextID,
		Username:     username,
		PasswordHash: passwordHash,
	}
	s.users[username] = user

	return user, nil
}

func (s *MemoryStore) FindByUsername(
	ctx context.Context,
	username string,
) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	user, exists := s.users[username]
	if !exists {
		return User{}, ErrUserNotFound
	}

	return user, nil
}
