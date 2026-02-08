package users

import (
	"context"
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Register(ctx context.Context, email string, displayName string, password string) (User, error) {
	email = strings.TrimSpace(email)
	displayName = strings.TrimSpace(displayName)
	password = strings.TrimSpace(password)

	if email == "" {
		return User{}, errors.New("email is required")
	}
	if password == "" {
		return User{}, errors.New("password is required")
	}
	if displayName == "" {
		displayName = email
	}

	hashBytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}

	return s.repo.Create(ctx, email, displayName, string(hashBytes))
}

func (s *Service) Authenticate(ctx context.Context, email string, password string) (User, error) {
	email = strings.TrimSpace(email)
	password = strings.TrimSpace(password)
	if email == "" || password == "" {
		return User{}, errors.New("invalid credentials")
	}

	u, err := s.repo.GetByEmail(ctx, email)
	if err != nil {
		return User{}, errors.New("invalid credentials")
	}
	if u.PasswordHash == nil || strings.TrimSpace(*u.PasswordHash) == "" {
		return User{}, errors.New("invalid credentials")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(*u.PasswordHash), []byte(password)); err != nil {
		return User{}, errors.New("invalid credentials")
	}
	return u.User, nil
}

func (s *Service) Me(ctx context.Context, userID int64) (User, error) {
	if userID <= 0 {
		return User{}, errors.New("invalid user")
	}
	return s.repo.GetByID(ctx, userID)
}

func (s *Service) ListUsers(ctx context.Context, query string, limit int) ([]User, error) {
	return s.repo.List(ctx, query, limit)
}

func (s *Service) UpdateCodeColorMode(ctx context.Context, userID int64, mode string) (User, error) {
	if userID <= 0 {
		return User{}, errors.New("invalid user")
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	switch mode {
	case "plain", "color":
		// ok
	default:
		return User{}, errors.New("invalid codeColorMode")
	}
	if err := s.repo.UpdateCodeColorMode(ctx, userID, mode); err != nil {
		return User{}, err
	}
	return s.repo.GetByID(ctx, userID)
}
