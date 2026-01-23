package files

import (
	"context"
	"encoding/base64"
	"errors"
	"mime"
	"path/filepath"
	"strings"
)

type Service struct {
	repo           *Repository
	maxUploadBytes int64
}

func NewService(repo *Repository, maxUploadBytes int64) *Service {
	return &Service{repo: repo, maxUploadBytes: maxUploadBytes}
}

func (s *Service) Upload(ctx context.Context, folderID int64, filename string, providedMime string, content []byte) (int64, error) {
	if folderID <= 0 {
		return 0, errors.New("invalid folder id")
	}
	if strings.TrimSpace(filename) == "" {
		return 0, errors.New("filename is required")
	}
	if s.maxUploadBytes > 0 && int64(len(content)) > s.maxUploadBytes {
		return 0, errors.New("file too large")
	}

	mimeType := strings.TrimSpace(providedMime)
	if mimeType == "" {
		mimeType = mime.TypeByExtension(filepath.Ext(filename))
	}
	if strings.TrimSpace(mimeType) == "" {
		mimeType = "application/octet-stream"
	}

	return s.repo.Insert(ctx, folderID, filename, mimeType, int64(len(content)), content)
}

func (s *Service) GetBase64(ctx context.Context, fileID int64) (FileBase64, error) {
	if fileID <= 0 {
		return FileBase64{}, errors.New("invalid file id")
	}
	meta, bytes, err := s.repo.GetContent(ctx, fileID)
	if err != nil {
		return FileBase64{}, err
	}
	return FileBase64{FileMeta: meta, Base64: base64.StdEncoding.EncodeToString(bytes)}, nil
}

func (s *Service) GetDownload(ctx context.Context, fileID int64) (FileMeta, []byte, error) {
	if fileID <= 0 {
		return FileMeta{}, nil, errors.New("invalid file id")
	}
	return s.repo.GetContent(ctx, fileID)
}

func (s *Service) Move(ctx context.Context, fileID int64, toFolderID int64) error {
	if fileID <= 0 || toFolderID <= 0 {
		return errors.New("invalid ids")
	}
	return s.repo.Move(ctx, fileID, toFolderID)
}

func (s *Service) Copy(ctx context.Context, fileID int64, toFolderID int64) (int64, error) {
	if fileID <= 0 || toFolderID <= 0 {
		return 0, errors.New("invalid ids")
	}
	return s.repo.Copy(ctx, fileID, toFolderID)
}

func (s *Service) Rename(ctx context.Context, fileID int64, newName string) error {
	if fileID <= 0 {
		return errors.New("invalid file id")
	}
	if strings.TrimSpace(newName) == "" {
		return errors.New("name is required")
	}
	return s.repo.Rename(ctx, fileID, newName)
}

func (s *Service) Delete(ctx context.Context, fileID int64) error {
	if fileID <= 0 {
		return errors.New("invalid file id")
	}
	return s.repo.Delete(ctx, fileID)
}
