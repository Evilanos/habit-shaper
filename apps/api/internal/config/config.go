// Package config reads the process environment once, at boot, and fails fast
// with every problem listed rather than the first one found.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port        int
	DatabaseURL string
	JWTSecret   string
	JWTTTL      time.Duration
	SeedDemo    bool
	// Production enables the stricter checks below, such as refusing the
	// development JWT secret.
	Production bool
	// AllowedOrigins is only needed when the SPA is served from a different
	// origin than the API (e.g. `vite dev` without its proxy). Empty disables CORS.
	AllowedOrigins []string

	// VAPID keys sign Web Push messages. When both are empty the API generates
	// a pair on first boot and keeps it in the database, so subscriptions
	// survive restarts without any configuration.
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	// VAPIDSubject identifies the sender to push services: "mailto:" or "https:".
	VAPIDSubject string
	// RemindersEnabled runs the reminder scheduler in this process. With
	// several API replicas it is safe to leave on everywhere (deliveries are
	// claimed atomically), but one is enough.
	RemindersEnabled bool
}

const devSecret = "dev-only-secret-change-me"

func Load() (Config, error) {
	var problems []string
	get := func(key, fallback string) string {
		if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		return fallback
	}

	cfg := Config{
		DatabaseURL: get("DATABASE_URL", "postgres://habit:habitpassword@localhost:5432/habit_shaper?sslmode=disable"),
		JWTSecret:   get("JWT_SECRET", devSecret),
		Production:  get("APP_ENV", "development") == "production",
	}

	port, err := strconv.Atoi(get("PORT", "8080"))
	if err != nil || port < 1 || port > 65535 {
		problems = append(problems, "PORT must be a number between 1 and 65535")
	}
	cfg.Port = port

	ttl, err := time.ParseDuration(get("JWT_TTL", "168h"))
	if err != nil || ttl < time.Minute {
		problems = append(problems, "JWT_TTL must be a duration of at least 1m, e.g. 168h")
	}
	cfg.JWTTTL = ttl

	seed := strings.ToLower(get("SEED_DEMO_DATA", "false"))
	cfg.SeedDemo = seed == "true" || seed == "1"

	if origins := get("CORS_ALLOWED_ORIGINS", ""); origins != "" {
		for _, o := range strings.Split(origins, ",") {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, strings.TrimSpace(o))
		}
	}

	cfg.VAPIDPublicKey = get("VAPID_PUBLIC_KEY", "")
	cfg.VAPIDPrivateKey = get("VAPID_PRIVATE_KEY", "")
	if (cfg.VAPIDPublicKey == "") != (cfg.VAPIDPrivateKey == "") {
		problems = append(problems, "VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY must be set together, or both left empty")
	}
	cfg.VAPIDSubject = get("VAPID_SUBJECT", "mailto:reminders@habitshaper.app")
	if !strings.HasPrefix(cfg.VAPIDSubject, "mailto:") && !strings.HasPrefix(cfg.VAPIDSubject, "https://") {
		problems = append(problems, "VAPID_SUBJECT must start with mailto: or https://")
	}
	reminders := strings.ToLower(get("REMINDERS_ENABLED", "true"))
	cfg.RemindersEnabled = reminders == "true" || reminders == "1"

	if len(cfg.JWTSecret) < 16 {
		problems = append(problems, "JWT_SECRET must be at least 16 characters")
	}
	if cfg.Production && cfg.JWTSecret == devSecret {
		problems = append(problems, "JWT_SECRET must be changed when APP_ENV=production")
	}

	if len(problems) > 0 {
		return Config{}, fmt.Errorf("invalid configuration:\n  - %w", errors.New(strings.Join(problems, "\n  - ")))
	}
	return cfg, nil
}
