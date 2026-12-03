// Package testdb dựng database riêng cho test Go.
//
// Tạo lại mỗi lần chạy từ db/migrations + một bộ seed, giống cách test Python dùng `timetable_test`,
// để không đụng vào database `timetable` đang xem trong Navicat.
// Không kết nối được PostgreSQL thì test tự bỏ qua thay vì báo đỏ.
//
// Tên database là `timetable_gotest_<tên package gọi>`: `go test ./...` chạy các package song song,
// dùng chung một database thì package này xoá database khi package kia đang dùng dở.
package testdb

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yukihirakirito/ga_timetable/admin/internal/config"
	"github.com/yukihirakirito/ga_timetable/admin/internal/db"
)

const Prefix = "timetable_gotest"

// Bộ dữ liệu mẫu trong db/seeds (do tools/datagen sinh ra, không sửa tay).
const (
	SeedSmall = "small.sql"
	SeedLarge = "large.sql"
)

var (
	mu    sync.Mutex
	ready = map[string]string{} // "database|seed" -> DSN, để một package chỉ dựng một lần
)

// Setup tạo lại database test và trả về DSN. Gọi nhiều lần trong cùng một package với cùng bộ seed
// thì chỉ dựng lần đầu.
func Setup(t *testing.T, seed string) string {
	t.Helper()
	return setup(t, seed, dbName(2))
}

// Pool dựng database test rồi mở sẵn pool, tự đóng khi test kết thúc.
func Pool(t *testing.T, seed string) *pgxpool.Pool {
	t.Helper()
	url := setup(t, seed, dbName(2))
	pool, err := db.Open(context.Background(), url)
	if err != nil {
		t.Fatalf("mở pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// dbName lấy tên thư mục của package gọi tới (dashboard, snapshot...) làm hậu tố.
func dbName(skip int) string {
	_, file, _, ok := runtime.Caller(skip)
	if !ok {
		return Prefix
	}
	return Prefix + "_" + filepath.Base(filepath.Dir(file))
}

func setup(t *testing.T, seed, name string) string {
	t.Helper()
	mu.Lock()
	defer mu.Unlock()
	if url, ok := ready[name+"|"+seed]; ok {
		return url
	}

	root, err := config.RepoRoot()
	if err != nil {
		t.Fatalf("không tìm được gốc repo: %v", err)
	}
	env := config.Dotenv(root)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	admin, err := pgx.Connect(ctx, config.DatabaseURL(env, ""))
	if err != nil {
		t.Skipf("không kết nối được PostgreSQL (docker compose up -d db): %v", err)
	}
	// DROP/CREATE DATABASE không chạy được trong transaction nên dùng Exec thẳng.
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
		t.Fatalf("không xoá được %s: %v", name, err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("không tạo được %s: %v", name, err)
	}
	_ = admin.Close(ctx)

	url := config.DatabaseURL(env, name)
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("không kết nối được %s: %v", name, err)
	}
	defer func() { _ = conn.Close(ctx) }()

	migrations, err := filepath.Glob(filepath.Join(root, "db", "migrations", "*.up.sql"))
	if err != nil || len(migrations) == 0 {
		t.Fatalf("không thấy file migration: %v", err)
	}
	sort.Strings(migrations)
	for _, f := range append(migrations, filepath.Join(root, "db", "seeds", seed)) {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("đọc %s: %v", f, err)
		}
		// PgConn().Exec chạy được nhiều câu lệnh trong một chuỗi (giao thức đơn giản);
		// Conn.Exec của pgx dùng extended protocol nên chỉ nhận một câu.
		if _, err := conn.PgConn().Exec(ctx, string(data)).ReadAll(); err != nil {
			t.Fatalf("chạy %s: %v", filepath.Base(f), err)
		}
	}

	ready[name+"|"+seed] = url
	return url
}
