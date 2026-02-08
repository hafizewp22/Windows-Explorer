package folders

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

type Service struct {
	repo *Repository
	acl  ACL
	act  Activity
}

var ErrNameConflict = errors.New("name conflict")

type ACL interface {
	CanViewFolder(ctx context.Context, folderID int64, userID int64) (bool, error)
	CanEditFolder(ctx context.Context, folderID int64, userID int64) (bool, error)
}

type Activity interface {
	Log(ctx context.Context, resourceType string, resourceID int64, action string, actorID *int64, details any) error
}

func NewService(repo *Repository, acl ACL, act Activity) *Service {
	return &Service{repo: repo, acl: acl, act: act}
}

func (s *Service) GetTree(ctx context.Context, userID int64) ([]FolderNode, error) {
	return s.GetTreeScoped(ctx, userID, "all")
}

func (s *Service) GetTreeScoped(ctx context.Context, userID int64, scope string) ([]FolderNode, error) {
	if userID <= 0 {
		return nil, errors.New("invalid user")
	}
	var folders []Folder
	var err error
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "", "all", "home":
		folders, err = s.repo.ListFoldersForUser(ctx, userID)
	case "owned", "my", "mydrive":
		folders, err = s.repo.ListOwnedFoldersForUser(ctx, userID)
	case "shared", "sharedwithme":
		folders, err = s.repo.ListSharedFoldersForUser(ctx, userID)
	default:
		return nil, errors.New("invalid scope")
	}
	if err != nil {
		return nil, err
	}
	return BuildTree(folders), nil
}

func (s *Service) ListSharedFiles(ctx context.Context, userID int64) ([]File, error) {
	if userID <= 0 {
		return nil, errors.New("invalid user")
	}
	return s.repo.ListSharedFilesForUser(ctx, userID)
}

func (s *Service) GetChildren(ctx context.Context, folderID int64, userID int64) (ChildrenResponse, error) {
	if folderID <= 0 {
		return ChildrenResponse{}, errors.New("invalid folder id")
	}
	allowed, err := s.acl.CanViewFolder(ctx, folderID, userID)
	if err != nil {
		return ChildrenResponse{}, err
	}
	if !allowed {
		return ChildrenResponse{}, errors.New("forbidden")
	}

	current, err := s.repo.GetFolderWithMeta(ctx, folderID)
	if err != nil {
		return ChildrenResponse{}, err
	}

	_ = s.act.Log(ctx, "folder", folderID, "view", &userID, map[string]any{"name": current.Name})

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
		Folder:   current,
		Folders:  childFolders,
		Files:    files,
	}, nil
}

func (s *Service) Rename(ctx context.Context, folderID int64, newName string, userID int64) error {
	if folderID <= 0 {
		return errors.New("invalid folder id")
	}
	if strings.TrimSpace(newName) == "" {
		return errors.New("name is required")
	}
	allowed, err := s.acl.CanEditFolder(ctx, folderID, userID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("forbidden")
	}
	if err := s.repo.Rename(ctx, folderID, strings.TrimSpace(newName)); err != nil {
		return err
	}
	_ = s.act.Log(ctx, "folder", folderID, "rename", &userID, map[string]any{"name": strings.TrimSpace(newName)})
	return nil
}

var folderColorHexRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func (s *Service) SetColor(ctx context.Context, folderID int64, color *string, userID int64) error {
	if folderID <= 0 {
		return errors.New("invalid folder id")
	}
	allowed, err := s.acl.CanEditFolder(ctx, folderID, userID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("forbidden")
	}

	var normalized *string
	if color != nil {
		v := strings.TrimSpace(*color)
		if v == "" {
			normalized = nil
		} else {
			if !folderColorHexRe.MatchString(v) {
				return errors.New("invalid color")
			}
			normalized = &v
		}
	}

	if err := s.repo.UpdateColor(ctx, folderID, normalized); err != nil {
		return err
	}
	_ = s.act.Log(ctx, "folder", folderID, "set_color", &userID, map[string]any{"color": normalized})
	return nil
}

func (s *Service) Delete(ctx context.Context, folderID int64, userID int64) error {
	if folderID <= 0 {
		return errors.New("invalid folder id")
	}
	allowed, err := s.acl.CanEditFolder(ctx, folderID, userID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("forbidden")
	}
	f, err := s.repo.GetFolder(ctx, folderID)
	if err != nil {
		return err
	}
	if err := s.repo.TrashSubtree(ctx, folderID, userID); err != nil {
		return err
	}
	_ = s.act.Log(ctx, "folder", folderID, "trash", &userID, map[string]any{"name": f.Name, "parentId": f.ParentID})
	return nil
}

func (s *Service) Restore(ctx context.Context, folderID int64, userID int64) error {
	if folderID <= 0 {
		return errors.New("invalid folder id")
	}
	ownerID, err := s.repo.GetOwner(ctx, folderID)
	if err != nil {
		return err
	}
	if ownerID != userID {
		return errors.New("forbidden")
	}
	return s.RestoreWithConflict(ctx, folderID, userID, "")
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}

func copyFolderName(base string, n int) string {
	if n <= 1 {
		return base + " (copy)"
	}
	return fmt.Sprintf("%s (copy %d)", base, n)
}

func (s *Service) RestoreWithConflict(ctx context.Context, folderID int64, userID int64, conflictMode string) error {
	if folderID <= 0 {
		return errors.New("invalid folder id")
	}
	ownerID, err := s.repo.GetOwner(ctx, folderID)
	if err != nil {
		return err
	}
	if ownerID != userID {
		return errors.New("forbidden")
	}

	target, err := s.repo.GetRestoreTarget(ctx, folderID)
	if err != nil {
		return err
	}
	var effectiveParent *int64 = target.ParentID
	if target.ParentTrashed {
		effectiveParent = nil
	}

	mode := strings.ToLower(strings.TrimSpace(conflictMode))
	if mode == "" {
		mode = "error"
	}
	if mode != "error" && mode != "keep_both" {
		return errors.New("invalid conflict mode")
	}

	exists, err := s.repo.ActiveNameExists(ctx, effectiveParent, target.Name)
	if err != nil {
		return err
	}
	if exists {
		if mode == "error" {
			return ErrNameConflict
		}
		base := strings.TrimSpace(target.Name)
		for n := 1; n <= 9999; n++ {
			candidate := copyFolderName(base, n)
			ex2, e2 := s.repo.ActiveNameExists(ctx, effectiveParent, candidate)
			if e2 != nil {
				return e2
			}
			if ex2 {
				continue
			}
			if rerr := s.repo.RenameAny(ctx, folderID, candidate); rerr != nil {
				return rerr
			}
			target.Name = candidate
			break
		}
	}

	if err := s.repo.RestoreSubtree(ctx, folderID); err != nil {
		if isUniqueViolation(err) {
			return ErrNameConflict
		}
		return err
	}
	_ = s.act.Log(ctx, "folder", folderID, "restore", &userID, map[string]any{"name": target.Name, "parentId": effectiveParent, "mode": mode})
	return nil
}

func (s *Service) DeletePermanent(ctx context.Context, folderID int64, userID int64) error {
	if folderID <= 0 {
		return errors.New("invalid folder id")
	}
	ownerID, err := s.repo.GetOwner(ctx, folderID)
	if err != nil {
		return err
	}
	if ownerID != userID {
		return errors.New("forbidden")
	}
	f, err := s.repo.GetFolderAny(ctx, folderID)
	if err != nil {
		return err
	}
	if err := s.repo.DeletePermanentSubtree(ctx, folderID); err != nil {
		return err
	}
	_ = s.act.Log(ctx, "folder", folderID, "delete_permanent", &userID, map[string]any{"name": f.Name, "parentId": f.ParentID})
	return nil
}

func (s *Service) Create(ctx context.Context, parentID *int64, name string, userID int64) (int64, error) {
	if parentID != nil && *parentID <= 0 {
		return 0, errors.New("invalid parent id")
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return 0, errors.New("name is required")
	}
	if parentID != nil {
		allowed, err := s.acl.CanEditFolder(ctx, *parentID, userID)
		if err != nil {
			return 0, err
		}
		if !allowed {
			return 0, errors.New("forbidden")
		}
	}
	newID, err := s.repo.Create(ctx, parentID, trimmed, userID)
	if err != nil {
		return 0, err
	}
	_ = s.act.Log(ctx, "folder", newID, "create", &userID, map[string]any{"parentId": parentID, "name": trimmed})
	return newID, nil
}

func (s *Service) Move(ctx context.Context, folderID int64, newParentID *int64, userID int64) error {
	if folderID <= 0 {
		return errors.New("invalid folder id")
	}
	if newParentID != nil && *newParentID <= 0 {
		return errors.New("invalid parent id")
	}
	allowed, err := s.acl.CanEditFolder(ctx, folderID, userID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("forbidden")
	}
	if newParentID != nil {
		allowed2, err := s.acl.CanEditFolder(ctx, *newParentID, userID)
		if err != nil {
			return err
		}
		if !allowed2 {
			return errors.New("forbidden")
		}
	}
	if err := s.repo.Move(ctx, folderID, newParentID); err != nil {
		return err
	}
	_ = s.act.Log(ctx, "folder", folderID, "move", &userID, map[string]any{"parentId": newParentID})
	return nil
}

func (s *Service) Reorder(ctx context.Context, folderID int64, direction string, userID int64) error {
	if folderID <= 0 {
		return errors.New("invalid folder id")
	}
	allowed, err := s.acl.CanEditFolder(ctx, folderID, userID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("forbidden")
	}
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "up":
		if err := s.repo.ReorderUp(ctx, folderID); err != nil {
			return err
		}
		_ = s.act.Log(ctx, "folder", folderID, "reorder", &userID, map[string]any{"direction": "up"})
		return nil
	case "down":
		if err := s.repo.ReorderDown(ctx, folderID); err != nil {
			return err
		}
		_ = s.act.Log(ctx, "folder", folderID, "reorder", &userID, map[string]any{"direction": "down"})
		return nil
	default:
		return errors.New("invalid direction")
	}
}
