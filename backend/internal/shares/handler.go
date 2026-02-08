package shares

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"

	"windows-explorer-backend/internal/auth"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type shareRequest struct {
	UserID     *int64 `json:"userId"`
	Email      string `json:"email"`
	Permission string `json:"permission"`
}

func (r shareRequest) resolveTarget() (userID int64, email string) {
	if r.UserID != nil && *r.UserID > 0 {
		return *r.UserID, ""
	}
	return 0, strings.TrimSpace(r.Email)
}

func (h *Handler) ListFolderShares(c echo.Context) error {
	actorID, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || folderID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}
	items, err := h.svc.ListFolderShares(c.Request().Context(), folderID, actorID)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, items)
}

func (h *Handler) ShareFolder(c echo.Context) error {
	actorID, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || folderID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}
	var req shareRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}
	userID, email := req.resolveTarget()
	if userID <= 0 && email == "" {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "userId or email is required"})
	}
	if email != "" {
		resolved, err := h.svc.ResolveUserIDByEmail(c.Request().Context(), email)
		if err != nil {
			if err == pgx.ErrNoRows {
				return c.JSON(http.StatusNotFound, map[string]any{"error": "user not found"})
			}
			return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
		}
		userID = resolved
	}
	if err := h.svc.ShareFolder(c.Request().Context(), folderID, userID, req.Permission, actorID); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) UnshareFolder(c echo.Context) error {
	actorID, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || folderID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}
	targetID, err := strconv.ParseInt(c.Param("userId"), 10, 64)
	if err != nil || targetID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid user id"})
	}
	if err := h.svc.UnshareFolder(c.Request().Context(), folderID, targetID, actorID); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) ListFileShares(c echo.Context) error {
	actorID, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || fileID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	items, err := h.svc.ListFileShares(c.Request().Context(), fileID, actorID)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, items)
}

func (h *Handler) ShareFile(c echo.Context) error {
	actorID, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || fileID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	var req shareRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}
	userID, email := req.resolveTarget()
	if userID <= 0 && email == "" {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "userId or email is required"})
	}
	if email != "" {
		resolved, err := h.svc.ResolveUserIDByEmail(c.Request().Context(), email)
		if err != nil {
			if err == pgx.ErrNoRows {
				return c.JSON(http.StatusNotFound, map[string]any{"error": "user not found"})
			}
			return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
		}
		userID = resolved
	}
	if err := h.svc.ShareFile(c.Request().Context(), fileID, userID, req.Permission, actorID); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) UnshareFile(c echo.Context) error {
	actorID, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || fileID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	targetID, err := strconv.ParseInt(c.Param("userId"), 10, 64)
	if err != nil || targetID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid user id"})
	}
	if err := h.svc.UnshareFile(c.Request().Context(), fileID, targetID, actorID); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}
