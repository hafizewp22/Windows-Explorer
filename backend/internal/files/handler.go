package files

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"

	"windows-explorer-backend/internal/auth"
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
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	f, err := c.FormFile("file")
	if err != nil {
		// BodyLimit / MaxBytesReader can cause multipart parsing to fail; surface a clean 413.
		var he *echo.HTTPError
		if errors.As(err, &he) {
			if he.Code == http.StatusRequestEntityTooLarge {
				return c.JSON(http.StatusRequestEntityTooLarge, map[string]any{"error": "file too large"})
			}
		}
		if strings.Contains(strings.ToLower(err.Error()), "request body too large") {
			return c.JSON(http.StatusRequestEntityTooLarge, map[string]any{"error": "file too large"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "file is required"})
	}

	// Optional overrides
	name := strings.TrimSpace(c.FormValue("name"))
	if name == "" {
		name = f.Filename
	}
	conflict := strings.TrimSpace(strings.ToLower(c.FormValue("conflict")))
	if conflict == "" {
		conflict = "error"
	}

	maxBytes := h.svc.MaxUploadBytes()
	if maxBytes > 0 && f.Size > 0 && f.Size > maxBytes {
		return c.JSON(http.StatusRequestEntityTooLarge, map[string]any{"error": "file too large"})
	}

	src, err := f.Open()
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "cannot open uploaded file"})
	}
	defer src.Close()

	var r io.Reader = src
	if maxBytes > 0 {
		r = io.LimitReader(src, maxBytes+1)
	}
	bytes, err := io.ReadAll(r)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": "cannot read uploaded file"})
	}
	if maxBytes > 0 && int64(len(bytes)) > maxBytes {
		return c.JSON(http.StatusRequestEntityTooLarge, map[string]any{"error": "file too large"})
	}

	id, finalName, err := h.svc.UploadWithConflict(c.Request().Context(), folderID, name, f.Header.Get("Content-Type"), bytes, uid, conflict)
	if err != nil {
		if errors.Is(err, echo.ErrStatusRequestEntityTooLarge) {
			return c.JSON(http.StatusRequestEntityTooLarge, map[string]any{"error": "file too large"})
		}
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		if errors.Is(err, ErrNameConflict) {
			return c.JSON(http.StatusConflict, map[string]any{"error": "name already exists"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"id": id, "name": finalName})
}

func (h *Handler) Download(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	meta, bytes, err := h.svc.GetDownload(c.Request().Context(), fileID, uid)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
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
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	resp, err := h.svc.GetBase64(c.Request().Context(), fileID, uid)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, resp)
}

func (h *Handler) Meta(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	meta, err := h.svc.GetMetaForView(c.Request().Context(), fileID, uid)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, meta)
}

func (h *Handler) Move(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	var req moveCopyRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	if err := h.svc.Move(c.Request().Context(), fileID, req.FolderID, uid); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) Copy(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	var req moveCopyRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	newID, err := h.svc.Copy(c.Request().Context(), fileID, req.FolderID, uid)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"id": newID})
}

func (h *Handler) Rename(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	var req renameRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	if err := h.svc.Rename(c.Request().Context(), fileID, req.Name, uid); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) Delete(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	if err := h.svc.Delete(c.Request().Context(), fileID, uid); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) Restore(c echo.Context) error {
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	conflict := c.QueryParam("conflict")
	if err := h.svc.RestoreWithConflict(c.Request().Context(), fileID, uid, conflict); err != nil {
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
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	if err := h.svc.DeletePermanent(c.Request().Context(), fileID, uid); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}
