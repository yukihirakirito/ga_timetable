package catalog

import (
	"strings"
	"testing"
)

// Test không cần DB: phần thuần logic của khung (đọc form, phân trang).

func TestParserGomLoiTungOMotLuot(t *testing.T) {
	res := &Resource{Fields: []Field{
		{Name: "code", Label: "Mã phòng", Kind: KindText, Required: true},
		{Name: "capacity", Label: "Sức chứa", Kind: KindInt, Required: true},
	}}

	p := NewParser(res, Values{"code": "  ", "capacity": "nhiều"})
	p.Text("code")
	p.Int("capacity")

	err := p.Err()
	if err == nil {
		t.Fatal("phải báo lỗi")
	}
	bad, ok := err.(*InvalidInput)
	if !ok {
		t.Fatalf("lỗi phải là *InvalidInput, nhận %T", err)
	}
	// Người dùng thấy cả hai lỗi một lượt, không phải sửa xong ô này mới hiện lỗi ô kia.
	if len(bad.FieldErrors) != 2 {
		t.Fatalf("muốn 2 lỗi, nhận %v", bad.FieldErrors)
	}
	// Nhãn được viết thường để câu đọc tự nhiên: "Chưa nhập mã phòng".
	if !strings.Contains(strings.ToLower(bad.FieldErrors["code"]), "mã phòng") {
		t.Errorf("lỗi ô code phải nhắc nhãn của ô: %q", bad.FieldErrors["code"])
	}
	if bad.FieldErrors["capacity"] != "Phải là số nguyên" {
		t.Errorf("lỗi ô capacity = %q", bad.FieldErrors["capacity"])
	}
}

func TestParserBoTrangHaiDauVaChapNhanOKhongBatBuoc(t *testing.T) {
	res := &Resource{Fields: []Field{
		{Name: "code", Label: "Mã", Kind: KindText, Required: true},
		{Name: "note", Label: "Ghi chú", Kind: KindText},
		{Name: "n", Label: "Số", Kind: KindInt},
	}}

	p := NewParser(res, Values{"code": "  A101  ", "note": "", "n": ""})
	if got := p.Text("code"); got != "A101" {
		t.Errorf("Text phải bỏ trắng hai đầu, nhận %q", got)
	}
	if got := p.Text("note"); got != "" {
		t.Errorf("ô không bắt buộc để trống phải ra rỗng, nhận %q", got)
	}
	if got := p.Int("n"); got != 0 {
		t.Errorf("ô số không bắt buộc để trống phải ra 0, nhận %d", got)
	}
	if err := p.Err(); err != nil {
		t.Fatalf("không nên có lỗi: %v", err)
	}
}

func TestPhanTrangTinhDungSoTrang(t *testing.T) {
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
				t.Errorf("Pages = %d, muốn %d", p.Pages(), c.pages)
			}
			if p.From() != c.from || p.To() != c.to {
				t.Errorf("From..To = %d..%d, muốn %d..%d", p.From(), p.To(), c.from, c.to)
			}
			if p.HasPrev() != c.hasPrev || p.HasNext() != c.hasNext {
				t.Errorf("HasPrev/HasNext = %v/%v, muốn %v/%v", p.HasPrev(), p.HasNext(), c.hasPrev, c.hasNext)
			}
		})
	}
}

// all() dùng cho danh mục không phân trang: một trang duy nhất, nhưng Pages() vẫn phải ra 1 kể cả
// khi danh sách rỗng (PerPage = 0 thì công thức chia sẽ chia cho 0).
func TestDanhMucKhongPhanTrangVanRaMotTrang(t *testing.T) {
	for _, n := range []int{0, 1, 7} {
		rows := make([]Row, n)
		p := all(rows)
		if p.Pages() != 1 {
			t.Errorf("%d dòng: Pages = %d, muốn 1", n, p.Pages())
		}
		if p.Total != n {
			t.Errorf("%d dòng: Total = %d", n, p.Total)
		}
	}
}

func TestDuongDanManHinhQuanHeThayID(t *testing.T) {
	res := &Resource{Related: []Related{
		{Label: "Môn dạy được", Path: "/catalog/lecturers/{id}/subjects"},
		{Label: "Khung giờ", Path: "/catalog/lecturers/{id}/slots"},
	}}
	got := relatedFor(res, "42")
	if len(got) != 2 {
		t.Fatalf("muốn 2 liên kết, nhận %d", len(got))
	}
	if got[0].Path != "/catalog/lecturers/42/subjects" {
		t.Errorf("Path = %q", got[0].Path)
	}
	if got[1].Path != "/catalog/lecturers/42/slots" {
		t.Errorf("Path = %q", got[1].Path)
	}
	// Mô tả gốc không bị sửa: relatedFor làm việc trên bản sao.
	if res.Related[0].Path != "/catalog/lecturers/{id}/subjects" {
		t.Errorf("mô tả gốc bị sửa: %q", res.Related[0].Path)
	}
}

func TestMoiDanhMucKhaiDuThuCanThiet(t *testing.T) {
	// Khung dựa vào mấy bất biến này; thiếu là trang lỗi lúc chạy chứ không phải lúc biên dịch.
	for _, res := range Resources(nil) {
		t.Run(res.Slug, func(t *testing.T) {
			if res.Title == "" || res.Plural == "" {
				t.Error("thiếu Title hoặc Plural")
			}
			if res.List == nil {
				t.Error("thiếu hàm List")
			}
			if len(res.Columns) == 0 {
				t.Error("thiếu danh sách cột")
			}
			if res.ReadOnly {
				// Danh mục chỉ xem thì không được có đường ghi dữ liệu.
				if res.Create != nil || res.Update != nil || res.Remove != nil || len(res.Fields) > 0 {
					t.Error("danh mục chỉ xem không được có Create/Update/Remove/Fields")
				}
				return
			}
			if res.Get == nil || res.Create == nil || res.Update == nil || res.Remove == nil {
				t.Error("thiếu một trong Get/Create/Update/Remove")
			}
			if len(res.Fields) == 0 {
				t.Error("thiếu ô nhập")
			}
			for _, f := range res.Fields {
				if f.Label == "" {
					t.Errorf("ô %q thiếu nhãn", f.Name)
				}
				if f.Kind == KindSelect && f.Options == "" {
					t.Errorf("ô chọn %q không khai bộ danh sách", f.Name)
				}
				if f.Kind != KindSelect && f.Options != "" {
					t.Errorf("ô %q không phải ô chọn mà lại khai Options", f.Name)
				}
			}
			// Số cột phải khớp số ô mà hàm List dựng ra - kiểm ở test tích hợp, ở đây chỉ chắc
			// rằng mỗi cột có tiêu đề.
			for i, c := range res.Columns {
				if c.Title == "" {
					t.Errorf("cột %d thiếu tiêu đề", i)
				}
			}
		})
	}
}
