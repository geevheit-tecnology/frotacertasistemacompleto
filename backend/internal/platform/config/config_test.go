package config

import (
	"strings"
	"testing"
)

func TestConfig(t *testing.T) {
	for _, tt := range []struct {
		name  string
		env   map[string]string
		valid bool
	}{
		{"defaults", map[string]string{"DATABASE_URL": "postgres://localhost/fleet"}, true},
		{"custom", map[string]string{"DATABASE_URL": "postgresql://localhost/fleet", "HTTP_ADDR": "0.0.0.0:8081", "LOG_LEVEL": "debug"}, true},
		{"missing_database", map[string]string{}, false},
		{"invalid_scheme", map[string]string{"DATABASE_URL": "https://localhost"}, false},
		{"invalid_address", map[string]string{"DATABASE_URL": "postgres://localhost/fleet", "HTTP_ADDR": "bad"}, false},
		{"invalid_level", map[string]string{"DATABASE_URL": "postgres://localhost/fleet", "LOG_LEVEL": "bad"}, false},
		{"secret_redacted", map[string]string{"DATABASE_URL": "postgres://user:secret%ZZ@host/fleet"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, err := load(func(k string) string {
				if k == "JWT_SECRET" {
					return strings.Repeat("k", 32)
				}
				return tt.env[k]
			})
			if (err == nil) != tt.valid {
				t.Fatalf("valid=%v, error=%v", tt.valid, err)
			}
			if err != nil && strings.Contains(err.Error(), "secret") {
				t.Fatal("secret leaked")
			}
			if tt.name == "defaults" && c.HTTPAddr != "127.0.0.1:8080" {
				t.Fatal(c.HTTPAddr)
			}
		})
	}
}

func TestJWTSecretRequired(t *testing.T) {
	for _, secret := range []string{"", "too-short", strings.Repeat("s", 32)} {
		_, err := load(func(key string) string {
			switch key {
			case "JWT_SECRET":
				return secret
			case "DATABASE_URL":
				return "postgres://localhost/fleet"
			}
			return ""
		})
		if (err == nil) != (len(secret) >= 32) {
			t.Fatal("unexpected secret validation")
		}
		if err != nil && secret != "" && strings.Contains(err.Error(), secret) {
			t.Fatal("secret leaked")
		}
	}
}
