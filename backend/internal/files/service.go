package files

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

type Service struct {
	repo           *Repository
	maxUploadBytes int64
	acl            ACL
	act            Activity
}

var ErrNameConflict = errors.New("name conflict")

type ACL interface {
	CanViewFile(ctx context.Context, fileID int64, userID int64) (bool, error)
	CanEditFile(ctx context.Context, fileID int64, userID int64) (bool, error)
	CanEditFolder(ctx context.Context, folderID int64, userID int64) (bool, error)
}

type Activity interface {
	Log(ctx context.Context, resourceType string, resourceID int64, action string, actorID *int64, details any) error
}

func NewService(repo *Repository, maxUploadBytes int64, acl ACL, act Activity) *Service {
	return &Service{repo: repo, maxUploadBytes: maxUploadBytes, acl: acl, act: act}
}

func (s *Service) MaxUploadBytes() int64 {
	return s.maxUploadBytes
}

func (s *Service) Upload(ctx context.Context, folderID int64, filename string, providedMime string, content []byte, userID int64) (int64, error) {
	if folderID <= 0 {
		return 0, errors.New("invalid folder id")
	}
	if strings.TrimSpace(filename) == "" {
		return 0, errors.New("filename is required")
	}
	if s.maxUploadBytes > 0 && int64(len(content)) > s.maxUploadBytes {
		return 0, errors.New("file too large")
	}
	allowed, err := s.acl.CanEditFolder(ctx, folderID, userID)
	if err != nil {
		return 0, err
	}
	if !allowed {
		return 0, errors.New("forbidden")
	}

	mimeType := strings.TrimSpace(providedMime)
	if mimeType == "" {
		mimeType = mime.TypeByExtension(filepath.Ext(filename))
	}
	if strings.TrimSpace(mimeType) == "" {
		mimeType = "application/octet-stream"
	}

	newID, err := s.repo.Insert(ctx, folderID, filename, mimeType, int64(len(content)), content, userID)
	if err != nil {
		return 0, err
	}
	_ = s.act.Log(ctx, "file", newID, "upload", &userID, map[string]any{"folderId": folderID, "name": filename})
	return newID, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}

func splitNameExt(name string) (base string, ext string) {
	ext = filepath.Ext(name)
	if ext == "" {
		return name, ""
	}
	return strings.TrimSuffix(name, ext), ext
}

func copyStyleName(base string, ext string, n int) string {
	if n <= 1 {
		return base + " (copy)" + ext
	}
	return fmt.Sprintf("%s (copy %d)%s", base, n, ext)
}

func (s *Service) UploadWithConflict(ctx context.Context, folderID int64, filename string, providedMime string, content []byte, userID int64, conflictMode string) (int64, string, error) {
	if folderID <= 0 {
		return 0, "", errors.New("invalid folder id")
	}
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return 0, "", errors.New("filename is required")
	}
	if s.maxUploadBytes > 0 && int64(len(content)) > s.maxUploadBytes {
		return 0, "", errors.New("file too large")
	}

	allowed, err := s.acl.CanEditFolder(ctx, folderID, userID)
	if err != nil {
		return 0, "", err
	}
	if !allowed {
		return 0, "", errors.New("forbidden")
	}

	mimeType := strings.TrimSpace(providedMime)
	if mimeType == "" {
		mimeType = mime.TypeByExtension(filepath.Ext(filename))
	}
	if strings.TrimSpace(mimeType) == "" {
		mimeType = "application/octet-stream"
	}

	mode := strings.ToLower(strings.TrimSpace(conflictMode))
	if mode == "" {
		mode = "error"
	}
	if mode != "error" && mode != "replace" && mode != "keep_both" {
		return 0, "", errors.New("invalid conflict mode")
	}

	// Fast path: try insert.
	newID, err := s.repo.Insert(ctx, folderID, filename, mimeType, int64(len(content)), content, userID)
	if err == nil {
		_ = s.act.Log(ctx, "file", newID, "upload", &userID, map[string]any{"folderId": folderID, "name": filename})
		return newID, filename, nil
	}
	if !isUniqueViolation(err) {
		return 0, "", err
	}

	// Name conflict handling.
	if mode == "error" {
		return 0, "", ErrNameConflict
	}

	if mode == "replace" {
		existingID, ok, gerr := s.repo.GetActiveIDByFolderAndName(ctx, folderID, filename)
		if gerr != nil {
			return 0, "", gerr
		}
		if !ok {
			// Rare race: conflict disappeared. Try insert again.
			id2, err2 := s.repo.Insert(ctx, folderID, filename, mimeType, int64(len(content)), content, userID)
			if err2 != nil {
				if isUniqueViolation(err2) {
					return 0, "", ErrNameConflict
				}
				return 0, "", err2
			}
			_ = s.act.Log(ctx, "file", id2, "upload", &userID, map[string]any{"folderId": folderID, "name": filename})
			return id2, filename, nil
		}

		allowedFile, aerr := s.acl.CanEditFile(ctx, existingID, userID)
		if aerr != nil {
			return 0, "", aerr
		}
		if !allowedFile {
			return 0, "", errors.New("forbidden")
		}

		if uerr := s.repo.UpdateContent(ctx, existingID, mimeType, int64(len(content)), content); uerr != nil {
			return 0, "", uerr
		}
		_ = s.act.Log(ctx, "file", existingID, "upload", &userID, map[string]any{"folderId": folderID, "name": filename, "mode": "replace"})
		return existingID, filename, nil
	}

	// keep_both
	base, ext := splitNameExt(filename)
	for n := 2; n <= 9999; n++ {
		candidate := fmt.Sprintf("%s_%d%s", base, n, ext)
		id2, err2 := s.repo.Insert(ctx, folderID, candidate, mimeType, int64(len(content)), content, userID)
		if err2 == nil {
			_ = s.act.Log(ctx, "file", id2, "upload", &userID, map[string]any{"folderId": folderID, "name": candidate, "mode": "keep_both"})
			return id2, candidate, nil
		}
		if isUniqueViolation(err2) {
			continue
		}
		return 0, "", err2
	}

	return 0, "", errors.New("cannot create unique name")
}

func (s *Service) GetBase64(ctx context.Context, fileID int64, userID int64) (FileBase64, error) {
	if fileID <= 0 {
		return FileBase64{}, errors.New("invalid file id")
	}
	allowed, err := s.acl.CanViewFile(ctx, fileID, userID)
	if err != nil {
		return FileBase64{}, err
	}
	if !allowed {
		return FileBase64{}, errors.New("forbidden")
	}
	meta, bytes, err := s.repo.GetContent(ctx, fileID)
	if err != nil {
		return FileBase64{}, err
	}
	_ = s.act.Log(ctx, "file", fileID, "view", &userID, map[string]any{"name": meta.Name, "folderId": meta.FolderID})
	return FileBase64{FileMeta: meta, Base64: base64.StdEncoding.EncodeToString(bytes)}, nil
}

func (s *Service) GetDownload(ctx context.Context, fileID int64, userID int64) (FileMeta, []byte, error) {
	if fileID <= 0 {
		return FileMeta{}, nil, errors.New("invalid file id")
	}
	allowed, err := s.acl.CanViewFile(ctx, fileID, userID)
	if err != nil {
		return FileMeta{}, nil, err
	}
	if !allowed {
		return FileMeta{}, nil, errors.New("forbidden")
	}
	return s.repo.GetContent(ctx, fileID)
}

func (s *Service) GetMetaForView(ctx context.Context, fileID int64, userID int64) (FileMeta, error) {
	if fileID <= 0 {
		return FileMeta{}, errors.New("invalid file id")
	}
	allowed, err := s.acl.CanViewFile(ctx, fileID, userID)
	if err != nil {
		return FileMeta{}, err
	}
	if !allowed {
		return FileMeta{}, errors.New("forbidden")
	}
	return s.repo.GetMeta(ctx, fileID)
}

func (s *Service) Move(ctx context.Context, fileID int64, toFolderID int64, userID int64) error {
	if fileID <= 0 || toFolderID <= 0 {
		return errors.New("invalid ids")
	}
	allowed, err := s.acl.CanEditFile(ctx, fileID, userID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("forbidden")
	}
	allowed2, err := s.acl.CanEditFolder(ctx, toFolderID, userID)
	if err != nil {
		return err
	}
	if !allowed2 {
		return errors.New("forbidden")
	}
	if err := s.repo.Move(ctx, fileID, toFolderID); err != nil {
		return err
	}
	_ = s.act.Log(ctx, "file", fileID, "move", &userID, map[string]any{"folderId": toFolderID})
	return nil
}

func (s *Service) Copy(ctx context.Context, fileID int64, toFolderID int64, userID int64) (int64, error) {
	if fileID <= 0 || toFolderID <= 0 {
		return 0, errors.New("invalid ids")
	}
	allowed, err := s.acl.CanViewFile(ctx, fileID, userID)
	if err != nil {
		return 0, err
	}
	if !allowed {
		return 0, errors.New("forbidden")
	}
	allowed2, err := s.acl.CanEditFolder(ctx, toFolderID, userID)
	if err != nil {
		return 0, err
	}
	if !allowed2 {
		return 0, errors.New("forbidden")
	}
	newID, err := s.repo.Copy(ctx, fileID, toFolderID, userID)
	if err != nil {
		return 0, err
	}
	_ = s.act.Log(ctx, "file", newID, "copy", &userID, map[string]any{"fromFileId": fileID, "folderId": toFolderID})
	return newID, nil
}

func (s *Service) Rename(ctx context.Context, fileID int64, newName string, userID int64) error {
	if fileID <= 0 {
		return errors.New("invalid file id")
	}
	if strings.TrimSpace(newName) == "" {
		return errors.New("name is required")
	}
	allowed, err := s.acl.CanEditFile(ctx, fileID, userID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("forbidden")
	}
	if err := s.repo.Rename(ctx, fileID, newName); err != nil {
		return err
	}
	_ = s.act.Log(ctx, "file", fileID, "rename", &userID, map[string]any{"name": newName})
	return nil
}

func (s *Service) Delete(ctx context.Context, fileID int64, userID int64) error {
	if fileID <= 0 {
		return errors.New("invalid file id")
	}
	allowed, err := s.acl.CanEditFile(ctx, fileID, userID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("forbidden")
	}
	meta, err := s.repo.GetMeta(ctx, fileID)
	if err != nil {
		return err
	}
	_, err = s.repo.Trash(ctx, fileID, userID)
	if err != nil {
		return err
	}
	_ = s.act.Log(ctx, "file", fileID, "trash", &userID, map[string]any{"name": meta.Name, "folderId": meta.FolderID})
	return nil
}

func (s *Service) Restore(ctx context.Context, fileID int64, userID int64) error {
	if fileID <= 0 {
		return errors.New("invalid file id")
	}
	ownerID, err := s.repo.GetOwner(ctx, fileID)
	if err != nil {
		return err
	}
	if ownerID != userID {
		return errors.New("forbidden")
	}
	meta, err := s.repo.GetMetaAny(ctx, fileID)
	if err != nil {
		return err
	}
	ok, err := s.repo.Restore(ctx, fileID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("cannot restore (parent folder may be trashed)")
	}
	_ = s.act.Log(ctx, "file", fileID, "restore", &userID, map[string]any{"name": meta.Name, "folderId": meta.FolderID})
	return nil
}

func (s *Service) RestoreWithConflict(ctx context.Context, fileID int64, userID int64, conflictMode string) error {
	if fileID <= 0 {
		return errors.New("invalid file id")
	}
	ownerID, err := s.repo.GetOwner(ctx, fileID)
	if err != nil {
		return err
	}
	if ownerID != userID {
		return errors.New("forbidden")
	}
	meta, err := s.repo.GetMetaAny(ctx, fileID)
	if err != nil {
		return err
	}

	mode := strings.ToLower(strings.TrimSpace(conflictMode))
	if mode == "" {
		mode = "error"
	}
	if mode != "error" && mode != "keep_both" {
		return errors.New("invalid conflict mode")
	}

	// Detect active name conflict in the target folder.
	_, exists, gerr := s.repo.GetActiveIDByFolderAndName(ctx, meta.FolderID, meta.Name)
	if gerr != nil {
		return gerr
	}
	if exists {
		if mode == "error" {
			return ErrNameConflict
		}

		base, ext := splitNameExt(meta.Name)
		for n := 1; n <= 9999; n++ {
			candidate := copyStyleName(base, ext, n)
			_, exists2, e2 := s.repo.GetActiveIDByFolderAndName(ctx, meta.FolderID, candidate)
			if e2 != nil {
				return e2
			}
			if exists2 {
				continue
			}
			if rerr := s.repo.RenameAny(ctx, fileID, candidate); rerr != nil {
				return rerr
			}
			meta.Name = candidate
			break
		}
	}

	ok, rerr := s.repo.Restore(ctx, fileID)
	if rerr != nil {
		if isUniqueViolation(rerr) {
			return ErrNameConflict
		}
		return rerr
	}
	if !ok {
		return errors.New("cannot restore (parent folder may be trashed)")
	}
	_ = s.act.Log(ctx, "file", fileID, "restore", &userID, map[string]any{"name": meta.Name, "folderId": meta.FolderID, "mode": mode})
	return nil
}

func (s *Service) DeletePermanent(ctx context.Context, fileID int64, userID int64) error {
	if fileID <= 0 {
		return errors.New("invalid file id")
	}
	ownerID, err := s.repo.GetOwner(ctx, fileID)
	if err != nil {
		return err
	}
	if ownerID != userID {
		return errors.New("forbidden")
	}
	meta, err := s.repo.GetMetaAny(ctx, fileID)
	if err != nil {
		return err
	}
	if err := s.repo.DeletePermanent(ctx, fileID); err != nil {
		return err
	}
	_ = s.act.Log(ctx, "file", fileID, "delete_permanent", &userID, map[string]any{"name": meta.Name, "folderId": meta.FolderID})
	return nil
}
