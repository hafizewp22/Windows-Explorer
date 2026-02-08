package publiclinks

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"

	"windows-explorer-backend/internal/acl"
)

type Service struct {
	repo *Repository
	acl  *acl.Repository
}

func NewService(repo *Repository, aclRepo *acl.Repository) *Service {
	return &Service{repo: repo, acl: aclRepo}
}

func normalizePermission(p string) (string, error) {
	// For public links we only support view for now.
	if p == "" {
		return "view", nil
	}
	if p != "view" {
		return "", errors.New("invalid permission")
	}
	return p, nil
}

func newToken() (string, error) {
	b := make([]byte, 24) // 32 chars-ish base64url without padding
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *Service) GetFilePublicLink(ctx context.Context, fileID int64, actorID int64) (string, error) {
	ok, err := s.acl.CanEditFile(ctx, fileID, actorID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("forbidden")
	}
	token, err := s.repo.GetActiveFileToken(ctx, fileID)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) EnableFilePublicLink(ctx context.Context, fileID int64, permission string, actorID int64) (string, error) {
	ok, err := s.acl.CanEditFile(ctx, fileID, actorID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("forbidden")
	}

	p, err := normalizePermission(permission)
	if err != nil {
		return "", err
	}

	if existing, err := s.repo.GetActiveFileToken(ctx, fileID); err == nil && existing != "" {
		return existing, nil
	}

	for i := 0; i < 5; i++ {
		tok, err := newToken()
		if err != nil {
			return "", err
		}
		if err := s.repo.InsertFileToken(ctx, tok, fileID, p, actorID); err == nil {
			return tok, nil
		}
	}
	return "", fmt.Errorf("failed to create public link")
}

func (s *Service) DisableFilePublicLink(ctx context.Context, fileID int64, actorID int64) error {
	ok, err := s.acl.CanEditFile(ctx, fileID, actorID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("forbidden")
	}
	return s.repo.RevokeFileToken(ctx, fileID)
}

func (s *Service) GetFolderPublicLink(ctx context.Context, folderID int64, actorID int64) (string, error) {
	ok, err := s.acl.CanEditFolder(ctx, folderID, actorID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("forbidden")
	}
	token, err := s.repo.GetActiveFolderToken(ctx, folderID)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) EnableFolderPublicLink(ctx context.Context, folderID int64, permission string, actorID int64) (string, error) {
	ok, err := s.acl.CanEditFolder(ctx, folderID, actorID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("forbidden")
	}

	p, err := normalizePermission(permission)
	if err != nil {
		return "", err
	}

	if existing, err := s.repo.GetActiveFolderToken(ctx, folderID); err == nil && existing != "" {
		return existing, nil
	}

	for i := 0; i < 5; i++ {
		tok, err := newToken()
		if err != nil {
			return "", err
		}
		if err := s.repo.InsertFolderToken(ctx, tok, folderID, p, actorID); err == nil {
			return tok, nil
		}
	}
	return "", fmt.Errorf("failed to create public link")
}

func (s *Service) DisableFolderPublicLink(ctx context.Context, folderID int64, actorID int64) error {
	ok, err := s.acl.CanEditFolder(ctx, folderID, actorID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("forbidden")
	}
	return s.repo.RevokeFolderToken(ctx, folderID)
}
