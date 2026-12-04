// Chương trình web quản trị: nơi duy nhất nối các thành phần lại với nhau.
//
// Tương đương Laravel: bootstrap/app.php + các Service Provider + routes/web.php gộp làm một,
// nhưng không có container tự động giải phụ thuộc - mọi thứ được tạo và truyền tay theo đúng
// thứ tự, nên đọc hàm run() là thấy hết chương trình phụ thuộc vào những gì.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/yukihirakirito/ga_timetable/admin/internal/catalog"
	"github.com/yukihirakirito/ga_timetable/admin/internal/config"
	"github.com/yukihirakirito/ga_timetable/admin/internal/dashboard"
	"github.com/yukihirakirito/ga_timetable/admin/internal/db"
	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
	"github.com/yukihirakirito/ga_timetable/admin/internal/runs"
	"github.com/yukihirakirito/ga_timetable/admin/internal/snapshot"
	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(log); err != nil {
		log.Error("dừng vì lỗi", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Ctrl+C / SIGTERM huỷ ctx -> server tắt êm, không cắt ngang request đang chạy.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	log.Info("đã kết nối PostgreSQL")

	renderer, err := web.NewRenderer()
	if err != nil {
		return err
	}
	static, err := web.Static()
	if err != nil {
		return err
	}

	// Hai hợp đồng JSON ở contracts/ được nạp một lần lúc khởi động: file hỏng thì chương trình
	// chết ngay thay vì để người dùng bấm "tạo run" mới phát hiện.
	validator, err := snapshot.NewValidator(snapshot.SchemaPath(cfg.RepoRoot))
	if err != nil {
		return err
	}
	paramsSchema, err := runs.NewParamsSchema(runs.ParamsSchemaPath(cfg.RepoRoot))
	if err != nil {
		return err
	}

	queries := store.New(pool)

	mux := http.NewServeMux()
	mux.Handle("GET /static/", static)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(c); err != nil {
			http.Error(w, "db: "+err.Error(), http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})
	dashboard.NewHandler(dashboard.NewService(queries), renderer).Routes(mux)
	runs.NewHandler(runs.NewService(queries, paramsSchema, validator), renderer, log).Routes(mux)
	// Trang kiểm tra dữ liệu dùng lại đúng validator của việc tạo run, nên không có chuyện nó
	// báo sạch mà tạo run lại bị từ chối.
	catalog.NewHandler(queries, catalog.NewChecker(queries, validator, renderer, log), renderer, log).Routes(mux)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           web.Chain(mux, web.Recover(log), web.Logger(log)),
		ReadHeaderTimeout: 10 * time.Second,
		// Không đặt WriteTimeout: mốc G3 có SSE đẩy tiến độ GA kéo dài hàng phút.
		IdleTimeout: 60 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("web quản trị đang chạy", "addr", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		log.Info("nhận tín hiệu dừng, đang tắt")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
