package comments

import (
	"context"
	"errors"
	"strings"

	"windows-explorer-backend/internal/acl"
	"windows-explorer-backend/internal/activity"
)

type Service struct {
	repo *Repository
	acl  *acl.Repository
	act  *activity.Repository
}

func NewService(repo *Repository, aclRepo *acl.Repository, actRepo *activity.Repository) *Service {
	return &Service{repo: repo, acl: aclRepo, act: actRepo}
}

func (s *Service) ListFolderComments(ctx context.Context, folderID int64, actorID int64) ([]Comment, error) {
	allowed, err := s.acl.CanViewFolder(ctx, folderID, actorID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, errors.New("forbidden")
	}
	return s.repo.ListFolderComments(ctx, folderID, 100)
}

func (s *Service) AddFolderComment(ctx context.Context, folderID int64, actorID int64, body string) (int64, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return 0, errors.New("body is required")
	}
	allowed, err := s.acl.CanViewFolder(ctx, folderID, actorID)
	if err != nil {
		return 0, err
	}
	if !allowed {
		return 0, errors.New("forbidden")
	}
	id, err := s.repo.AddFolderComment(ctx, folderID, actorID, body)
	if err != nil {
		return 0, err
	}
	_ = s.act.Log(ctx, "folder", folderID, "comment", &actorID, map[string]any{"commentId": id})
	return id, nil
}

func (s *Service) ListFileComments(ctx context.Context, fileID int64, actorID int64) ([]Comment, error) {
	allowed, err := s.acl.CanViewFile(ctx, fileID, actorID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, errors.New("forbidden")
	}
	return s.repo.ListFileComments(ctx, fileID, 100)
}

func (s *Service) AddFileComment(ctx context.Context, fileID int64, actorID int64, body string) (int64, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return 0, errors.New("body is required")
	}
	allowed, err := s.acl.CanViewFile(ctx, fileID, actorID)
	if err != nil {
		return 0, err
	}
	if !allowed {
		return 0, errors.New("forbidden")
	}
	id, err := s.repo.AddFileComment(ctx, fileID, actorID, body)
	if err != nil {
		return 0, err
	}
	_ = s.act.Log(ctx, "file", fileID, "comment", &actorID, map[string]any{"commentId": id})
	return id, nil
}
