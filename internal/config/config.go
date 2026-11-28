package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds runtime configuration loaded from environment variables (and .env / .env.local if present).
type Config struct {
	Port                string
	AppEnv              string
	AutoMigrate         bool
	AllowDemoReset      bool
	DatabaseURL         string
	DatabaseURLUnpooled string
	AuthSecret          string
	CookieSecure        bool

	// Neon Object Storage (S3-compatible path-style + SigV4)
	AWSEndpointURLS3   string
	AWSRegion          string
	AWSAccessKeyID     string
	AWSSecretAccessKey string
	S3Bucket           string

	// Optional Supabase Storage fallback
	SupabaseURL        string
	SupabaseServiceKey string
	SupabaseBucket     string
}

// Load reads .env / .env.local (without overwriting process env vars) and loads Config.
func Load() (Config, error) {
	loadDotEnvIfUnset(".env")
	loadDotEnvIfUnset(".env.local")

	appEnv := getEnvOrDefault("APP_ENV", "development")
	cfg := Config{
		Port:                getEnvOrDefault("PORT", "8080"),
		AppEnv:              appEnv,
		AutoMigrate:         getEnvBool("AUTO_MIGRATE", true),
		AllowDemoReset:      getEnvBool("ALLOW_DEMO_RESET", appEnv != "production"),
		DatabaseURL:         strings.TrimSpace(os.Getenv("DATABASE_URL")),
		DatabaseURLUnpooled: strings.TrimSpace(os.Getenv("DATABASE_URL_UNPOOLED")),
		AuthSecret:          strings.TrimSpace(os.Getenv("AUTH_SECRET")),
		CookieSecure:        getEnvBool("COOKIE_SECURE", false),
		AWSEndpointURLS3:    strings.TrimRight(strings.TrimSpace(os.Getenv("AWS_ENDPOINT_URL_S3")), "/"),
		AWSRegion:           getEnvOrDefault("AWS_REGION", "us-east-1"),
		AWSAccessKeyID:      strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID")),
		AWSSecretAccessKey:  strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY")),
		S3Bucket:            getEnvOrDefault("S3_BUCKET", "uploads"),
		SupabaseURL:         strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/"),
		SupabaseServiceKey:  strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_KEY")),
		SupabaseBucket:      getEnvOrDefault("SUPABASE_BUCKET", "po-pdfs"),
	}

	if cfg.AppEnv == "production" && cfg.AuthSecret == "" {
		return Config{}, fmt.Errorf("AUTH_SECRET is required when APP_ENV=production")
	}

	return cfg, nil
}

// MigrationDatabaseURL prefers DATABASE_URL_UNPOOLED (direct connection) over pooled DATABASE_URL per Neon best practices.
func (c Config) MigrationDatabaseURL() string {
	if c.DatabaseURLUnpooled != "" {
		return c.DatabaseURLUnpooled
	}
	return c.DatabaseURL
}

// IsS3Configured returns true when Neon Object Storage (S3) credentials and endpoint are present.
func (c Config) IsS3Configured() bool {
	return c.AWSEndpointURLS3 != "" && c.AWSAccessKeyID != "" && c.AWSSecretAccessKey != "" && c.S3Bucket != ""
}

func loadDotEnvIfUnset(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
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
