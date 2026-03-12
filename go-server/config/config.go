package config

import (
	"log"
	"os"
	"strings"
)

// Config holds all application configuration loaded from environment variables.
type Config struct {
	MongoURI        string
	DBName          string
	JWTSecret       string
	PythonServerURL string
	Port            string
	AppEnv          string
	GinMode         string
	TrustedProxies  []string
}

// Load reads environment variables and returns a Config.
// It will fatal-log if any required variable is missing.
func Load() *Config {
	cfg := &Config{
		MongoURI:        getEnv("MONGO_URI", "mongodb://localhost:27017"),
		DBName:          getEnv("DB_NAME", "fedlearn"),
		JWTSecret:       getEnv("JWT_SECRET", ""),
		PythonServerURL: getEnv("PYTHON_SERVER_URL", "http://localhost:8000"),
		Port:            getEnv("PORT", "8080"),
		AppEnv:          getEnv("APP_ENV", "development"),
		GinMode:         getEnv("GIN_MODE", ""),
		TrustedProxies:  parseCSV(getEnv("TRUSTED_PROXIES", "127.0.0.1,::1")),
	}

	if cfg.GinMode == "" {
		if strings.EqualFold(cfg.AppEnv, "production") {
			cfg.GinMode = "release"
		} else {
			cfg.GinMode = "debug"
		}
	}

	if cfg.JWTSecret == "" {
		log.Fatal("JWT_SECRET environment variable is required")
	}

	return cfg
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func parseCSV(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
