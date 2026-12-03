// Package db mở và giữ pool kết nối PostgreSQL (pgx/v5).
//
// Tương đương Laravel: phần kết nối DB trong config/database.php + DB facade, nhưng pool là một
// giá trị cụ thể được truyền xuống store/service chứ không phải singleton toàn cục.
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Open tạo pool và kiểm tra kết nối ngay, để lỗi cấu hình lộ ra lúc khởi động chứ không phải
// ở request đầu tiên.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("DSN không hợp lệ: %w", err)
	}
	cfg.MaxConns = 10
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 10 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("không tạo được pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("không kết nối được PostgreSQL: %w", err)
	}
	return pool, nil
}
