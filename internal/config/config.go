package config

import (
	"errors"
	"os"
)

type Config struct {
	Port      string
	DBURL     string
	JWTSecret string
}

// Load reads the configuration from the environment. Secrets have no default:
// starting with a publicly known JWT secret would let anyone forge tokens.
func Load() (*Config, error) {
	cfg := &Config{
		Port:      os.Getenv("PORT"),
		DBURL:     os.Getenv("DB_URL"),
		JWTSecret: os.Getenv("JWT_SECRET"),
	}

	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	if cfg.DBURL == "" {
		return nil, errors.New("DB_URL is required")
	}
	if cfg.JWTSecret == "" {
		return nil, errors.New("JWT_SECRET is required")
	}

	return cfg, nil
}
