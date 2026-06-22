package config

import (
	"log"
	"os"
)

type Config struct {
	DatabaseURL        string
	SmileAPIKey        string
	SmileAPISecret     string
	SmileWebhookSecret string
	SmilePartnerID     string
	Port               string
}

func Load() Config {
	cfg := Config{
		DatabaseURL:        getEnv("DATABASE_URL", ""),
		SmileAPIKey:        getEnv("SMILE_API_KEY", ""),
		SmileAPISecret:     getEnv("SMILE_API_SECRET", ""),
		SmileWebhookSecret: getEnv("SMILE_WEBHOOK_SECRET", ""),
		SmilePartnerID:     getEnv("SMILE_PARTNER_ID", ""),
		Port:               getEnv("PORT", "8080"),
	}

	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	return cfg
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
