package config

import "os"

type Config struct {
	Port      string
	DBURL     string
	Env       string
	JWTSecret string
}

func Load() Config {
	return Config{
		Port:      get("PORT", "8080"),
		DBURL:     get("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/jira_mvp?sslmode=disable"),
		Env:       get("APP_ENV", "local"),
		JWTSecret: get("JWT_SECRET", "dev-secret-change-me"),
	}
}

func get(k, fallback string) string {
	v := os.Getenv(k)
	if v == "" {
		return fallback
	}
	return v
}
