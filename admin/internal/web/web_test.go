package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakePage struct {
	Title     string
	Nav       string
	DBOnline  bool
	Error     string
	Cards     []struct{ Label, Value string }
	Semesters []struct{}
	Runs      []struct{}
}

func TestRendererGhepTrangVaoLayout(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	w := httptest.NewRecorder()
	r.Render(w, http.StatusOK, "dashboard.html", fakePage{Title: "Tổng quan", Nav: "home", DBOnline: true})

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, muốn 200", w.Code)
	}
	body := w.Body.String()
	for _, want := range []string{"<!DOCTYPE html>", "Tổng quan", "/static/vendor/htmx.min.js", "PostgreSQL"} {
		if !strings.Contains(body, want) {
			t.Errorf("HTML thiếu %q", want)
		}
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q", ct)
	}
}

func TestRendererBaoLoiKhiKhongCoTrang(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	w := httptest.NewRecorder()
	r.Render(w, http.StatusOK, "khong-ton-tai.html", nil)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, muốn 500", w.Code)
	}
}

func TestStaticPhucVuFileNhungTrongBinary(t *testing.T) {
	h, err := Static()
	if err != nil {
		t.Fatalf("Static: %v", err)
	}
	for _, path := range []string{"/static/css/app.css", "/static/vendor/htmx.min.js", "/static/vendor/chart.umd.min.js"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Errorf("%s: status = %d, muốn 200", path, w.Code)
		}
		if w.Body.Len() == 0 {
			t.Errorf("%s: nội dung rỗng", path)
		}
	}
}

func TestLoggerGhiLaiStatus(t *testing.T) {
	var sb strings.Builder
	log := slog.New(slog.NewTextHandler(&sb, nil))
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}), Logger(log))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/abc", nil))

	if w.Code != http.StatusTeapot {
		t.Fatalf("status = %d", w.Code)
	}
	if out := sb.String(); !strings.Contains(out, "status=418") || !strings.Contains(out, "path=/abc") {
		t.Errorf("log thiếu thông tin: %s", out)
	}
}

func TestRecoverDoiPanicThanh500(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("hỏng")
	}), Recover(log))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil)) // không được làm sập test

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, muốn 500", w.Code)
	}
}

func TestChainChayDungThuTu(t *testing.T) {
	var order []string
	mark := func(name string) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(w, r)
			})
		}
	}
	h := Chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		order = append(order, "handler")
	}), mark("A"), mark("B"))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if got := strings.Join(order, ","); got != "A,B,handler" {
		t.Errorf("thứ tự = %s, muốn A,B,handler", got)
	}
}

func TestStatusClassTheoTrangThai(t *testing.T) {
	cases := map[string]string{
		"DONE": "emerald", "RUNNING": "sky", "PENDING": "slate", "CANCELLED": "amber", "FAILED": "rose",
	}
	for status, want := range cases {
		if got := StatusClass(status); !strings.Contains(got, want) {
			t.Errorf("%s -> %q, muốn chứa %q", status, got, want)
		}
	}
}
