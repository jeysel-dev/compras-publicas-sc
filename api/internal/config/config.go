package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Settings reúne as configurações de runtime da API Go, preservando 100%
// das variáveis de ambiente da API FastAPI (api/app/config.py).
type Settings struct {
	PostgresHost     string
	PostgresPort     int
	PostgresDB       string
	PostgresUser     string
	PostgresPassword string
	CacheTTL         time.Duration
	Port             string
	StaticDir        string
}

// Load carrega configurações das variáveis de ambiente com defaults seguros.
func Load() Settings {
	port := 5432
	if v := strings.TrimSpace(os.Getenv("POSTGRES_PORT")); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			port = parsed
		}
	}

	ttlSeconds := 300.0
	if v := strings.TrimSpace(os.Getenv("CACHE_TTL_SECONDS")); v != "" {
		if parsed, err := strconv.ParseFloat(v, 64); err == nil {
			ttlSeconds = parsed
		}
	}

	httpPort := strings.TrimSpace(os.Getenv("PORT"))
	if httpPort == "" {
		httpPort = "8000"
	}

	return Settings{
		PostgresHost:     envOrDefault("POSTGRES_HOST", "localhost"),
		PostgresPort:     port,
		PostgresDB:       envOrDefault("POSTGRES_DB", "compras_publicas"),
		PostgresUser:     envOrDefault("POSTGRES_USER", "cp_user"),
		PostgresPassword: os.Getenv("POSTGRES_PASSWORD"),
		CacheTTL:         time.Duration(ttlSeconds * float64(time.Second)),
		Port:             httpPort,
		StaticDir:        strings.TrimSpace(os.Getenv("STATIC_DIR")),
	}
}

// DSN constrói a URL de conexão PostgreSQL escapando credenciais.
func (s Settings) DSN() string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(s.PostgresUser, s.PostgresPassword),
		Host:   fmt.Sprintf("%s:%d", s.PostgresHost, s.PostgresPort),
		Path:   s.PostgresDB,
	}
	return u.String()
}

func envOrDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
