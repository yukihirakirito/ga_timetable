package catalog

import (
	"strings"
	"testing"
)

// Tests of the parts that need no database: form parsing and pagination.

func TestParserCollectsAllFieldErrors(t *testing.T) {
	res := &Resource{Fields: []Field{
		{Name: "code", Label: "Mã phòng", Kind: KindText, Required: true},
		{Name: "capacity", Label: "Sức chứa", Kind: KindInt, Required: true},
	}}

	p := NewParser(res, Values{"code": "  ", "capacity": "nhiều"})
	p.Text("code")
	p.Int("capacity")

	err := p.Err()
	if err == nil {
		t.Fatal("want an error")
	}
	bad, ok := err.(*InvalidInput)
	if !ok {
		t.Fatalf("error type %T, want *InvalidInput", err)
	}
	// Both errors at once, not one per submit.
	if len(bad.FieldErrors) != 2 {
		t.Fatalf("field errors = %v, want 2", bad.FieldErrors)
	}
	// The label is lowercased to read naturally: "Chưa nhập mã phòng".
	if !strings.Contains(strings.ToLower(bad.FieldErrors["code"]), "mã phòng") {
		t.Errorf("code error %q does not mention the label", bad.FieldErrors["code"])
	}
	if bad.FieldErrors["capacity"] != "Phải là số nguyên" {
		t.Errorf("capacity error = %q", bad.FieldErrors["capacity"])
	}
}

func TestParserTrimsAndAllowsEmptyOptional(t *testing.T) {
	res := &Resource{Fields: []Field{
		{Name: "code", Label: "Mã", Kind: KindText, Required: true},
		{Name: "note", Label: "Ghi chú", Kind: KindText},
		{Name: "n", Label: "Số", Kind: KindInt},
	}}

	p := NewParser(res, Values{"code": "  A101  ", "note": "", "n": ""})
	if got := p.Text("code"); got != "A101" {
		t.Errorf("Text = %q, want it trimmed", got)
	}
	if got := p.Text("note"); got != "" {
		t.Errorf("empty optional text = %q, want \"\"", got)
	}
	if got := p.Int("n"); got != 0 {
		t.Errorf("empty optional number = %d, want 0", got)
	}
	if err := p.Err(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPageCount(t *testing.T) {
	cases := []struct {
		name                 string
		total, page, perPage int
		pages, from, to      int
		hasPrev, hasNext     bool
	}{
		{name: "trang đầu", total: 120, page: 1, perPage: 50, pages: 3, from: 1, to: 50, hasNext: true},
		{name: "trang giữa", total: 120, page: 2, perPage: 50, pages: 3, from: 51, to: 100, hasPrev: true, hasNext: true},
		{name: "trang cuối lẻ", total: 120, page: 3, perPage: 50, pages: 3, from: 101, to: 120, hasPrev: true},
		{name: "vừa đúng một trang", total: 50, page: 1, perPage: 50, pages: 1, from: 1, to: 50},
		{name: "không có dòng nào", total: 0, page: 1, perPage: 50, pages: 1, from: 0, to: 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := Page{Total: c.total, Page: c.page, PerPage: c.perPage}
			if p.Pages() != c.pages {
				t.Errorf("Pages = %d, want %d", p.Pages(), c.pages)
			}
			if p.From() != c.from || p.To() != c.to {
				t.Errorf("From..To = %d..%d, want %d..%d", p.From(), p.To(), c.from, c.to)
			}
			if p.HasPrev() != c.hasPrev || p.HasNext() != c.hasNext {
				t.Errorf("HasPrev/HasNext = %v/%v, want %v/%v", p.HasPrev(), p.HasNext(), c.hasPrev, c.hasNext)
			}
		})
	}
}

// An empty unpaged list has PerPage 0, and Pages must still be 1 rather than divide by zero.
func TestUnpaginatedResourceHasOnePage(t *testing.T) {
	for _, n := range []int{0, 1, 7} {
		rows := make([]Row, n)
		p := all(rows)
		if p.Pages() != 1 {
			t.Errorf("%d rows: Pages = %d, want 1", n, p.Pages())
		}
		if p.Total != n {
			t.Errorf("%d rows: Total = %d", n, p.Total)
		}
	}
}

func TestRelationPathSubstitutesID(t *testing.T) {
	res := &Resource{Related: []Related{
		{Label: "Môn dạy được", Path: "/catalog/lecturers/{id}/subjects"},
		{Label: "Khung giờ", Path: "/catalog/lecturers/{id}/slots"},
	}}
	got := relatedFor(res, "42")
	if len(got) != 2 {
		t.Fatalf("got %d links, want 2", len(got))
	}
	if got[0].Path != "/catalog/lecturers/42/subjects" {
		t.Errorf("Path = %q", got[0].Path)
	}
	if got[1].Path != "/catalog/lecturers/42/slots" {
		t.Errorf("Path = %q", got[1].Path)
	}
	// relatedFor must work on a copy.
	if res.Related[0].Path != "/catalog/lecturers/{id}/subjects" {
		t.Errorf("original path changed to %q", res.Related[0].Path)
	}
}

func TestResourcesAreComplete(t *testing.T) {
	// The handler relies on these invariants; breaking one fails at run time, not compile time.
	for _, res := range Resources(nil) {
		t.Run(res.Slug, func(t *testing.T) {
			if res.Title == "" || res.Plural == "" {
				t.Error("no Title or Plural")
			}
			if res.List == nil {
				t.Error("no List")
			}
			if len(res.Columns) == 0 {
				t.Error("no Columns")
			}
			if res.ReadOnly {
				if res.Create != nil || res.Update != nil || res.Remove != nil || len(res.Fields) > 0 {
					t.Error("read-only resource has Create, Update, Remove or Fields")
				}
				return
			}
			if res.Get == nil || res.Create == nil || res.Update == nil || res.Remove == nil {
				t.Error("missing Get, Create, Update or Remove")
			}
			if len(res.Fields) == 0 {
				t.Error("no Fields")
			}
			for _, f := range res.Fields {
				if f.Label == "" {
					t.Errorf("field %q has no label", f.Name)
				}
				if f.Kind == KindSelect && f.Options == "" {
					t.Errorf("select field %q names no option list", f.Name)
				}
				if f.Kind != KindSelect && f.Options != "" {
					t.Errorf("non-select field %q sets Options", f.Name)
				}
			}
			// The integration test checks columns against List output; here, only titles.
			for i, c := range res.Columns {
				if c.Title == "" {
					t.Errorf("column %d has no title", i)
				}
			}
		})
	}
}
