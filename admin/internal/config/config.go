// Package config reads settings from environment variables, falling back to the .env file at the
// repo root.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config holds the settings the admin server needs at startup.
type Config struct {
	DatabaseURL string
	Addr        string // HTTP listen address, e.g. ":8080"
	RepoRoot    string
}

// RepoRoot walks up from the working directory until it finds db/migrations, so that
// `go run ./cmd/admin` and `go test` in any package agree on where the repo is.
func RepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "db", "migrations")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("repo root not found: no db/migrations above %s", dir)
		}
		dir = parent
	}
}

// Load builds the Config. Environment variables win over .env.
func Load() (Config, error) {
	root, err := RepoRoot()
	if err != nil {
		return Config{}, err
	}
	env := dotenv(filepath.Join(root, ".env"))
	get := func(key, fallback string) string {
		if v, ok := os.LookupEnv(key); ok && v != "" {
			return v
		}
		if v, ok := env[key]; ok && v != "" {
			return v
		}
		return fallback
	}

	cfg := Config{Addr: get("ADMIN_ADDR", ":8080"), RepoRoot: root}
	if url := get("DATABASE_URL", ""); url != "" {
		cfg.DatabaseURL = url
	} else {
		cfg.DatabaseURL = DatabaseURL(env, "")
	}
	return cfg, nil
}

// DatabaseURL builds a DSN from the DB_* variables. A non-empty dbname replaces DB_NAME, which is
// how tests point at their own database. The precedence matches solver/src/solver/worker.py.
func DatabaseURL(env map[string]string, dbname string) string {
	get := func(key, fallback string) string {
		if v, ok := os.LookupEnv(key); ok && v != "" {
			return v
		}
		if v, ok := env[key]; ok && v != "" {
			return v
		}
		return fallback
	}
	if dbname == "" {
		dbname = get("DB_NAME", "timetable")
	}
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		get("DB_USER", "timetable"), get("DB_PASSWORD", "timetable"),
		get("DB_HOST", "localhost"), get("DB_PORT", "5432"), dbname)
}

// Dotenv reads the .env file at root. A missing file yields an empty map, since environment
// variables alone are enough.
func Dotenv(root string) map[string]string { return dotenv(filepath.Join(root, ".env")) }

func dotenv(path string) map[string]string {
	out := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return out
}
