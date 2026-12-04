package dashboard

import (
	"strconv"
	"time"
)

// sqlc returns nullable columns as pointers. These helpers turn them into display strings so
// templates never deal with nil.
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
