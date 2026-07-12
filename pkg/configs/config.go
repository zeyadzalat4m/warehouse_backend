package configs

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv                string
	AppName               string
	HTTPPort              string
	MongoURI              string
	MongoDatabase         string
	JWTAccessSecret       string
	JWTRefreshSecret      string
	JWTAccessTTL          time.Duration
	JWTRefreshTTL         time.Duration
	BcryptCost            int
	CORSAllowedOrigins    []string
	RequestBodyLimitBytes int64
	RateLimitPerMinute    int
}

func Load() (Config, error) {
	_ = godotenv.Load()
	cfg := Config{
		AppEnv:                env("APP_ENV", "development"),
		AppName:               env("APP_NAME", "manufacturing-erp"),
		HTTPPort:              env("HTTP_PORT", "8080"),
		MongoURI:              env("MONGO_URI", "mongodb://localhost:27017"),
		MongoDatabase:         env("MONGO_DATABASE", "manufacturing_erp"),
		JWTAccessSecret:       env("JWT_ACCESS_SECRET", "change-me-access-secret"),
		JWTRefreshSecret:      env("JWT_REFRESH_SECRET", "change-me-refresh-secret"),
		JWTAccessTTL:          time.Duration(envInt("JWT_ACCESS_TTL_MINUTES", 15)) * time.Minute,
		JWTRefreshTTL:         time.Duration(envInt("JWT_REFRESH_TTL_HOURS", 720)) * time.Hour,
		BcryptCost:            envInt("BCRYPT_COST", 12),
		CORSAllowedOrigins:    splitCSV(env("CORS_ALLOWED_ORIGINS", "http://localhost:3000")),
		RequestBodyLimitBytes: int64(envInt("REQUEST_BODY_LIMIT_BYTES", 1048576)),
		RateLimitPerMinute:    envInt("RATE_LIMIT_PER_MINUTE", 120),
	}
	return cfg, nil
}

func (c Config) LogLevel() slog.Level {
	if strings.EqualFold(c.AppEnv, "production") {
		return slog.LevelInfo
	}
	return slog.LevelDebug
}

func env(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func envInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
