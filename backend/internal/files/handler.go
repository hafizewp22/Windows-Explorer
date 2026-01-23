package files

import (
	"io"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type moveCopyRequest struct {
	FolderID int64 `json:"folderId"`
}

type renameRequest struct {
	Name string `json:"name"`
}

func (h *Handler) Upload(c echo.Context) error {
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}

	f, err := c.FormFile("file")
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "file is required"})
	}

	src, err := f.Open()
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "cannot open uploaded file"})
	}
	defer src.Close()

	bytes, err := io.ReadAll(src)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": "cannot read uploaded file"})
	}

	id, err := h.svc.Upload(c.Request().Context(), folderID, f.Filename, f.Header.Get("Content-Type"), bytes)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"id": id})
}

func (h *Handler) Download(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}

	meta, bytes, err := h.svc.GetDownload(c.Request().Context(), fileID)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}

	c.Response().Header().Set(echo.HeaderContentType, meta.MimeType)
	c.Response().Header().Set(echo.HeaderContentDisposition, "attachment; filename=\""+meta.Name+"\"")
	return c.Blob(http.StatusOK, meta.MimeType, bytes)
}

func (h *Handler) Base64(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}

	resp, err := h.svc.GetBase64(c.Request().Context(), fileID)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, resp)
}

func (h *Handler) Move(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}

	var req moveCopyRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	if err := h.svc.Move(c.Request().Context(), fileID, req.FolderID); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) Copy(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}

	var req moveCopyRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	newID, err := h.svc.Copy(c.Request().Context(), fileID, req.FolderID)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"id": newID})
}

func (h *Handler) Rename(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}

	var req renameRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	if err := h.svc.Rename(c.Request().Context(), fileID, req.Name); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) Delete(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}

	if err := h.svc.Delete(c.Request().Context(), fileID); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}
