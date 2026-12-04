package runs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

const (
	// The worker writes a row per generation; polling once a second looks smooth and stays cheap.
	progressInterval = time.Second
	// Close the stream after a while so a forgotten tab does not hold a goroutine and a database
	// connection forever. EventSource reconnects by itself and resumes from the last generation.
	progressMaxAge = 30 * time.Minute
)

// sseMessage carries numbers and preformatted strings, not HTML: the live part of the page is a
// chart, so it uses a plain EventSource rather than the htmx SSE extension (docs/decisions.md §8).
type sseMessage struct {
	Progress
	StatusClass string `json:"status_class"`
}

// progress streams a run's progress as server-sent events, polling the run state and new
// generations every second (no LISTEN/NOTIFY). A finished run gets one event and the stream
// closes, so pages of old runs load their convergence curve the same way.
func (h *Handler) progress(w http.ResponseWriter, r *http.Request) {
	id, ok := h.runID(w, r)
	if !ok {
		return
	}
	// from is the last generation the client has, so a reload does not resend the whole curve.
	after := int32(-1)
	if v := r.URL.Query().Get("from"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			http.Error(w, "tham số from phải là số", http.StatusBadRequest)
			return
		}
		after = int32(n)
	}

	flusher, canFlush := w.(http.Flusher)
	if !canFlush {
		http.Error(w, "kết nối này không đẩy được dữ liệu dần", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // keep reverse proxies from buffering
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 2000\n\n") // reconnect 2 seconds after a drop
	flusher.Flush()

	ticker := time.NewTicker(progressInterval)
	defer ticker.Stop()
	deadline := time.After(progressMaxAge)

	for {
		p, err := h.service.ProgressAfter(r.Context(), id, after)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return // the user left the page
			}
			if errors.Is(err, ErrNotFound) {
				sendEvent(w, flusher, "gone", map[string]string{"message": "run không còn tồn tại"})
				return
			}
			h.log.Error("read run progress", "run_id", id, "err", err)
			sendEvent(w, flusher, "fail", map[string]string{"message": err.Error()})
			return
		}
		after = p.Last

		if !sendEvent(w, flusher, "progress", sseMessage{Progress: p, StatusClass: web.StatusClass(p.Status)}) {
			return
		}
		if p.Done {
			return // the client closes after done = true
		}

		select {
		case <-r.Context().Done():
			return
		case <-deadline:
			return
		case <-ticker.C:
		}
	}
}

// sendEvent writes one event and reports whether the connection is still alive. The JSON is a
// single line, so it fits in one data: field.
func sendEvent(w http.ResponseWriter, flusher http.Flusher, event string, payload any) bool {
	data, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data); err != nil {
		return false
	}
	flusher.Flush()
	return true
}
