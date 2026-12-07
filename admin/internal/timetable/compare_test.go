package timetable_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yukihirakirito/ga_timetable/admin/internal/timetable"
)

func spans(c timetable.Compare) []string {
	var out []string
	for _, f := range c.Free {
		out = append(out, fmt.Sprintf("%d:%d-%d", f.Day.Weekday, f.From, f.To))
	}
	return out
}

// seedTimetable's template week: x1 Mon 1-3 (l1, r1), x2 Mon 3-5 (l2, r2), y1 Wed 7-9 (l1, r1).
func TestCompare(t *testing.T) {
	pool, svc, _ := setup(t)
	w, run := seedTimetable(t, pool)
	ctx := context.Background()
	class := func(id int32) timetable.Entity { return timetable.Entity{Kind: "class", ID: id} }
	lecturer := func(id int32) timetable.Entity { return timetable.Entity{Kind: "lecturer", ID: id} }

	// Class X (Mon 1-5, its own clash at 3) and lecturer l1 (Mon 1-3 with x1, Wed 7-9).
	c, err := svc.Compare(ctx, run, timetable.CompareQuery{Entities: []timetable.Entity{class(w.classX), lecturer(w.l1)}})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Items) != 2 || c.Items[0].Row.Red != 1 || c.Items[1].Row.Red != 0 {
		t.Fatalf("items %+v; want X with one red period, l1 clean", c.Items)
	}
	want := "[1:6-6 1:7-12 2:1-6 2:7-12 3:1-6 3:10-12 4:1-6 4:7-12 5:1-6 5:7-12 6:1-6 6:7-12]"
	if got := fmt.Sprint(spans(c)); got != want {
		t.Errorf("free spans %s, want %s", got, want)
	}
	if mon := c.Common[0]; mon[0].From != 1 || mon[0].To != 3 || mon[0].Busy != 2 || mon[1].Busy != 1 {
		t.Errorf("Monday %+v: x1 makes both busy at 1-3, then X alone at 4-5", mon)
	}

	// Week 1: Wednesday is a holiday, so it is never free.
	c, err = svc.Compare(ctx, run, timetable.CompareQuery{Week: 1, Entities: []timetable.Entity{class(w.classY)}})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range c.Free {
		if f.Day.Weekday == 3 {
			t.Errorf("free on the holiday: %+v", f)
		}
	}

	// Student T (y1 and the extra x1), duplicates, unknown entities, more than four.
	c, err = svc.Compare(ctx, run, timetable.CompareQuery{AddKind: "room", Entities: []timetable.Entity{
		{Kind: "student", Code: w.codeT}, class(w.classY), class(w.classY), {Kind: "student", Code: "NO-SUCH"},
		lecturer(w.l1), lecturer(w.l2),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Items) != 4 || c.Dropped != 1 || c.Items[0].Row.Sessions != 2 || c.Items[2].Missing == "" {
		t.Errorf("items %d, dropped %d, T sessions %d, unknown %q; want 4, 1, 2, a message",
			len(c.Items), c.Dropped, c.Items[0].Row.Sessions, c.Items[2].Missing)
	}
	if len(c.Common) == 0 || c.Common[2][1].Total != 3 {
		t.Errorf("the common row should count the three entities found")
	}
	if len(c.AddOptions) < 2 {
		t.Errorf("room picker has %d options", len(c.AddOptions))
	}

	if c, err := svc.Compare(ctx, run, timetable.CompareQuery{}); err != nil || len(c.Items) != 0 || c.Common != nil {
		t.Errorf("empty compare: %d items, err %v", len(c.Items), err)
	}
}

func TestComparePageRendersHTML(t *testing.T) {
	pool, _, mux := setup(t)
	w, run := seedTimetable(t, pool)
	base := fmt.Sprintf("/runs/%d/compare", run)

	cases := []struct {
		path string
		code int
		want []string
	}{
		{fmt.Sprintf("%s?e=class:%d&e=lecturer:%d", base, w.classX, w.l1), http.StatusOK, []string{
			"Giờ cùng rảnh", "tiết 6–6 <span", "2/2", "bg-rose-500", "Cùng rảnh",
			`title="Bỏ khỏi so sánh"`, "· tiết 1–3",
		}},
		{base, http.StatusOK, []string{"chưa có đối tượng nào", "Thêm 2–4"}},
		// Pressing "add" with nothing picked sends an empty e: the page shows again.
		{fmt.Sprintf("%s?e=class:%d&e=&student=", base, w.classX), http.StatusOK, []string{"Lớp " + w.codeX}},
		{fmt.Sprintf("%s?add=student&student=%s", base, w.codeT), http.StatusOK, []string{"Sinh viên " + w.codeT, `name="student"`}},
		{fmt.Sprintf("%s?e=class:%d&e=class:%d&e=lecturer:%d&e=lecturer:%d&e=room:%d", base, w.classX, w.classY, w.l1, w.l2, w.r1),
			http.StatusOK, []string{"đã bỏ 1 đối tượng", "Đã đủ 4"}},
		{base + "?e=class:abc", http.StatusBadRequest, nil},
		{base + "?e=subject:1", http.StatusBadRequest, nil},
		{base + "?add=subject", http.StatusBadRequest, nil},
		{base + "?week=99", http.StatusBadRequest, nil},
		{"/runs/999999/compare", http.StatusNotFound, nil},
		// The overview and grid lead here.
		{fmt.Sprintf("/runs/%d/overview", run), http.StatusOK, []string{
			`form="compare"`, fmt.Sprintf(`value="class:%d"`, w.classX), fmt.Sprintf(`action="/runs/%d/compare"`, run),
		}},
		{fmt.Sprintf("/runs/%d/timetable?kind=lecturer&id=%d", run, w.l1), http.StatusOK, []string{
			fmt.Sprintf("/runs/%d/compare?e=lecturer:%d", run, w.l1),
		}},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
			if rec.Code != c.code {
				t.Fatalf("status = %d, want %d", rec.Code, c.code)
			}
			body := rec.Body.String()
			for _, want := range c.want {
				if !strings.Contains(body, want) {
					t.Errorf("page is missing %q", want)
				}
			}
			if strings.Contains(body, "ZgotmplZ") {
				t.Error("html/template rejected a value in the page")
			}
		})
	}
}
