// Package catalog là CRUD danh mục (mốc G4): khoa, ngành, môn học, phòng, giảng viên, lớp,
// sinh viên, bảng quy đổi tín chỉ, cộng bốn màn hình quan hệ (môn giảng viên dạy được, khung giờ
// bận/ưu tiên, chương trình đào tạo, học thêm) và một trang kiểm tra dữ liệu.
//
// Vì sao một package chung thay vì tám package như internal/dashboard và internal/runs: tám danh
// mục này có cùng một hình dáng (danh sách → form → xoá), chỉ khác tên cột và kiểu ô nhập. Viết
// riêng từng cái là tám bản sao của cùng một handler. Ở đây mỗi danh mục được **mô tả bằng dữ
// liệu** (Resource: danh sách cột, danh sách ô nhập, và năm hàm nhỏ bọc code sqlc), phần
// handler/danh sách/form/xác nhận xoá viết một lần cho tất cả. Gần với cách Nova hay Filament
// (Laravel) mô tả resource, nhưng tự viết và chỉ có đúng những gì bài toán cần.
//
// Giới hạn của khung: bảng nào không vừa thì cho nó trang riêng chứ không uốn khung. Bốn màn hình
// quan hệ ở relations.go là ví dụ — chúng không phải CRUD một bảng phẳng.
package catalog

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// --- mô tả một danh mục --------------------------------------------------------

// Kind là kiểu ô nhập trên form.
type Kind string

const (
	KindText   Kind = "text"
	KindInt    Kind = "int"
	KindSelect Kind = "select"
)

// Field là một ô nhập. Name trùng tên cột trong DB, nhờ vậy lỗi ràng buộc do internal/dberr dịch
// ra (có kèm tên cột) gắn được đúng vào ô.
type Field struct {
	Name     string
	Label    string
	Kind     Kind
	Required bool
	Min      string // chỉ dùng cho KindInt
	Max      string
	Hint     string
	Options  string // tên bộ danh sách chọn, chỉ dùng cho KindSelect (xem options.go)
	// FixedOnCreate: nhập được lúc tạo, không sửa được về sau. Dùng cho khoá chính nghiệp vụ
	// (credit_rules.credits) - sửa nó là xoá dòng cũ thêm dòng mới, không phải UPDATE.
	FixedOnCreate bool
}

// Column là một cột trên bảng danh sách.
type Column struct {
	Title string
	Num   bool // số: canh phải, dùng chữ số đều bề ngang
}

// Cell là một ô trên bảng danh sách, đã kèm sẵn class để template không phải tính.
type Cell struct {
	Text  string
	Class string
}

// Row là một dòng; ID là thứ đi vào URL (/catalog/<slug>/<id>/edit).
type Row struct {
	ID    string
	Cells []Cell
}

// Related là liên kết tới một màn hình quan hệ của dòng đang sửa. {id} trong Path được thay bằng
// id thật.
type Related struct {
	Label string
	Path  string
	Note  string
}

// ListQuery là tham số của trang danh sách. Chỉ danh mục có Paged = true dùng tới Search/Page.
type ListQuery struct {
	Search  string
	Page    int // đếm từ 1
	PerPage int
}

// Page là một trang kết quả.
type Page struct {
	Rows    []Row
	Total   int
	Page    int
	PerPage int
}

func (p Page) Pages() int {
	if p.PerPage <= 0 {
		return 1
	}
	n := (p.Total + p.PerPage - 1) / p.PerPage
	if n < 1 {
		return 1
	}
	return n
}

func (p Page) From() int {
	if p.Total == 0 {
		return 0
	}
	return (p.Page-1)*p.PerPage + 1
}

func (p Page) To() int {
	to := p.Page * p.PerPage
	if to > p.Total {
		return p.Total
	}
	return to
}

func (p Page) HasPrev() bool { return p.Page > 1 }
func (p Page) HasNext() bool { return p.Page < p.Pages() }
func (p Page) PrevPage() int { return p.Page - 1 }
func (p Page) NextPage() int { return p.Page + 1 }

// Resource là một danh mục.
type Resource struct {
	Slug    string // đoạn đường dẫn: /catalog/<slug>
	Title   string // số ít, dùng trong câu "Thêm <title>"
	Plural  string // tiêu đề trang danh sách
	Note    string // một câu giải thích dưới tiêu đề
	Columns []Column
	Fields  []Field
	Related []Related

	// ReadOnly: chỉ xem, không thêm/sửa/xoá (loại phòng - mã mang ngữ nghĩa, code dựa vào).
	ReadOnly bool
	// Paged: có ô tìm kiếm và phân trang (chỉ sinh viên - bộ large có 2 477 dòng).
	Paged bool
	// DeleteNote: cảnh báo trên nút xoá khi khoá ngoại là ON DELETE CASCADE, tức là xoá dòng này
	// kéo theo dữ liệu khác mà DB **không** báo lỗi. Trường hợp bị DB chặn thì không cần ghi ở
	// đây: internal/dberr đã dịch thành câu dễ hiểu.
	DeleteNote string

	// Năm hàm nối với code sqlc. Đặt ở đây (chứ không phải một interface) vì mỗi danh mục có kiểu
	// tham số riêng do sqlc sinh ra; hàm nào cũng chỉ vài dòng, xem resources.go.
	List   func(ctx context.Context, q ListQuery) (Page, error)
	Get    func(ctx context.Context, id string) (Values, error)
	Create func(ctx context.Context, v Values) (string, error)
	Update func(ctx context.Context, id string, v Values) error
	Remove func(ctx context.Context, id string) error
}

// FieldByName tìm mô tả một ô nhập.
func (r *Resource) FieldByName(name string) (Field, bool) {
	for _, f := range r.Fields {
		if f.Name == name {
			return f, true
		}
	}
	return Field{}, false
}

// --- giá trị của form ----------------------------------------------------------

// Values là dữ liệu một bản ghi ở dạng chuỗi, đúng thứ form gửi lên và form điền lại.
// Chuyển sang kiểu thật là việc của từng danh mục trong resources.go, qua Parser.
type Values map[string]string

func (v Values) Get(name string) string { return strings.TrimSpace(v[name]) }

// Set tiện cho Get của từng danh mục: nhận giá trị kiểu bất kỳ rồi đổi sang chuỗi.
func (v Values) Set(name string, value any) {
	switch t := value.(type) {
	case string:
		v[name] = t
	case nil:
		v[name] = ""
	default:
		v[name] = fmt.Sprint(t)
	}
}

// InvalidInput là lỗi do người dùng nhập sai, khác lỗi hệ thống: handler bắt bằng errors.As rồi
// trả 422 kèm form còn nguyên thứ vừa nhập thay vì 500.
//
// internal/runs có kiểu cùng tên riêng của nó: lỗi bên đó sinh từ JSON Schema của hợp đồng params,
// không liên quan tới ô nhập của danh mục.
type InvalidInput struct {
	Errors      []string
	FieldErrors map[string]string
}

func (e *InvalidInput) Error() string {
	if len(e.Errors) > 0 {
		return "dữ liệu không hợp lệ: " + strings.Join(e.Errors, "; ")
	}
	parts := make([]string, 0, len(e.FieldErrors))
	for name, msg := range e.FieldErrors {
		parts = append(parts, name+": "+msg)
	}
	return "dữ liệu không hợp lệ: " + strings.Join(parts, "; ")
}

func (e *InvalidInput) add(field, msg string) {
	if field == "" {
		e.Errors = append(e.Errors, msg)
		return
	}
	if e.FieldErrors == nil {
		e.FieldErrors = map[string]string{}
	}
	if _, seen := e.FieldErrors[field]; !seen {
		e.FieldErrors[field] = msg
	}
}

// Parser đọc Values thành kiểu thật và gom lỗi theo từng ô, để người dùng thấy hết lỗi một lượt
// thay vì sửa xong ô này mới hiện lỗi ô kia.
type Parser struct {
	res *Resource
	v   Values
	bad InvalidInput
}

func NewParser(res *Resource, v Values) *Parser { return &Parser{res: res, v: v} }

// Text đọc một ô chữ; rỗng mà Required thì báo lỗi.
func (p *Parser) Text(name string) string {
	s := p.v.Get(name)
	if s == "" && p.required(name) {
		p.bad.add(name, "Chưa nhập "+strings.ToLower(p.label(name)))
	}
	return s
}

// Int đọc một ô số. Bỏ trống mà không Required thì trả 0.
func (p *Parser) Int(name string) int {
	s := p.v.Get(name)
	if s == "" {
		if p.required(name) {
			p.bad.add(name, "Chưa nhập "+strings.ToLower(p.label(name)))
		}
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		p.bad.add(name, "Phải là số nguyên")
		return 0
	}
	return n
}

func (p *Parser) Int32(name string) int32 { return int32(p.Int(name)) }
func (p *Parser) Int16(name string) int16 { return int16(p.Int(name)) }

// Err trả về lỗi gom được, hoặc nil.
func (p *Parser) Err() error {
	if len(p.bad.Errors) == 0 && len(p.bad.FieldErrors) == 0 {
		return nil
	}
	bad := p.bad
	return &bad
}

func (p *Parser) field(name string) Field {
	if p.res == nil {
		return Field{Name: name, Label: name}
	}
	f, _ := p.res.FieldByName(name)
	return f
}

func (p *Parser) required(name string) bool { return p.field(name).Required }

func (p *Parser) label(name string) string {
	if l := p.field(name).Label; l != "" {
		return l
	}
	return name
}

// --- tiện ích dựng ô bảng ------------------------------------------------------

// Txt là ô chữ thường.
func Txt(s string) Cell { return Cell{Text: s, Class: "text-slate-600"} }

// Key là ô mã/khoá: in đậm hơn để dễ quét mắt theo cột đầu.
func Key(s string) Cell { return Cell{Text: s, Class: "font-medium text-slate-900"} }

// Num là ô số: canh phải, chữ số đều bề ngang để các dòng thẳng cột.
func Num(v any) Cell {
	return Cell{Text: fmt.Sprint(v), Class: "text-right tabular-nums text-slate-600"}
}

// Muted là ô mờ, dùng cho giá trị trống hoặc không đáng chú ý.
func Muted(s string) Cell { return Cell{Text: s, Class: "text-slate-400"} }

// NumOrDash hiện 0 thành dấu gạch: bảng danh sách đỡ nhiễu.
func NumOrDash(n int32) Cell {
	if n == 0 {
		return Cell{Text: "—", Class: "text-right text-slate-300"}
	}
	return Num(n)
}

// parseID đổi id trên URL thành số. Dùng cho mọi danh mục trừ loại phòng (khoá là chuỗi).
func parseID(id string) (int32, error) {
	n, err := strconv.Atoi(id)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("id không hợp lệ: %q", id)
	}
	return int32(n), nil
}

// affected đổi số dòng bị ảnh hưởng thành lỗi ErrNotFound khi không có dòng nào: UPDATE/DELETE
// trên một id vừa bị người khác xoá phải ra 404 chứ không phải "thành công".
func affected(n int64, err error) error {
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
