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

	"windows-explorer-backend/internal/config"
	"windows-explorer-backend/internal/files"
	"windows-explorer-backend/internal/folders"
	"windows-explorer-backend/internal/search"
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

	repo := folders.NewRepository(pool)
	svc := folders.NewService(repo)
	h := folders.NewHandler(svc)

	maxUploadBytes := int64(20 * 1024 * 1024)
	if v := configEnvInt64("MAX_UPLOAD_BYTES", 0); v > 0 {
		maxUploadBytes = v
	}
	fileRepo := files.NewRepository(pool)
	fileSvc := files.NewService(fileRepo, maxUploadBytes)
	fileH := files.NewHandler(fileSvc)

	searchRepo := search.NewRepository(pool)
	searchSvc := search.NewService(searchRepo)
	searchH := search.NewHandler(searchSvc)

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

	// Basic upload guard (service also checks max bytes)
	e.Use(middleware.BodyLimit("25M"))

	e.GET("/health", func(c echo.Context) error { return c.String(http.StatusOK, "ok") })

	api := e.Group("/api")
	api.GET("/tree", h.GetTree)
	api.POST("/folders", h.Create)
	api.GET("/folders/:id/children", h.GetChildren)
	api.POST("/folders/:id/move", h.Move)
	api.POST("/folders/:id/reorder", h.Reorder)
	api.PATCH("/folders/:id/rename", h.Rename)
	api.DELETE("/folders/:id", h.Delete)
	api.POST("/folders/:id/upload", fileH.Upload)

	api.GET("/files/:id/download", fileH.Download)
	api.GET("/files/:id/base64", fileH.Base64)
	api.POST("/files/:id/move", fileH.Move)
	api.POST("/files/:id/copy", fileH.Copy)
	api.PATCH("/files/:id/rename", fileH.Rename)
	api.DELETE("/files/:id", fileH.Delete)

	api.GET("/search", searchH.Search)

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
