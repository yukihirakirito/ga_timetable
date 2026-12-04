// Command admin is the timetable admin web server. run is the only place where the pieces are
// wired together.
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
	"github.com/yukihirakirito/ga_timetable/admin/internal/semesters"
	"github.com/yukihirakirito/ga_timetable/admin/internal/snapshot"
	"github.com/yukihirakirito/ga_timetable/admin/internal/timetable"
	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(log); err != nil {
		log.Error("exit", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Ctrl+C or SIGTERM cancels ctx, and the server then shuts down without cutting off requests.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	log.Info("connected to postgres")

	renderer, err := web.NewRenderer()
	if err != nil {
		return err
	}
	static, err := web.Static()
	if err != nil {
		return err
	}

	// Load both contracts at startup, so a broken schema stops the server rather than the first
	// attempt to create a run.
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
	semesters.NewHandler(semesters.NewService(queries), renderer, log).Routes(mux)
	// The data check page uses the same validator as run creation, so it cannot report clean
	// data that creating a run would then reject.
	catalog.NewHandler(queries, catalog.NewChecker(queries, validator, renderer, log), renderer, log).Routes(mux)
	timetable.NewHandler(timetable.NewService(queries), renderer, log).Routes(mux)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           web.Chain(mux, web.Recover(log), web.Logger(log)),
		ReadHeaderTimeout: 10 * time.Second,
		// No WriteTimeout: the run progress stream stays open for minutes.
		IdleTimeout: 60 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
