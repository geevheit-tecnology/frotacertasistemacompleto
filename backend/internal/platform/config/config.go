package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
)

type Config struct {
	HTTPAddr, DatabaseURL, JWTSecret string
	LogLevel                         slog.Level
}

func Load() (Config, error) { return load(os.Getenv) }

func load(env func(string) string) (Config, error) {
	c := Config{HTTPAddr: env("HTTP_ADDR"), DatabaseURL: env("DATABASE_URL"), JWTSecret: env("JWT_SECRET")}
	if c.HTTPAddr == "" {
		c.HTTPAddr = "127.0.0.1:8080"
	}
	if _, _, err := net.SplitHostPort(c.HTTPAddr); err != nil {
		return c, fmt.Errorf("HTTP_ADDR deve conter host:porta")
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL é obrigatória")
	}
	u, err := url.Parse(c.DatabaseURL)
	if err != nil || u.Hostname() == "" || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return c, fmt.Errorf("DATABASE_URL deve ser uma URL PostgreSQL válida")
	}
	if level := env("LOG_LEVEL"); level != "" {
		if err := c.LogLevel.UnmarshalText([]byte(level)); err != nil {
			return c, fmt.Errorf("LOG_LEVEL inválido")
		}
	}
	if len(c.JWTSecret) < 32 {
		return c, fmt.Errorf("JWT_SECRET deve conter pelo menos 32 bytes aleatórios")
	}
	return c, nil
}
