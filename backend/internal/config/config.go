package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AppEnv              string
	APIPort             string
	DatabaseURL         string
	SessionTTLHours     int
	CookieSecure        bool
	ExamBrowserSecret   string
	MediaRoot           string
	MaxUploadMB         int64
	CORSAllowedOrigins  []string
	SeedAdminIdentifier string
	SeedAdminPIN        string
}

func Load() Config {
	return Config{
		AppEnv:              getEnv("APP_ENV", "development"),
		APIPort:             getEnv("API_PORT", "8080"),
		DatabaseURL:         getEnv("DATABASE_URL", "postgres://pkbm:pkbm_secret_dev@localhost:5432/pkbm_cbt?sslmode=disable"),
		SessionTTLHours:     getEnvInt("SESSION_TTL_HOURS", 12),
		CookieSecure:        getEnvBool("COOKIE_SECURE", false),
		ExamBrowserSecret:   getEnv("EXAM_BROWSER_SECRET", "dev-exam-browser-secret-change-me"),
		MediaRoot:           getEnv("MEDIA_ROOT", "./media_uploads"),
		MaxUploadMB:         int64(getEnvInt("MAX_UPLOAD_MB", 5)),
		CORSAllowedOrigins:  splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173")),
		SeedAdminIdentifier: getEnv("SEED_ADMIN_IDENTIFIER", "admin"),
		SeedAdminPIN:        getEnv("SEED_ADMIN_PIN", "admin123"),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getEnvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
