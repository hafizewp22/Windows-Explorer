package folders

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/labstack/echo/v4"

	"windows-explorer-backend/internal/auth"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type renameRequest struct {
	Name string `json:"name"`
}

type setColorRequest struct {
	Color *string `json:"color"`
}

type createFolderRequest struct {
	ParentID *int64 `json:"parentId"`
	Name     string `json:"name"`
}

type moveFolderRequest struct {
	ParentID *int64 `json:"parentId"`
}

type reorderFolderRequest struct {
	Direction string `json:"direction"`
}

func (h *Handler) GetTree(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	ctx := c.Request().Context()
	scope := strings.TrimSpace(c.QueryParam("scope"))
	tree, err := h.svc.GetTreeScoped(ctx, uid, scope)
	if err != nil {
		if err.Error() == "invalid scope" {
			return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid scope"})
		}
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, tree)
}

func (h *Handler) GetChildren(c echo.Context) error {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}

	ctx := c.Request().Context()
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	resp, err := h.svc.GetChildren(ctx, id, uid)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return c.JSON(http.StatusNotFound, map[string]any{"error": "folder not found"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, resp)
}

func (h *Handler) ListSharedFiles(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	items, err := h.svc.ListSharedFiles(c.Request().Context(), uid)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, items)
}

func (h *Handler) Rename(c echo.Context) error {
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}

	var req renameRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	if err := h.svc.Rename(c.Request().Context(), folderID, req.Name, uid); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "uq_folders_child_name" || pgErr.ConstraintName == "uq_folders_root_name" {
				return c.JSON(http.StatusConflict, map[string]any{"error": "folder name already exists"})
			}
			return c.JSON(http.StatusConflict, map[string]any{"error": "conflict"})
		}
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) SetColor(c echo.Context) error {
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}

	var req setColorRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	if err := h.svc.SetColor(c.Request().Context(), folderID, req.Color, uid); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		if err.Error() == "invalid color" {
			return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid color"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) Delete(c echo.Context) error {
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}

	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	if err := h.svc.Delete(c.Request().Context(), folderID, uid); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) Restore(c echo.Context) error {
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}

	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	conflict := c.QueryParam("conflict")
	if err := h.svc.RestoreWithConflict(c.Request().Context(), folderID, uid, conflict); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		if errors.Is(err, ErrNameConflict) {
			return c.JSON(http.StatusConflict, map[string]any{"error": "name already exists"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) DeletePermanent(c echo.Context) error {
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}

	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	if err := h.svc.DeletePermanent(c.Request().Context(), folderID, uid); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) Create(c echo.Context) error {
	var req createFolderRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	id, err := h.svc.Create(c.Request().Context(), req.ParentID, req.Name, uid)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "uq_folders_child_name" || pgErr.ConstraintName == "uq_folders_root_name" {
				return c.JSON(http.StatusConflict, map[string]any{"error": "folder name already exists"})
			}
			return c.JSON(http.StatusConflict, map[string]any{"error": "conflict"})
		}
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"id": id})
}

func (h *Handler) Move(c echo.Context) error {
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}

	var req moveFolderRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	if err := h.svc.Move(c.Request().Context(), folderID, req.ParentID, uid); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) Reorder(c echo.Context) error {
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}

	var req reorderFolderRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	if err := h.svc.Reorder(c.Request().Context(), folderID, req.Direction, uid); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}
