package folders

import (
	"context"
	"errors"
	"strings"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetTree(ctx context.Context) ([]FolderNode, error) {
	folders, err := s.repo.ListFolders(ctx)
	if err != nil {
		return nil, err
	}
	return BuildTree(folders), nil
}

func (s *Service) GetChildren(ctx context.Context, folderID int64) (ChildrenResponse, error) {
	if folderID <= 0 {
		return ChildrenResponse{}, errors.New("invalid folder id")
	}

	childFolders, err := s.repo.ListChildFolders(ctx, folderID)
	if err != nil {
		return ChildrenResponse{}, err
	}
	files, err := s.repo.ListFilesByFolder(ctx, folderID)
	if err != nil {
		return ChildrenResponse{}, err
	}

	return ChildrenResponse{
		FolderID: folderID,
		Folders:  childFolders,
		Files:    files,
	}, nil
}

func (s *Service) Rename(ctx context.Context, folderID int64, newName string) error {
	if folderID <= 0 {
		return errors.New("invalid folder id")
	}
	if strings.TrimSpace(newName) == "" {
		return errors.New("name is required")
	}
	return s.repo.Rename(ctx, folderID, strings.TrimSpace(newName))
}

func (s *Service) Delete(ctx context.Context, folderID int64) error {
	if folderID <= 0 {
		return errors.New("invalid folder id")
	}
	return s.repo.Delete(ctx, folderID)
}

func (s *Service) Create(ctx context.Context, parentID *int64, name string) (int64, error) {
	if parentID != nil && *parentID <= 0 {
		return 0, errors.New("invalid parent id")
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return 0, errors.New("name is required")
	}
	return s.repo.Create(ctx, parentID, trimmed)
}

func (s *Service) Move(ctx context.Context, folderID int64, newParentID *int64) error {
	if folderID <= 0 {
		return errors.New("invalid folder id")
	}
	if newParentID != nil && *newParentID <= 0 {
		return errors.New("invalid parent id")
	}
	return s.repo.Move(ctx, folderID, newParentID)
}

func (s *Service) Reorder(ctx context.Context, folderID int64, direction string) error {
	if folderID <= 0 {
		return errors.New("invalid folder id")
	}
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "up":
		return s.repo.ReorderUp(ctx, folderID)
	case "down":
		return s.repo.ReorderDown(ctx, folderID)
	default:
		return errors.New("invalid direction")
	}
}
