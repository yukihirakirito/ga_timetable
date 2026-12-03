package web

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"
)

// Middleware là một lớp bọc quanh handler, đúng vai trò middleware trong Laravel
// (app/Http/Middleware + Kernel.php). Khác ở chỗ không có "kernel" đăng ký toàn cục:
// thứ tự các lớp được ghép tay bằng Chain trong cmd/admin/main.go.
type Middleware func(http.Handler) http.Handler

// Chain bọc h theo thứ tự ngược, nên Chain(h, A, B) chạy A trước rồi tới B.
func Chain(h http.Handler, mw ...Middleware) http.Handler {
	for i := len(mw) - 1; i >= 0; i-- {
		h = mw[i](h)
	}
	return h
}

// statusWriter nhớ lại status code đã ghi, vì http.ResponseWriter không cho đọc lại.
type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += n
	return n, err
}

// Flush để SSE (mốc G3) đẩy được từng sự kiện ra ngay.
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func Logger(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w}
			next.ServeHTTP(sw, r)
			if sw.status == 0 {
				sw.status = http.StatusOK
			}
			log.Info("request",
				"method", r.Method, "path", r.URL.Path, "status", sw.status,
				"bytes", sw.bytes, "ms", time.Since(start).Milliseconds())
		})
	}
}

// Recover chặn panic của một request để không kéo sập cả tiến trình (Go không tự cô lập như PHP-FPM).
func Recover(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if v := recover(); v != nil {
					log.Error("panic", "path", r.URL.Path, "value", v, "stack", string(debug.Stack()))
					http.Error(w, "Lỗi máy chủ", http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
