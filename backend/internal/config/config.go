package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Port             string
	DatabaseURL      string
	CORSAllowOrigins []string
	JWTSecret        string
	JWTTTLHours      int
}

func Load() (Config, error) {
	_ = godotenv.Load()

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		built, err := buildDatabaseURLFromParts()
		if err != nil {
			return Config{}, err
		}
		databaseURL = built
	}

	cfg := Config{
		Port:        getEnv("PORT", "8080"),
		DatabaseURL: databaseURL,
		// Default to '*' for local development to avoid common localhost/127.0.0.1/port mismatches.
		// In production, set CORS_ALLOW_ORIGINS explicitly.
		CORSAllowOrigins: splitCSV(getEnv("CORS_ALLOW_ORIGINS", "*")),
		// In production, set a strong secret.
		JWTSecret:   getEnv("JWT_SECRET", "dev-secret-change-me"),
		JWTTTLHours: envInt(getEnv("JWT_TTL_HOURS", "168"), 168),
	}

	return cfg, nil
}

func envInt(raw string, fallback int) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	v := 0
	for _, ch := range raw {
		if ch < '0' || ch > '9' {
			return fallback
		}
		v = v*10 + int(ch-'0')
		if v > 24*365*10 {
			return fallback
		}
	}
	if v <= 0 {
		return fallback
	}
	return v
}

func buildDatabaseURLFromParts() (string, error) {
	// Allow either DB_PORT or PORT_SERVICE (as requested).
	port := strings.TrimSpace(getEnv("DB_PORT", ""))
	if port == "" {
		port = strings.TrimSpace(getEnv("PORT_SERVICE", "5432"))
	}

	user := strings.TrimSpace(getEnv("DB_USER", ""))
	password := os.Getenv("DB_PASSWORD")
	host := strings.TrimSpace(getEnv("DB_HOST", "localhost"))
	dbName := strings.TrimSpace(getEnv("DB_NAME", ""))

	// DB_PROTOCOL isn't used by pgx/postgres URLs, but we accept it for compatibility.
	_ = getEnv("DB_PROTOCOL", "")

	if user == "" || dbName == "" {
		return "", errors.New("DATABASE_URL is required, or set DB_USER and DB_NAME (and optionally DB_PASSWORD, DB_HOST, DB_PORT/PORT_SERVICE)")
	}

	// Note: We keep this simple; if password contains special URL characters, users should prefer DATABASE_URL.
	if strings.TrimSpace(password) == "" {
		return fmt.Sprintf("postgres://%s@%s:%s/%s?sslmode=disable", user, host, port, dbName), nil
	}
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, password, host, port, dbName), nil
}

func getEnv(key, fallback string) string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	return v
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		out = append(out, p)
	}
	return out
}
