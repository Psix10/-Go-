package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

type Service struct {
	users  UserStore
	tokens *TokenManager
}

func NewService(users UserStore, tokens *TokenManager) *Service {
	return &Service{users: users, tokens: tokens}
}

var dummyHash = sync.OnceValue(func() []byte {
	hash, _ := bcrypt.GenerateFromPassword(
		[]byte("dummy-password"),
		bcrypt.DefaultCost,
	)
	return hash
})

func (s *Service) Register(
	ctx context.Context,
	username, password string,
) (User, error) {
	username = strings.TrimSpace(username)

	if n := utf8.RuneCountInString(username); n < 3 || n > 50 {
		return User{}, &ValidationError{
			Message: "username must contain from 3 to 50 characters",
		}
	}

	if len(password) < 8 || len(password) > 72 {
		return User{}, &ValidationError{
			Message: "password must contain from 8 to 72 bytes",
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, fmt.Errorf("hash password: %w", err)
	}

	return s.users.Create(ctx, username, string(hash))
}

func (s *Service) Login(
	ctx context.Context,
	username, password string,
) (string, time.Time, error) {
	user, err := s.users.FindByUsername(ctx, strings.TrimSpace(username))

	if errors.Is(err, ErrUserNotFound) {
		_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(password))
		return "", time.Time{}, ErrInvalidCredentials
	}

	if err != nil {
		return "", time.Time{}, fmt.Errorf("find user: %w", err)
	}

	if bcrypt.CompareHashAndPassword(
		[]byte(user.PasswordHash),
		[]byte(password),
	) != nil {
		return "", time.Time{}, ErrInvalidCredentials
	}

	return s.tokens.Issue(user.ID, user.Username)
}
