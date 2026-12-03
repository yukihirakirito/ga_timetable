// Package testdb dựng database riêng cho test Go.
//
// Dùng `timetable_gotest`, tạo lại mỗi lần chạy, nạp migration + bộ dữ liệu small - giống hệt cách
// test Python dùng `timetable_test`, để không đụng vào database `timetable` đang xem trong Navicat.
// Không kết nối được PostgreSQL thì test tự bỏ qua thay vì báo đỏ.
package testdb

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yukihirakirito/ga_timetable/admin/internal/config"
	"github.com/yukihirakirito/ga_timetable/admin/internal/db"
)

const Name = "timetable_gotest"

// Setup tạo lại database test và trả về DSN của nó.
func Setup(t *testing.T) string {
	t.Helper()
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatalf("không tìm được gốc repo: %v", err)
	}
	env := config.Dotenv(root)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, config.DatabaseURL(env, ""))
	if err != nil {
		t.Skipf("không kết nối được PostgreSQL (docker compose up -d db): %v", err)
	}
	// DROP/CREATE DATABASE không chạy được trong transaction, nên dùng Exec thẳng.
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+Name+" WITH (FORCE)"); err != nil {
		t.Fatalf("không xoá được %s: %v", Name, err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+Name); err != nil {
		t.Fatalf("không tạo được %s: %v", Name, err)
	}
	_ = admin.Close(ctx)

	url := config.DatabaseURL(env, Name)
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("không kết nối được %s: %v", Name, err)
	}
	defer func() { _ = conn.Close(ctx) }()

	migrations, err := filepath.Glob(filepath.Join(root, "db", "migrations", "*.up.sql"))
	if err != nil || len(migrations) == 0 {
		t.Fatalf("không thấy file migration: %v", err)
	}
	sort.Strings(migrations)
	for _, f := range append(migrations, filepath.Join(root, "db", "seeds", "small.sql")) {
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
	return url
}

// Pool dựng database test rồi mở sẵn pool, tự đóng khi test kết thúc.
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := Setup(t)
	pool, err := db.Open(context.Background(), url)
	if err != nil {
		t.Fatalf("mở pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
