package auth

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt"
	"github.com/labstack/echo/v4"
)

type contextKey string

const userIDKey contextKey = "userID"

func UserIDFromContext(c echo.Context) (int64, bool) {
	v := c.Get(string(userIDKey))
	id, ok := v.(int64)
	return id, ok
}

type Claims struct {
	UserID int64  `json:"uid"`
	Email  string `json:"email"`
	jwt.StandardClaims
}

func SignToken(secret string, userID int64, email string, ttl time.Duration) (string, error) {
	if strings.TrimSpace(secret) == "" {
		return "", errors.New("jwt secret is required")
	}
	if userID <= 0 {
		return "", errors.New("invalid user id")
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}

	now := time.Now()
	claims := Claims{
		UserID: userID,
		Email:  email,
		StandardClaims: jwt.StandardClaims{
			IssuedAt:  now.Unix(),
			ExpiresAt: now.Add(ttl).Unix(),
			Subject:   "user",
		},
	}

	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString([]byte(secret))
}

func RequireAuth(secret string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			authz := c.Request().Header.Get(echo.HeaderAuthorization)
			if authz == "" {
				return c.JSON(http.StatusUnauthorized, map[string]any{"error": "missing authorization"})
			}
			parts := strings.SplitN(authz, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				return c.JSON(http.StatusUnauthorized, map[string]any{"error": "invalid authorization"})
			}

			tokenStr := strings.TrimSpace(parts[1])
			if tokenStr == "" {
				return c.JSON(http.StatusUnauthorized, map[string]any{"error": "invalid authorization"})
			}

			token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
				if t.Method != jwt.SigningMethodHS256 {
					return nil, errors.New("unexpected signing method")
				}
				return []byte(secret), nil
			})
			if err != nil {
				return c.JSON(http.StatusUnauthorized, map[string]any{"error": "invalid token"})
			}
			claims, ok := token.Claims.(*Claims)
			if !ok || !token.Valid || claims.UserID <= 0 {
				return c.JSON(http.StatusUnauthorized, map[string]any{"error": "invalid token"})
			}

			c.Set(string(userIDKey), claims.UserID)
			return next(c)
		}
	}
}

// RequireAuthFromQuery validates a JWT from query param (e.g. access_token used by WOPI hosts)
// and stores the user id in context the same way RequireAuth does.
func RequireAuthFromQuery(secret string, paramName string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			tokenStr := strings.TrimSpace(c.QueryParam(paramName))
			if tokenStr == "" {
				// Allow header-based auth as fallback.
				return RequireAuth(secret)(next)(c)
			}

			token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
				if t.Method != jwt.SigningMethodHS256 {
					return nil, errors.New("unexpected signing method")
				}
				return []byte(secret), nil
			})
			if err != nil {
				return c.JSON(http.StatusUnauthorized, map[string]any{"error": "invalid token"})
			}
			claims, ok := token.Claims.(*Claims)
			if !ok || !token.Valid || claims.UserID <= 0 {
				return c.JSON(http.StatusUnauthorized, map[string]any{"error": "invalid token"})
			}

			c.Set(string(userIDKey), claims.UserID)
			return next(c)
		}
	}
}
