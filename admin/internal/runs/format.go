package runs

import (
	"fmt"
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

// duration is finished - started for a finished run and now - started for a running one.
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

// generationsOf reads ga.generations from params; it sets the length of the chart's x axis.
func generationsOf(values map[string]string) int {
	n, err := strconv.Atoi(values["ga.generations"])
	if err != nil {
		return 0
	}
	return n
}
