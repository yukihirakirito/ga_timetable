// Package web renders HTML pages from embedded templates and serves the static files.
package web

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"time"
)

//go:embed templates static
var files embed.FS

var funcs = template.FuncMap{
	"date": func(t time.Time) string {
		if t.IsZero() {
			return "—"
		}
		return t.Format("02/01/2006")
	},
	"datetime": func(t time.Time) string {
		if t.IsZero() {
			return "—"
		}
		return t.Format("02/01/2006 15:04")
	},
	"statusclass": StatusClass,
	"navclass":    navClass,
}

// navClass highlights the navigation item of the current page, whose item name is nav.
func navClass(nav, want string) string {
	if nav == want {
		return "block rounded-md bg-slate-900 px-3 py-2 font-medium text-white"
	}
	return "block rounded-md px-3 py-2 text-slate-700 hover:bg-slate-100"
}

// StatusClass returns the Tailwind classes for a run status badge. It lives here because both
// the dashboard and the runs pages show run statuses.
func StatusClass(status string) string {
	switch status {
	case "DONE":
		return "bg-emerald-50 text-emerald-700"
	case "RUNNING":
		return "bg-sky-50 text-sky-700"
	case "PENDING":
		return "bg-slate-100 text-slate-600"
	case "CANCELLED":
		return "bg-amber-50 text-amber-700"
	default: // FAILED
		return "bg-rose-50 text-rose-700"
	}
}

// Renderer holds one parsed template set per page.
type Renderer struct {
	pages map[string]*template.Template
}

// NewRenderer parses every page in templates/pages together with the layout and the shared
// blocks in templates/partials, so a broken template stops the server at startup instead of
// showing up when someone opens the page.
//
// Each page gets its own template set, which lets every page define its own "content" block.
// Blocks used by several pages go in templates/partials, which is loaded into every set.
func NewRenderer() (*Renderer, error) {
	paths, err := fs.Glob(files, "templates/pages/*.html")
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, errors.New("no templates in templates/pages")
	}
	shared, err := fs.Glob(files, "templates/partials/*.html")
	if err != nil {
		return nil, err
	}

	pages := make(map[string]*template.Template, len(paths))
	for _, p := range paths {
		parts := append([]string{"templates/layout.html"}, shared...)
		t, err := template.New("layout.html").Funcs(funcs).ParseFS(files, append(parts, p)...)
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", p, err)
		}
		pages[path.Base(p)] = t
	}
	return &Renderer{pages: pages}, nil
}

// Render executes the page into a buffer before writing anything, so a template error halfway
// through yields a proper error response instead of half a page with status 200.
func (r *Renderer) Render(w http.ResponseWriter, status int, page string, data any) {
	t, ok := r.pages[page]
	if !ok {
		http.Error(w, fmt.Sprintf("không có template %q", page), http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout.html", data); err != nil {
		http.Error(w, "lỗi dựng trang: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// RenderPartial executes a single {{define}} block of a page, for htmx requests that replace
// part of the page.
func (r *Renderer) RenderPartial(w http.ResponseWriter, status int, page, block string, data any) {
	t, ok := r.pages[page]
	if !ok {
		http.Error(w, fmt.Sprintf("không có template %q", page), http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, block, data); err != nil {
		http.Error(w, "lỗi dựng mảnh HTML: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// IsHTMX reports whether the request was sent by htmx.
func IsHTMX(r *http.Request) bool { return r.Header.Get("HX-Request") == "true" }

// Static serves the embedded CSS and JavaScript under /static/.
func Static() (http.Handler, error) {
	sub, err := fs.Sub(files, "static")
	if err != nil {
		return nil, err
	}
	return http.StripPrefix("/static/", http.FileServer(http.FS(sub))), nil
}
