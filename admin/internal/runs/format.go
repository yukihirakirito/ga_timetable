package runs

import (
	"fmt"
	"strconv"
	"time"
)

// Cột nullable trong DB được sqlc trả về dưới dạng con trỏ; đổi sang chuỗi hiển thị ở đây để
// template không phải xử lý nil (giống internal/dashboard).

func formatFloat(v *float64) string {
	if v == nil {
		return "—"
	}
	return strconv.FormatFloat(*v, 'f', 1, 64)
}

func formatInt(v *int32) string {
	if v == nil {
		return "—"
	}
	return strconv.Itoa(int(*v))
}

func deref(v *time.Time) time.Time {
	if v == nil {
		return time.Time{}
	}
	return *v
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// duration là thời gian run đã chạy: đã xong thì finished - started, đang chạy thì now - started.
func duration(status string, started, finished *time.Time, now time.Time) string {
	if started == nil {
		return "—"
	}
	end := now
	if finished != nil {
		end = *finished
	} else if status != "RUNNING" {
		return "—"
	}
	d := end.Sub(*started)
	if d < 0 {
		return "—"
	}
	return humanDuration(d)
}

func humanDuration(d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	if s < 60 {
		return fmt.Sprintf("%d s", s)
	}
	return fmt.Sprintf("%d phút %d s", s/60, s%60)
}

// generationsOf đọc ga.generations trong params để biết trục x của biểu đồ dài bao nhiêu.
func generationsOf(values map[string]string) int {
	n, err := strconv.Atoi(values["ga.generations"])
	if err != nil {
		return 0
	}
	return n
}
