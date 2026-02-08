package wopi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v4"

	"windows-explorer-backend/internal/auth"
	"windows-explorer-backend/internal/files"
	"windows-explorer-backend/internal/users"
)

type Files interface {
	GetMetaForView(ctx context.Context, fileID int64, userID int64) (files.FileMeta, error)
	GetDownload(ctx context.Context, fileID int64, userID int64) (files.FileMeta, []byte, error)
}

type ACL interface {
	CanEditFile(ctx context.Context, fileID int64, userID int64) (bool, error)
}

type Users interface {
	Me(ctx context.Context, userID int64) (users.User, error)
}

type Handler struct {
	files Files
	acl   ACL
	users Users
}

func NewHandler(files Files, acl ACL, users Users) *Handler {
	return &Handler{files: files, acl: acl, users: users}
}

// GET /api/wopi/files/:id
func (h *Handler) CheckFileInfo(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || fileID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	ctx := c.Request().Context()
	meta, err := h.files.GetMetaForView(ctx, fileID, uid)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}

	canWrite := false
	if h.acl != nil {
		if ok, _ := h.acl.CanEditFile(ctx, fileID, uid); ok {
			canWrite = true
		}
	}

	usr, _ := h.users.Me(ctx, uid)
	friendly := usr.DisplayName
	if friendly == "" {
		friendly = usr.Email
	}
	if friendly == "" {
		friendly = "User"
	}

	// WOPI requires a Version string; using current unix time is fine for now.
	// For better cache behavior, use file updated_at when available.
	version := strconv.FormatInt(time.Now().Unix(), 10)

	return c.JSON(http.StatusOK, map[string]any{
		"BaseFileName":     meta.Name,
		"Size":             meta.Size,
		"OwnerId":          "",
		"UserId":           strconv.FormatInt(uid, 10),
		"UserFriendlyName": friendly,
		"Version":          version,
		"UserCanWrite":     canWrite,
		"SupportsUpdate":   canWrite,
		"SupportsLocks":    false,
		"ReadOnly":         !canWrite,
	})
}

// GET /api/wopi/files/:id/contents
func (h *Handler) GetFile(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || fileID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	meta, bytes, err := h.files.GetDownload(c.Request().Context(), fileID, uid)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	// Collabora expects the raw bytes.
	return c.Blob(http.StatusOK, meta.MimeType, bytes)
}
