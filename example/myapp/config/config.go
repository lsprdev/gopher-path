// Package config loads application configuration from environment variables.
package config

import "os"

// Config holds all runtime configuration for the example app.
type Config struct {
	Port        string
	JWTSecret   string
	DatabaseDSN string
	Debug       bool
}

// Load reads from environment variables and falls back to safe defaults.
// For production: set JWT_SECRET to a long random string via your secrets manager.
func Load() *Config {
	return &Config{
		Port:        getenv("PORT", "8080"),
		JWTSecret:   getenv("JWT_SECRET", "dev-secret-change-in-production"),
		DatabaseDSN: getenv("DATABASE_DSN", "file:app.db?cache=shared&_fk=true"),
		Debug:       getenv("DEBUG", "false") == "true",
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
