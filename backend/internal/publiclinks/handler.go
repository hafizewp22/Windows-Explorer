package publiclinks

import (
	"html"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"

	"windows-explorer-backend/internal/auth"
	"windows-explorer-backend/internal/files"
	"windows-explorer-backend/internal/folders"
)

type Handler struct {
	svc     *Service
	repo    *Repository
	folders *folders.Repository
	files   *files.Repository
}

func NewHandler(svc *Service, repo *Repository, foldersRepo *folders.Repository, filesRepo *files.Repository) *Handler {
	return &Handler{svc: svc, repo: repo, folders: foldersRepo, files: filesRepo}
}

type linkResponse struct {
	Enabled bool   `json:"enabled"`
	Token   string `json:"token,omitempty"`
	URL     string `json:"url,omitempty"`
}

type enableRequest struct {
	Permission string `json:"permission"`
}

func absoluteURL(c echo.Context, path string) string {
	scheme := c.Scheme()
	host := c.Request().Host
	if scheme == "" {
		scheme = "http"
	}
	return scheme + "://" + host + path
}

func wantsHTML(c echo.Context) bool {
	accept := strings.ToLower(c.Request().Header.Get("accept"))
	// Browsers typically send text/html; API clients usually don't.
	return strings.Contains(accept, "text/html") || strings.Contains(accept, "application/xhtml")
}

func publicLinkUnavailablePage(title, message string) string {
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\"/>")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"/>")
	b.WriteString("<title>")
	b.WriteString(html.EscapeString(title))
	b.WriteString("</title>")
	b.WriteString("<style>")
	b.WriteString("html,body{height:100%}")
	b.WriteString("body{font-family:system-ui,Segoe UI,Arial;max-width:920px;margin:24px auto;padding:0 16px;background:#0b1220;color:#e5e7eb}")
	b.WriteString("h1{font-size:22px;margin:0 0 8px}")
	b.WriteString("p{margin:0 0 12px;color:rgba(229,231,235,0.80)}")
	b.WriteString(".card{border:1px solid rgba(255,255,255,0.10);border-radius:12px;overflow:hidden;background:rgba(255,255,255,0.03);padding:14px}")
	b.WriteString(".muted{color:rgba(229,231,235,0.7);font-size:12px}")
	b.WriteString("a{color:#60a5fa;text-decoration:none}")
	b.WriteString("a:hover{text-decoration:underline}")
	b.WriteString("</style>")
	b.WriteString("</head><body>")
	b.WriteString("<div class=\"card\">")
	b.WriteString("<h1>")
	b.WriteString(html.EscapeString(title))
	b.WriteString("</h1>")
	b.WriteString("<p>")
	b.WriteString(html.EscapeString(message))
	b.WriteString("</p>")
	b.WriteString("<div class=\"muted\">If you think this is a mistake, ask the owner to re-share a new link.</div>")
	b.WriteString("</div>")
	b.WriteString("</body></html>")
	return b.String()
}

// Protected: GET /api/files/:id/public-link
func (h *Handler) GetFileLink(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || fileID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	okEdit, err := h.svc.acl.CanEditFile(c.Request().Context(), fileID, uid)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	if !okEdit {
		return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
	}

	tok, err := h.repo.GetActiveFileToken(c.Request().Context(), fileID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return c.JSON(http.StatusOK, linkResponse{Enabled: false})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, linkResponse{Enabled: true, Token: tok, URL: absoluteURL(c, "/api/public/files/"+tok)})
}

// Protected: POST /api/files/:id/public-link
func (h *Handler) EnableFileLink(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || fileID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	var req enableRequest
	_ = c.Bind(&req)
	okToken, err := h.svc.EnableFilePublicLink(c.Request().Context(), fileID, req.Permission, uid)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, linkResponse{Enabled: true, Token: okToken, URL: absoluteURL(c, "/api/public/files/"+okToken)})
}

// Protected: DELETE /api/files/:id/public-link
func (h *Handler) DisableFileLink(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	fileID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || fileID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}
	if err := h.svc.DisableFilePublicLink(c.Request().Context(), fileID, uid); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

// Protected: GET /api/folders/:id/public-link
func (h *Handler) GetFolderLink(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || folderID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}
	okEdit, err := h.svc.acl.CanEditFolder(c.Request().Context(), folderID, uid)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	if !okEdit {
		return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
	}

	tok, err := h.repo.GetActiveFolderToken(c.Request().Context(), folderID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return c.JSON(http.StatusOK, linkResponse{Enabled: false})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, linkResponse{Enabled: true, Token: tok, URL: absoluteURL(c, "/api/public/folders/"+tok)})
}

// Protected: POST /api/folders/:id/public-link
func (h *Handler) EnableFolderLink(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || folderID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}
	var req enableRequest
	_ = c.Bind(&req)
	tok, err := h.svc.EnableFolderPublicLink(c.Request().Context(), folderID, req.Permission, uid)
	if err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, linkResponse{Enabled: true, Token: tok, URL: absoluteURL(c, "/api/public/folders/"+tok)})
}

// Protected: DELETE /api/folders/:id/public-link
func (h *Handler) DisableFolderLink(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	folderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || folderID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid folder id"})
	}
	if err := h.svc.DisableFolderPublicLink(c.Request().Context(), folderID, uid); err != nil {
		if err.Error() == "forbidden" {
			return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, map[string]any{"ok": true})
}

// Public: GET /api/public/files/:token
func (h *Handler) PublicFile(c echo.Context) error {
	token := strings.TrimSpace(c.Param("token"))
	if token == "" {
		if wantsHTML(c) {
			return c.HTML(http.StatusBadRequest, publicLinkUnavailablePage("Invalid link", "This public link is invalid."))
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid token"})
	}
	meta, bytes, err := h.repo.GetFileContentByToken(c.Request().Context(), token)
	if err != nil {
		if err == pgx.ErrNoRows {
			if wantsHTML(c) {
				return c.HTML(http.StatusNotFound, publicLinkUnavailablePage("Link unavailable", "This file link is no longer available. It may have been disabled or expired."))
			}
			return c.JSON(http.StatusNotFound, map[string]any{"error": "not found"})
		}
		if wantsHTML(c) {
			return c.HTML(http.StatusBadRequest, publicLinkUnavailablePage("Link error", "We couldn't load this file link."))
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}

	// Let browsers preview when possible.
	c.Response().Header().Set(echo.HeaderContentType, meta.MimeType)
	c.Response().Header().Set(echo.HeaderContentDisposition, "inline; filename=\""+meta.Name+"\"")
	return c.Blob(http.StatusOK, meta.MimeType, bytes)
}

// Public: GET /api/public/folders/:token
// Renders a minimal HTML listing (no frontend required).
func (h *Handler) PublicFolderPage(c echo.Context) error {
	token := strings.TrimSpace(c.Param("token"))
	if token == "" {
		return c.HTML(http.StatusBadRequest, publicLinkUnavailablePage("Invalid link", "This public link is invalid."))
	}
	rootID, err := h.repo.GetFolderIDByToken(c.Request().Context(), token)
	if err != nil {
		if err == pgx.ErrNoRows {
			return c.HTML(http.StatusNotFound, publicLinkUnavailablePage("Link unavailable", "This folder link is no longer available. It may have been disabled or expired."))
		}
		return c.HTML(http.StatusBadRequest, publicLinkUnavailablePage("Link error", "We couldn't load this folder link."))
	}

	folderID := rootID
	if q := strings.TrimSpace(c.QueryParam("folderId")); q != "" {
		parsed, err := strconv.ParseInt(q, 10, 64)
		if err == nil && parsed > 0 {
			ok, err := h.repo.IsDescendantFolder(c.Request().Context(), rootID, parsed)
			if err == nil && ok {
				folderID = parsed
			}
		}
	}

	f, err := h.repo.GetFolder(c.Request().Context(), folderID)
	if err != nil {
		return c.HTML(http.StatusNotFound, publicLinkUnavailablePage("Folder not found", "This folder could not be found."))
	}

	childFolders, _ := h.folders.ListChildFolders(c.Request().Context(), folderID)
	childFiles, _ := h.folders.ListFilesByFolder(c.Request().Context(), folderID)

	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\"/>")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"/>")
	b.WriteString("<title>Shared folder</title>")
	b.WriteString("<style>")
	b.WriteString("html,body{height:100%}")
	b.WriteString("body{font-family:system-ui,Segoe UI,Arial;max-width:920px;margin:24px auto;padding:0 16px;background:#0b1220;color:#e5e7eb}")
	b.WriteString("h1{font-size:22px;margin:0 0 6px}")
	b.WriteString("h2{margin:18px 0 8px;font-size:16px}")
	b.WriteString("a{color:#60a5fa;text-decoration:none}")
	b.WriteString("a:hover{text-decoration:underline}")
	b.WriteString(".row{display:flex;gap:10px;padding:10px 10px;border-bottom:1px solid rgba(255,255,255,0.08);align-items:center}")
	b.WriteString(".muted{color:rgba(229,231,235,0.7);font-size:12px}")
	b.WriteString(".card{border:1px solid rgba(255,255,255,0.10);border-radius:12px;overflow:hidden;background:rgba(255,255,255,0.03)}")
	b.WriteString(".tag{font-size:12px;padding:2px 8px;border-radius:999px;background:rgba(96,165,250,0.18);border:1px solid rgba(96,165,250,0.35);color:#e5e7eb}")
	b.WriteString(".empty{padding:12px 10px}")
	b.WriteString("</style>")
	b.WriteString("</head><body>")
	b.WriteString("<h1>Shared folder: ")
	b.WriteString(html.EscapeString(f.Name))
	b.WriteString("</h1>")
	b.WriteString("<div class=\"muted\">This is a public link (no login).</div>")

	// Back link
	if folderID != rootID && f.ParentID != nil {
		b.WriteString("<div class=\"card\" style=\"margin-top:14px\"><div class=\"row\"><a href=\"/api/public/folders/")
		b.WriteString(html.EscapeString(token))
		b.WriteString("?folderId=")
		b.WriteString(strconv.FormatInt(*f.ParentID, 10))
		b.WriteString("\">← Back</a></div></div>")
	}

	b.WriteString("<h2>Folders</h2>")
	b.WriteString("<div class=\"card\">")
	if len(childFolders) == 0 {
		b.WriteString("<div class=\"empty muted\">(none)</div>")
	} else {
		for _, cf := range childFolders {
			b.WriteString("<div class=\"row\"><span class=\"tag\">Folder</span><a href=\"/api/public/folders/")
			b.WriteString(html.EscapeString(token))
			b.WriteString("?folderId=")
			b.WriteString(strconv.FormatInt(cf.ID, 10))
			b.WriteString("\">")
			b.WriteString(html.EscapeString(cf.Name))
			b.WriteString("</a></div>")
		}
	}
	b.WriteString("</div>")

	b.WriteString("<h2>Files</h2>")
	b.WriteString("<div class=\"card\">")
	if len(childFiles) == 0 {
		b.WriteString("<div class=\"empty muted\">(none)</div>")
	} else {
		for _, fx := range childFiles {
			b.WriteString("<div class=\"row\"><span class=\"tag\">File</span><a href=\"/api/public/folders/")
			b.WriteString(html.EscapeString(token))
			b.WriteString("/files/")
			b.WriteString(strconv.FormatInt(fx.ID, 10))
			b.WriteString("\">")
			b.WriteString(html.EscapeString(fx.Name))
			b.WriteString("</a></div>")
		}
	}
	b.WriteString("</div>")

	b.WriteString("</body></html>")
	return c.HTML(http.StatusOK, b.String())
}

// Public: GET /api/public/folders/:token/files/:fileId
func (h *Handler) PublicFolderFile(c echo.Context) error {
	token := strings.TrimSpace(c.Param("token"))
	if token == "" {
		if wantsHTML(c) {
			return c.HTML(http.StatusBadRequest, publicLinkUnavailablePage("Invalid link", "This public link is invalid."))
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid token"})
	}
	rootID, err := h.repo.GetFolderIDByToken(c.Request().Context(), token)
	if err != nil {
		if err == pgx.ErrNoRows {
			if wantsHTML(c) {
				return c.HTML(http.StatusNotFound, publicLinkUnavailablePage("Link unavailable", "This folder link is no longer available. It may have been disabled or expired."))
			}
			return c.JSON(http.StatusNotFound, map[string]any{"error": "not found"})
		}
		if wantsHTML(c) {
			return c.HTML(http.StatusBadRequest, publicLinkUnavailablePage("Link error", "We couldn't load this folder link."))
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}

	fileID, err := strconv.ParseInt(c.Param("fileId"), 10, 64)
	if err != nil || fileID <= 0 {
		if wantsHTML(c) {
			return c.HTML(http.StatusBadRequest, publicLinkUnavailablePage("Invalid file", "This file link is invalid."))
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid file id"})
	}

	// Load file meta+content by id and validate the file is within the shared folder tree.
	meta, bytes, err := h.files.GetContent(c.Request().Context(), fileID)
	if err != nil {
		if err == pgx.ErrNoRows {
			if wantsHTML(c) {
				return c.HTML(http.StatusNotFound, publicLinkUnavailablePage("File not found", "This file could not be found."))
			}
			return c.JSON(http.StatusNotFound, map[string]any{"error": "not found"})
		}
		if wantsHTML(c) {
			return c.HTML(http.StatusBadRequest, publicLinkUnavailablePage("File error", "We couldn't load this file."))
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}

	ok, err := h.repo.IsDescendantFolder(c.Request().Context(), rootID, meta.FolderID)
	if err != nil || !ok {
		if wantsHTML(c) {
			return c.HTML(http.StatusForbidden, publicLinkUnavailablePage("Access denied", "You don't have access to this file from this shared folder."))
		}
		return c.JSON(http.StatusForbidden, map[string]any{"error": "forbidden"})
	}

	c.Response().Header().Set(echo.HeaderContentType, meta.MimeType)
	c.Response().Header().Set(echo.HeaderContentDisposition, "inline; filename=\""+meta.Name+"\"")
	return c.Blob(http.StatusOK, meta.MimeType, bytes)
}
