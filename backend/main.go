package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"windows-explorer-backend/internal/acl"
	"windows-explorer-backend/internal/activity"
	"windows-explorer-backend/internal/auth"
	"windows-explorer-backend/internal/comments"
	"windows-explorer-backend/internal/config"
	"windows-explorer-backend/internal/files"
	"windows-explorer-backend/internal/folders"
	"windows-explorer-backend/internal/publiclinks"
	"windows-explorer-backend/internal/search"
	"windows-explorer-backend/internal/shares"
	"windows-explorer-backend/internal/trash"
	"windows-explorer-backend/internal/uploadzip"
	"windows-explorer-backend/internal/users"
	"windows-explorer-backend/internal/wopi"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	aclRepo := acl.NewRepository(pool)
	actRepo := activity.NewRepository(pool)

	userRepo := users.NewRepository(pool)
	userSvc := users.NewService(userRepo)
	userH := users.NewHandler(userSvc, cfg.JWTSecret, time.Duration(cfg.JWTTTLHours)*time.Hour)

	repo := folders.NewRepository(pool)
	svc := folders.NewService(repo, aclRepo, actRepo)
	h := folders.NewHandler(svc)

	// Default to a reasonably large limit so local dev (non-docker) can upload ZIPs.
	// Override via MAX_UPLOAD_BYTES.
	maxUploadBytes := int64(512 * 1024 * 1024)
	if v := configEnvInt64("MAX_UPLOAD_BYTES", 0); v > 0 {
		maxUploadBytes = v
	}
	fileRepo := files.NewRepository(pool)
	fileSvc := files.NewService(fileRepo, maxUploadBytes, aclRepo, actRepo)
	fileH := files.NewHandler(fileSvc)

	maxZipUnpackBytes := configEnvInt64("MAX_ZIP_UNPACK_BYTES", 0)
	if maxZipUnpackBytes <= 0 {
		if maxUploadBytes > 0 {
			maxZipUnpackBytes = maxUploadBytes * 4
		}
	}
	maxZipEntries := int(configEnvInt64("MAX_ZIP_ENTRIES", 20000))
	zipH := uploadzip.NewHandler(repo, svc, fileSvc, aclRepo, maxZipUnpackBytes, maxZipEntries)

	searchRepo := search.NewRepository(pool)
	searchSvc := search.NewService(searchRepo)
	searchH := search.NewHandler(searchSvc)

	shareRepo := shares.NewRepository(pool)
	shareSvc := shares.NewService(shareRepo, aclRepo, actRepo, userRepo)
	shareH := shares.NewHandler(shareSvc)

	publicLinksRepo := publiclinks.NewRepository(pool)
	publicLinksSvc := publiclinks.NewService(publicLinksRepo, aclRepo)
	publicLinksH := publiclinks.NewHandler(publicLinksSvc, publicLinksRepo, repo, fileRepo)

	commentRepo := comments.NewRepository(pool)
	commentSvc := comments.NewService(commentRepo, aclRepo, actRepo)
	commentH := comments.NewHandler(commentSvc)

	activityH := activity.NewHandler(actRepo, aclRepo)

	trashRepo := trash.NewRepository(pool)
	trashH := trash.NewHandler(trashRepo)

	wopiH := wopi.NewHandler(fileSvc, aclRepo, userSvc)

	e := echo.New()
	e.HideBanner = true
	e.Use(middleware.Recover())
	e.Use(middleware.Logger())

	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: cfg.CORSAllowOrigins,
		AllowMethods: []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowHeaders: []string{echo.HeaderOrigin, echo.HeaderContentType, echo.HeaderAccept, echo.HeaderAuthorization},
	}))

	// Ensure preflight requests are routed (PATCH/POST with JSON triggers OPTIONS).
	// Without an OPTIONS route, some setups return 404 and the browser reports a CORS error.
	e.OPTIONS("/*", func(c echo.Context) error { return c.NoContent(http.StatusNoContent) })

	// Basic upload guard (service also checks max bytes). Keep this aligned with MAX_UPLOAD_BYTES.
	// BodyLimit must allow a bit of multipart overhead.
	bodyLimitBytes := int64(25 * 1024 * 1024)
	if maxUploadBytes > 0 {
		bodyLimitBytes = maxUploadBytes + int64(6*1024*1024)
	}
	e.Use(middleware.BodyLimit(strconv.FormatInt(bodyLimitBytes, 10)))

	e.GET("/health", func(c echo.Context) error { return c.String(http.StatusOK, "ok") })

	api := e.Group("/api")
	authz := auth.RequireAuth(cfg.JWTSecret)

	authGroup := api.Group("/auth")
	authGroup.POST("/register", userH.Register)
	authGroup.POST("/login", userH.Login)
	authGroup.GET("/me", userH.Me, authz)

	protected := api.Group("", authz)
	protected.GET("/users", userH.List)
	protected.PATCH("/me/preferences", userH.UpdatePreferences)

	// WOPI endpoints for Collabora Online (server-to-server calls).
	// Auth token is passed via ?access_token=... in WOPI source URLs.
	wopiGroup := api.Group("/wopi", auth.RequireAuthFromQuery(cfg.JWTSecret, "access_token"))
	wopiGroup.GET("/files/:id", wopiH.CheckFileInfo)
	wopiGroup.GET("/files/:id/contents", wopiH.GetFile)

	protected.GET("/tree", h.GetTree)
	protected.GET("/shared/files", h.ListSharedFiles)
	protected.POST("/folders", h.Create)
	protected.GET("/folders/:id/children", h.GetChildren)
	protected.POST("/folders/:id/move", h.Move)
	protected.POST("/folders/:id/reorder", h.Reorder)
	protected.PATCH("/folders/:id/rename", h.Rename)
	protected.PATCH("/folders/:id/color", h.SetColor)
	protected.DELETE("/folders/:id", h.Delete)
	protected.POST("/folders/:id/restore", h.Restore)
	protected.DELETE("/folders/:id/permanent", h.DeletePermanent)
	protected.POST("/folders/:id/upload", fileH.Upload)
	protected.POST("/folders/:id/upload-zip", zipH.UploadZip)
	protected.GET("/upload-jobs/:id", zipH.GetJob)

	protected.GET("/files/:id/download", fileH.Download)
	protected.GET("/files/:id/meta", fileH.Meta)
	protected.GET("/files/:id/base64", fileH.Base64)
	protected.POST("/files/:id/move", fileH.Move)
	protected.POST("/files/:id/copy", fileH.Copy)
	protected.PATCH("/files/:id/rename", fileH.Rename)
	protected.DELETE("/files/:id", fileH.Delete)
	protected.POST("/files/:id/restore", fileH.Restore)
	protected.DELETE("/files/:id/permanent", fileH.DeletePermanent)

	protected.GET("/trash", trashH.List)

	protected.GET("/search", searchH.Search)

	protected.GET("/folders/:id/shares", shareH.ListFolderShares)
	protected.POST("/folders/:id/shares", shareH.ShareFolder)
	protected.DELETE("/folders/:id/shares/:userId", shareH.UnshareFolder)

	protected.GET("/files/:id/shares", shareH.ListFileShares)
	protected.POST("/files/:id/shares", shareH.ShareFile)
	protected.DELETE("/files/:id/shares/:userId", shareH.UnshareFile)

	protected.GET("/files/:id/public-link", publicLinksH.GetFileLink)
	protected.POST("/files/:id/public-link", publicLinksH.EnableFileLink)
	protected.DELETE("/files/:id/public-link", publicLinksH.DisableFileLink)

	protected.GET("/folders/:id/public-link", publicLinksH.GetFolderLink)
	protected.POST("/folders/:id/public-link", publicLinksH.EnableFolderLink)
	protected.DELETE("/folders/:id/public-link", publicLinksH.DisableFolderLink)

	public := api.Group("/public")
	public.GET("/files/:token", publicLinksH.PublicFile)
	public.GET("/folders/:token", publicLinksH.PublicFolderPage)
	public.GET("/folders/:token/files/:fileId", publicLinksH.PublicFolderFile)

	protected.GET("/folders/:id/comments", commentH.ListFolder)
	protected.POST("/folders/:id/comments", commentH.AddFolder)
	protected.GET("/files/:id/comments", commentH.ListFile)
	protected.POST("/files/:id/comments", commentH.AddFile)

	protected.GET("/folders/:id/activity", activityH.FolderActivity)
	protected.GET("/files/:id/activity", activityH.FileActivity)
	protected.GET("/notifications", activityH.Notifications)

	log.Printf("backend listening on :%s", cfg.Port)
	if err := e.Start(":" + cfg.Port); err != nil {
		log.Fatal(err)
	}
}

func configEnvInt64(key string, fallback int64) int64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}
