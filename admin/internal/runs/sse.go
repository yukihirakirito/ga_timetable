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
	// Nhịp đọc run_progress. Worker ghi mỗi thế hệ, nên một giây là đủ mượt mà vẫn rẻ.
	progressInterval = time.Second
	// Đóng kết nối sau một lúc để không giữ mãi goroutine + kết nối DB nếu người dùng để tab
	// mở rồi quên; EventSource của trình duyệt tự nối lại và nhận tiếp từ thế hệ cuối.
	progressMaxAge = 30 * time.Minute
)

// sseMessage là một thông điệp gửi xuống trang tiến độ. Chỉ chứa số và chuỗi hiển thị sẵn, không
// chứa HTML: không dùng htmx SSE extension vì phần động ở đây là biểu đồ, xem docs/decisions.md §8.
type sseMessage struct {
	Progress
	StatusClass string `json:"status_class"`
}

// progress đẩy tiến độ của một run bằng Server-Sent Events: mỗi giây đọc trạng thái run và các
// thế hệ mới hơn thế hệ đã gửi (không dùng LISTEN/NOTIFY). Run đã kết thúc thì gửi một lần
// rồi đóng, nên trang xem lại lịch cũ cũng dùng đúng đường này để nạp đường hội tụ.
func (h *Handler) progress(w http.ResponseWriter, r *http.Request) {
	id, ok := h.runID(w, r)
	if !ok {
		return
	}
	// from: thế hệ client đã có, để tải lại trang không phải nhận lại cả đường hội tụ.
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
	w.Header().Set("X-Accel-Buffering", "no") // reverse proxy không gom đệm
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 2000\n\n") // đứt kết nối thì nối lại sau 2 giây
	flusher.Flush()

	ticker := time.NewTicker(progressInterval)
	defer ticker.Stop()
	deadline := time.After(progressMaxAge)

	for {
		p, err := h.service.ProgressAfter(r.Context(), id, after)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return // người dùng đã rời trang
			}
			if errors.Is(err, ErrNotFound) {
				sendEvent(w, flusher, "gone", map[string]string{"message": "run không còn tồn tại"})
				return
			}
			h.log.Error("đọc tiến độ thất bại", "run_id", id, "err", err)
			sendEvent(w, flusher, "fail", map[string]string{"message": err.Error()})
			return
		}
		after = p.Last

		if !sendEvent(w, flusher, "progress", sseMessage{Progress: p, StatusClass: web.StatusClass(p.Status)}) {
			return
		}
		if p.Done {
			return // client nhận done = true rồi tự đóng; không gửi thêm gì nữa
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

// sendEvent gửi một event SSE. JSON được nén một dòng nên không cần cắt thành nhiều dòng data:.
// Trả về false nếu kết nối đã đứt.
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
