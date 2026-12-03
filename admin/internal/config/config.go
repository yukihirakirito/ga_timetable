// Package config đọc cấu hình từ biến môi trường, bổ sung bằng file .env ở gốc repo.
//
// Tương đương Laravel: file .env + config/*.php, nhưng không có helper env() toàn cục -
// mọi thứ nằm trong struct Config và được truyền tay xuống nơi cần dùng.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	DatabaseURL string
	Addr        string // địa chỉ HTTP, ví dụ ":8080"
	RepoRoot    string
}

// RepoRoot tìm gốc repo bằng cách đi ngược lên từ thư mục hiện tại cho tới khi thấy db/migrations.
// Nhờ vậy chạy `go run ./cmd/admin` từ admin/ hay `go test ./...` từ package con đều ra cùng kết quả.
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
			return "", fmt.Errorf("không tìm thấy gốc repo (thư mục chứa db/migrations) từ %s", dir)
		}
		dir = parent
	}
}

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

// DatabaseURL ghép DSN từ các biến DB_*; dbname khác rỗng thì thay cho DB_NAME (dùng cho database test).
// Giữ đúng thứ tự ưu tiên như solver/src/solver/worker.py: biến môi trường thắng file .env.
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

// Dotenv đọc .env ở gốc repo; thiếu file thì trả map rỗng (biến môi trường vẫn dùng được).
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
