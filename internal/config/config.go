package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port               string
	AppEnv             string
	AutoMigrate        bool
	DatabaseURL        string
	AuthSecret         string
	CookieSecure       bool
	SupabaseURL        string
	SupabaseServiceKey string
	SupabaseBucket     string
}

// Load reads configuration from the environment and validates required fields.
func Load() (Config, error) {
	cfg := Config{
		Port:               getEnvOrDefault("PORT", "8080"),
		AppEnv:             getEnvOrDefault("APP_ENV", "development"),
		AutoMigrate:        getEnvBool("AUTO_MIGRATE", true),
		DatabaseURL:        strings.TrimSpace(os.Getenv("DATABASE_URL")),
		AuthSecret:         strings.TrimSpace(os.Getenv("AUTH_SECRET")),
		CookieSecure:       getEnvBool("COOKIE_SECURE", false),
		SupabaseURL:        strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/"),
		SupabaseServiceKey: strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_KEY")),
		SupabaseBucket:     getEnvOrDefault("SUPABASE_BUCKET", "po-pdfs"),
	}

	if cfg.AppEnv == "production" && cfg.AuthSecret == "" {
		return Config{}, fmt.Errorf("AUTH_SECRET is required when APP_ENV=production")
	}

	return cfg, nil
}

func getEnvOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return parsed
}
