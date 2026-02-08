package comments

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"

	"windows-explorer-backend/internal/auth"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type addRequest struct {
	Body string `json:"body"`
}

func (h *Handler) ListFolder(c echo.Context) error {
	actorID, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || folderID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}
	items, err := h.svc.ListFolderComments(c.Request().Context(), folderID, actorID)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, items)
}

func (h *Handler) AddFolder(c echo.Context) error {
	actorID, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || folderID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}
	var req addRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}
	id, err := h.svc.AddFolderComment(c.Request().Context(), folderID, actorID, req.Body)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"id": id})
}

func (h *Handler) ListFile(c echo.Context) error {
	actorID, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || fileID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	items, err := h.svc.ListFileComments(c.Request().Context(), fileID, actorID)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, items)
}

func (h *Handler) AddFile(c echo.Context) error {
	actorID, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || fileID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	var req addRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}
	id, err := h.svc.AddFileComment(c.Request().Context(), fileID, actorID, req.Body)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"id": id})
}
