package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AppName               string
	AppPort               string
	GinMode               string
	JWTSecret             string
	JWTExpiryMinutes      int
	WebhookTypeformSecret string
	WebhookPublicBaseURL  string
	DBHost                string
	DBPort                string
	DBUser                string
	DBPass                string
	DBName                string
	DBSSLMode             string
}

func envOrDefault(key, fallback string) string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	return v
}

func envIntOrDefault(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return parsed
}

func loadConfig() Config {
	return Config{
		AppName:               envOrDefault("APP_NAME", "api-wellous"),
		AppPort:               envOrDefault("APP_PORT", "8080"),
		GinMode:               envOrDefault("GIN_MODE", "debug"),
		JWTSecret:             envOrDefault("JWT_SECRET", "wellous-change-this-secret"),
		JWTExpiryMinutes:      envIntOrDefault("JWT_EXPIRY_MINUTES", 1440),
		WebhookTypeformSecret: envOrDefault("WEBHOOK_TYPEFORM_SECRET", ""),
		WebhookPublicBaseURL:  strings.TrimRight(envOrDefault("WEBHOOK_PUBLIC_BASE_URL", "http://api-wellous.lokal.test"), "/"),
		DBHost:                envOrDefault("DB_HOST", "postgres"),
		DBPort:                envOrDefault("DB_PORT", "5432"),
		DBUser:                envOrDefault("DB_USER", "nuradigital"),
		DBPass:                envOrDefault("DB_PASSWORD", "nuradmin"),
		DBName:                envOrDefault("DB_NAME", "wellous"),
		DBSSLMode:             envOrDefault("DB_SSLMODE", "disable"),
	}
}

func (c Config) dsn() string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s TimeZone=Asia/Jakarta",
		c.DBHost, c.DBPort, c.DBUser, c.DBPass, c.DBName, c.DBSSLMode,
	)
}
