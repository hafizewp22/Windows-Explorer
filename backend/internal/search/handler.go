package search

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"

	"windows-explorer-backend/internal/auth"
)

type Service interface {
	Search(ctx echo.Context, query string, limit int) (any, error)
}

type Handler struct {
	svc *ServiceImpl
}

func NewHandler(svc *ServiceImpl) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Search(c echo.Context) error {
	uid, ok := auth.UserIDFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
	}
	q := strings.TrimSpace(c.QueryParam("q"))
	if q == "" {
		return c.JSON(http.StatusOK, map[string]any{"folders": []any{}, "files": []any{}})
	}

	limit := 50
	if l := strings.TrimSpace(c.QueryParam("limit")); l != "" {
		if v, err := strconv.Atoi(l); err == nil && v > 0 && v <= 200 {
			limit = v
		}
	}

	resp, err := h.svc.SearchForUser(c.Request().Context(), q, limit, uid)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
	return c.JSON(http.StatusOK, resp)
}
