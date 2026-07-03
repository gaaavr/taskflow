// Package auth: регистрация и логин.
package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gaaavr/taskflow/internal/models"
	"github.com/gaaavr/taskflow/internal/password"
)

type userStore interface {
	CreateUser(ctx context.Context, u models.User) (int64, error)
	GetUserByEmail(ctx context.Context, email string) (models.User, error)
}

type tokenManager interface {
	Generate(userID int64, now time.Time) (string, error)
}

type clock func() time.Time

type Service struct {
	store  userStore
	tokens tokenManager
	now    clock
}

func New(store userStore, tokens tokenManager) *Service {
	return &Service{store: store, tokens: tokens, now: time.Now}
}

func (s *Service) Register(ctx context.Context, email, plainPassword, name string) (string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	name = strings.TrimSpace(name)

	if email == "" || !strings.Contains(email, "@") {
		return "", fmt.Errorf("%w: email is invalid", models.ErrInvalidInput)
	}
	if len(plainPassword) < 6 {
		return "", fmt.Errorf("%w: password must be at least 6 characters", models.ErrInvalidInput)
	}
	if name == "" {
		return "", fmt.Errorf("%w: name is required", models.ErrInvalidInput)
	}

	hash, err := password.Hash(plainPassword)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}

	id, err := s.store.CreateUser(ctx, models.User{Email: email, PasswordHash: hash, Name: name})
	if err != nil {
		if errors.Is(err, models.ErrAlreadyExists) {
			return "", fmt.Errorf("%w: email already registered", models.ErrAlreadyExists)
		}
		return "", fmt.Errorf("create user: %w", err)
	}

	return s.issue(id)
}

// Login: при любой неточности отдаём ErrInvalidCreds, не раскрывая наличие юзера.
func (s *Service) Login(ctx context.Context, email, plainPassword string) (string, error) {
	email = strings.TrimSpace(strings.ToLower(email))

	u, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return "", models.ErrInvalidCreds
		}
		return "", fmt.Errorf("get user: %w", err)
	}

	if !password.Verify(u.PasswordHash, plainPassword) {
		return "", models.ErrInvalidCreds
	}

	return s.issue(u.ID)
}

func (s *Service) issue(userID int64) (string, error) {
	token, err := s.tokens.Generate(userID, s.now())
	if err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return token, nil
}
