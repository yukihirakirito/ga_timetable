package dashboard

import (
	"strconv"
	"time"
)

// Cột nullable trong DB được sqlc trả về dưới dạng con trỏ; đổi sang chuỗi hiển thị ở đây
// để template không phải xử lý nil.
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

func derefTime(v *time.Time) time.Time {
	if v == nil {
		return time.Time{}
	}
	return *v
}
