package users

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"

	"windows-explorer-backend/internal/auth"
)

type Handler struct {
	svc       *Service
	jwtSecret string
	jwtTTL    time.Duration
}

func NewHandler(svc *Service, jwtSecret string, jwtTTL time.Duration) *Handler {
	return &Handler{svc: svc, jwtSecret: jwtSecret, jwtTTL: jwtTTL}
}

type registerRequest struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type updatePreferencesRequest struct {
	CodeColorMode string `json:"codeColorMode"`
}

func (h *Handler) Register(c echo.Context) error {
	var req registerRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	u, err := h.svc.Register(c.Request().Context(), req.Email, req.DisplayName, req.Password)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}

	tok, err := auth.SignToken(h.jwtSecret, u.ID, u.Email, h.jwtTTL)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}

	return c.JSON(http.StatusOK, map[string]any{"token": tok, "user": u})
}

func (h *Handler) Login(c echo.Context) error {
	var req loginRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	u, err := h.svc.Authenticate(c.Request().Context(), req.Email, req.Password)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "invalid credentials"})
	}

	tok, err := auth.SignToken(h.jwtSecret, u.ID, u.Email, h.jwtTTL)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}

	return c.JSON(http.StatusOK, map[string]any{"token": tok, "user": u})
}

func (h *Handler) Me(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	u, err := h.svc.Me(c.Request().Context(), uid)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, u)
}

func (h *Handler) List(c echo.Context) error {
	q := c.QueryParam("q")
	limit := 20
	users, err := h.svc.ListUsers(c.Request().Context(), q, limit)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, users)
}

func (h *Handler) UpdatePreferences(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}

	var req updatePreferencesRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid body"})
	}

	u, err := h.svc.UpdateCodeColorMode(c.Request().Context(), uid, req.CodeColorMode)
	if err != nil {
		if err.Error() == "invalid codeColorMode" {
			return c.JSON(http.StatusBadRequest, map[string]any{"error": "invalid codeColorMode"})
		}
		return c.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, u)
}
