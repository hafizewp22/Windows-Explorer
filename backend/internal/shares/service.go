package shares

import (
	"context"
	"errors"
	"strings"

	"windows-explorer-backend/internal/acl"
	"windows-explorer-backend/internal/activity"
	"windows-explorer-backend/internal/users"
)

type Service struct {
	repo *Repository
	acl  *acl.Repository
	act  *activity.Repository
	usr  *users.Repository
}

func NewService(repo *Repository, aclRepo *acl.Repository, actRepo *activity.Repository, userRepo *users.Repository) *Service {
	return &Service{repo: repo, acl: aclRepo, act: actRepo, usr: userRepo}
}

func (s *Service) ResolveUserIDByEmail(ctx context.Context, email string) (int64, error) {
	if strings.TrimSpace(email) == "" {
		return 0, errors.New("email is required")
	}
	if s.usr == nil {
		return 0, errors.New("users repository not configured")
	}
	u, err := s.usr.GetByEmail(ctx, email)
	if err != nil {
		return 0, err
	}
	return u.ID, nil
}

func normalizePermission(p string) (string, error) {
	p = strings.ToLower(strings.TrimSpace(p))
	switch p {
	case "view", "edit":
		return p, nil
	default:
		return "", errors.New("invalid permission")
	}
}

func (s *Service) ListFolderShares(ctx context.Context, folderID int64, actorID int64) ([]Share, error) {
	allowed, err := s.acl.CanEditFolder(ctx, folderID, actorID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, errors.New("forbidden")
	}
	return s.repo.ListFolderShares(ctx, folderID)
}

func (s *Service) ShareFolder(ctx context.Context, folderID int64, targetUserID int64, permission string, actorID int64) error {
	p, err := normalizePermission(permission)
	if err != nil {
		return err
	}
	allowed, err := s.acl.CanEditFolder(ctx, folderID, actorID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("forbidden")
	}
	if targetUserID <= 0 {
		return errors.New("invalid user")
	}
	if err := s.repo.UpsertFolderShare(ctx, folderID, targetUserID, p, actorID); err != nil {
		return err
	}
	_ = s.act.Log(ctx, "folder", folderID, "share", &actorID, map[string]any{"targetUserId": targetUserID, "permission": p})
	return nil
}

func (s *Service) UnshareFolder(ctx context.Context, folderID int64, targetUserID int64, actorID int64) error {
	allowed, err := s.acl.CanEditFolder(ctx, folderID, actorID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("forbidden")
	}
	if targetUserID <= 0 {
		return errors.New("invalid user")
	}
	if err := s.repo.DeleteFolderShare(ctx, folderID, targetUserID); err != nil {
		return err
	}
	_ = s.act.Log(ctx, "folder", folderID, "unshare", &actorID, map[string]any{"targetUserId": targetUserID})
	return nil
}

func (s *Service) ListFileShares(ctx context.Context, fileID int64, actorID int64) ([]Share, error) {
	allowed, err := s.acl.CanEditFile(ctx, fileID, actorID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, errors.New("forbidden")
	}
	return s.repo.ListFileShares(ctx, fileID)
}

func (s *Service) ShareFile(ctx context.Context, fileID int64, targetUserID int64, permission string, actorID int64) error {
	p, err := normalizePermission(permission)
	if err != nil {
		return err
	}
	allowed, err := s.acl.CanEditFile(ctx, fileID, actorID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("forbidden")
	}
	if targetUserID <= 0 {
		return errors.New("invalid user")
	}
	if err := s.repo.UpsertFileShare(ctx, fileID, targetUserID, p, actorID); err != nil {
		return err
	}
	_ = s.act.Log(ctx, "file", fileID, "share", &actorID, map[string]any{"targetUserId": targetUserID, "permission": p})
	return nil
}

func (s *Service) UnshareFile(ctx context.Context, fileID int64, targetUserID int64, actorID int64) error {
	allowed, err := s.acl.CanEditFile(ctx, fileID, actorID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("forbidden")
	}
	if targetUserID <= 0 {
		return errors.New("invalid user")
	}
	if err := s.repo.DeleteFileShare(ctx, fileID, targetUserID); err != nil {
		return err
	}
	_ = s.act.Log(ctx, "file", fileID, "unshare", &actorID, map[string]any{"targetUserId": targetUserID})
	return nil
}
