package activity

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"

	"windows-explorer-backend/internal/acl"
	"windows-explorer-backend/internal/auth"
)

type Handler struct {
	repo *Repository
	acl  *acl.Repository
}

func NewHandler(repo *Repository, aclRepo *acl.Repository) *Handler {
	return &Handler{repo: repo, acl: aclRepo}
}

func (h *Handler) FolderActivity(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || folderID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}
	allowed, err := h.acl.CanViewFolder(c.Request().Context(), folderID, uid)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
	if !allowed {
		return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
	}

	items, err := h.repo.ListForResource(c.Request().Context(), "folder", folderID, 100)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, items)
}

func (h *Handler) FileActivity(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || fileID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	allowed, err := h.acl.CanViewFile(c.Request().Context(), fileID, uid)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
	if !allowed {
		return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
	}

	items, err := h.repo.ListForResource(c.Request().Context(), "file", fileID, 100)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, items)
}

func (h *Handler) Notifications(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	since := strings.TrimSpace(c.QueryParam("since"))
	if since == "" {
		since = ""
	}
	var sincePtr *string
	if since != "" {
		sincePtr = &since
	}

	limit := 50
	if v := strings.TrimSpace(c.QueryParam("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}

	includeSelf := false
	if v := strings.TrimSpace(c.QueryParam("includeSelf")); v != "" {
		includeSelf = (v == "1" || strings.EqualFold(v, "true"))
	}

	items, err := h.repo.ListNotificationsForUser(c.Request().Context(), uid, sincePtr, limit, includeSelf)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, items)
}
