package catalog

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/yukihirakirito/ga_timetable/admin/internal/dberr"
	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

// perPage: số dòng mỗi trang của danh mục có phân trang (chỉ sinh viên).
const perPage = 50

type Handler struct {
	store     Store
	resources []*Resource
	bySlug    map[string]*Resource
	relations *relations
	check     *checker
	renderer  *web.Renderer
	log       *slog.Logger
}

func NewHandler(s Store, check *checker, r *web.Renderer, log *slog.Logger) *Handler {
	list := Resources(s)
	bySlug := make(map[string]*Resource, len(list))
	for _, res := range list {
		bySlug[res.Slug] = res
	}
	return &Handler{
		store:     s,
		resources: list,
		bySlug:    bySlug,
		relations: &relations{store: s, renderer: r, log: log},
		check:     check,
		renderer:  r,
		log:       log,
	}
}

// Routes đăng ký cả CRUD chung lẫn các màn hình quan hệ.
//
// Mẫu đường dẫn của net/http chọn mẫu cụ thể hơn, nên "/catalog/check" thắng "/catalog/{res}",
// và "/catalog/lecturers/{id}/subjects" thắng "/catalog/{res}/{id}/edit" (khác đoạn cuối nên
// hai mẫu này không tranh nhau).
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /catalog", h.index)
	mux.HandleFunc("GET /catalog/check", h.check.page)
	mux.HandleFunc("GET /catalog/{res}", h.list)
	mux.HandleFunc("GET /catalog/{res}/new", h.newForm)
	mux.HandleFunc("POST /catalog/{res}", h.create)
	mux.HandleFunc("GET /catalog/{res}/{id}/edit", h.editForm)
	mux.HandleFunc("POST /catalog/{res}/{id}", h.update)
	mux.HandleFunc("POST /catalog/{res}/{id}/delete", h.remove)
	h.relations.routes(mux)
}

// --- view model ----------------------------------------------------------------

type pageVM struct {
	Title    string
	Nav      string
	DBOnline bool
	Error    string
}

func page(title string) pageVM {
	return pageVM{Title: title, Nav: "catalog", DBOnline: true}
}

type indexVM struct {
	pageVM
	Resources []*Resource
}

type listVM struct {
	pageVM
	Resource *Resource
	Page     Page
	Search   string
}

type formVM struct {
	pageVM
	Resource *Resource
	ID       string
	Editing  bool
	Fields   []FormField
	Related  []Related
	Errors   []string
	Action   string
}

func (h *Handler) fail(w http.ResponseWriter, tmpl string, vm any, err error) {
	h.log.Error("lỗi trang danh mục", "template", tmpl, "err", err)
	h.renderer.Render(w, http.StatusInternalServerError, tmpl, vm)
}

// --- trang chỉ mục -------------------------------------------------------------

func (h *Handler) index(w http.ResponseWriter, r *http.Request) {
	vm := indexVM{pageVM: page("Danh mục"), Resources: h.resources}
	h.renderer.Render(w, http.StatusOK, "catalog.html", vm)
}

// --- danh sách -----------------------------------------------------------------

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	res, ok := h.resource(w, r)
	if !ok {
		return
	}

	q := ListQuery{Page: 1, PerPage: perPage}
	if res.Paged {
		q.Search = r.URL.Query().Get("q")
		if n, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && n > 1 {
			q.Page = n
		}
	}

	vm := listVM{pageVM: page(res.Plural), Resource: res, Search: q.Search}
	p, err := res.List(r.Context(), q)
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "catalog_list.html", vm, err)
		return
	}
	// Tìm kiếm xong còn ít dòng hơn: lùi về trang cuối thay vì hiện bảng rỗng.
	if res.Paged && q.Page > p.Pages() {
		q.Page = p.Pages()
		if p, err = res.List(r.Context(), q); err != nil {
			vm.DBOnline, vm.Error = false, err.Error()
			h.fail(w, "catalog_list.html", vm, err)
			return
		}
	}
	vm.Page = p

	// htmx: ô tìm kiếm và nút phân trang chỉ thay phần bảng, không nạp lại cả trang.
	if web.IsHTMX(r) {
		h.renderer.RenderPartial(w, http.StatusOK, "catalog_list.html", "table", vm)
		return
	}
	h.renderer.Render(w, http.StatusOK, "catalog_list.html", vm)
}

// --- thêm ----------------------------------------------------------------------

func (h *Handler) newForm(w http.ResponseWriter, r *http.Request) {
	res, ok := h.resource(w, r)
	if !ok {
		return
	}
	if res.ReadOnly {
		http.Error(w, "danh mục này chỉ xem", http.StatusMethodNotAllowed)
		return
	}

	vm := formVM{
		pageVM:   page("Thêm " + res.Title),
		Resource: res,
		Action:   "/catalog/" + res.Slug,
	}
	fields, err := buildForm(r.Context(), h.store, res, Values{}, nil, false)
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "catalog_form.html", vm, err)
		return
	}
	vm.Fields = fields
	h.renderer.Render(w, http.StatusOK, "catalog_form.html", vm)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	res, ok := h.resource(w, r)
	if !ok {
		return
	}
	if res.ReadOnly {
		http.Error(w, "danh mục này chỉ xem", http.StatusMethodNotAllowed)
		return
	}
	values, ok := h.formValues(w, r)
	if !ok {
		return
	}

	newID, err := res.Create(r.Context(), values)
	if err == nil {
		h.log.Info("đã thêm dòng danh mục", "resource", res.Slug, "id", newID)
		// 303 để F5 ở trang danh sách không thêm lần nữa.
		http.Redirect(w, r, "/catalog/"+res.Slug, http.StatusSeeOther)
		return
	}

	vm := formVM{
		pageVM:   page("Thêm " + res.Title),
		Resource: res,
		Action:   "/catalog/" + res.Slug,
	}
	h.renderFormError(w, r, vm, res, values, err, false)
}

// --- sửa -----------------------------------------------------------------------

func (h *Handler) editForm(w http.ResponseWriter, r *http.Request) {
	res, ok := h.resource(w, r)
	if !ok {
		return
	}
	if res.ReadOnly {
		http.Error(w, "danh mục này chỉ xem", http.StatusMethodNotAllowed)
		return
	}
	id := r.PathValue("id")

	values, err := res.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		vm := formVM{pageVM: page("Sửa " + res.Title), Resource: res, ID: id, Editing: true}
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "catalog_form.html", vm, err)
		return
	}

	vm := formVM{
		pageVM:   page("Sửa " + res.Title),
		Resource: res,
		ID:       id,
		Editing:  true,
		Action:   "/catalog/" + res.Slug + "/" + url.PathEscape(id),
		Related:  relatedFor(res, id),
	}
	fields, err := buildForm(r.Context(), h.store, res, values, nil, true)
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "catalog_form.html", vm, err)
		return
	}
	vm.Fields = fields
	h.renderer.Render(w, http.StatusOK, "catalog_form.html", vm)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	res, ok := h.resource(w, r)
	if !ok {
		return
	}
	if res.ReadOnly {
		http.Error(w, "danh mục này chỉ xem", http.StatusMethodNotAllowed)
		return
	}
	id := r.PathValue("id")
	values, ok := h.formValues(w, r)
	if !ok {
		return
	}

	err := res.Update(r.Context(), id, values)
	switch {
	case err == nil:
		h.log.Info("đã sửa dòng danh mục", "resource", res.Slug, "id", id)
		http.Redirect(w, r, "/catalog/"+res.Slug, http.StatusSeeOther)
		return
	case errors.Is(err, ErrNotFound):
		http.NotFound(w, r)
		return
	}

	vm := formVM{
		pageVM:   page("Sửa " + res.Title),
		Resource: res,
		ID:       id,
		Editing:  true,
		Action:   "/catalog/" + res.Slug + "/" + url.PathEscape(id),
		Related:  relatedFor(res, id),
	}
	h.renderFormError(w, r, vm, res, values, err, true)
}

// --- xoá -----------------------------------------------------------------------

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	res, ok := h.resource(w, r)
	if !ok {
		return
	}
	if res.ReadOnly {
		http.Error(w, "danh mục này chỉ xem", http.StatusMethodNotAllowed)
		return
	}
	id := r.PathValue("id")

	err := res.Remove(r.Context(), id)
	switch {
	case err == nil:
		h.log.Info("đã xoá dòng danh mục", "resource", res.Slug, "id", id)
		http.Redirect(w, r, "/catalog/"+res.Slug, http.StatusSeeOther)
		return
	case errors.Is(err, ErrNotFound):
		http.NotFound(w, r)
		return
	}

	// Xoá bị khoá ngoại chặn là chuyện thường (còn dữ liệu khác tham chiếu tới), nên trả về
	// trang danh sách kèm thông báo đã dịch chứ không phải trang lỗi 500.
	msg := dberr.Delete(err)
	if msg == nil {
		vm := listVM{pageVM: page(res.Plural), Resource: res}
		vm.Error = err.Error()
		h.fail(w, "catalog_list.html", vm, err)
		return
	}

	h.log.Info("từ chối xoá dòng danh mục", "resource", res.Slug, "id", id, "lý do", msg.Text)
	vm := listVM{pageVM: page(res.Plural), Resource: res}
	vm.Error = msg.Text
	p, listErr := res.List(r.Context(), ListQuery{Page: 1, PerPage: perPage})
	if listErr != nil {
		vm.DBOnline = false
		h.fail(w, "catalog_list.html", vm, listErr)
		return
	}
	vm.Page = p
	h.renderer.Render(w, http.StatusConflict, "catalog_list.html", vm)
}

// --- dùng chung ----------------------------------------------------------------

func (h *Handler) resource(w http.ResponseWriter, r *http.Request) (*Resource, bool) {
	res, ok := h.bySlug[r.PathValue("res")]
	if !ok {
		http.NotFound(w, r)
		return nil, false
	}
	return res, true
}

func (h *Handler) formValues(w http.ResponseWriter, r *http.Request) (Values, bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "không đọc được form", http.StatusBadRequest)
		return nil, false
	}
	v := make(Values, len(r.PostForm))
	for k, vals := range r.PostForm {
		if len(vals) > 0 {
			v[k] = vals[0]
		}
	}
	return v, true
}

// renderFormError trả lại form kèm đúng thứ vừa nhập và lỗi gắn vào từng ô. Lỗi không phải của
// người dùng (mất kết nối, SQL sai...) thì vẫn là 500.
func (h *Handler) renderFormError(w http.ResponseWriter, r *http.Request, vm formVM, res *Resource, values Values, err error, editing bool) {
	bad := userError(res, err)
	if bad == nil {
		fields, ferr := buildForm(r.Context(), h.store, res, values, nil, editing)
		if ferr == nil {
			vm.Fields = fields
		}
		vm.Error = err.Error()
		h.fail(w, "catalog_form.html", vm, err)
		return
	}

	fields, ferr := buildForm(r.Context(), h.store, res, values, bad.FieldErrors, editing)
	if ferr != nil {
		vm.DBOnline, vm.Error = false, ferr.Error()
		h.fail(w, "catalog_form.html", vm, ferr)
		return
	}
	vm.Fields = fields
	vm.Errors = bad.Errors
	h.renderer.Render(w, http.StatusUnprocessableEntity, "catalog_form.html", vm)
}

// userError gom hai nguồn lỗi người dùng về một dạng: lỗi tự kiểm (Parser) và lỗi ràng buộc do
// PostgreSQL trả về (internal/dberr dịch). Trả nil nếu đây là lỗi hệ thống.
func userError(res *Resource, err error) *InvalidInput {
	var bad *InvalidInput
	if errors.As(err, &bad) {
		return bad
	}
	msg := dberr.Save(err)
	if msg == nil {
		return nil
	}
	out := &InvalidInput{}
	// Thông báo có tên cột và form có ô đó thì gắn vào ô; không thì hiện ở đầu trang.
	if _, ok := res.FieldByName(msg.Field); ok && msg.Field != "" {
		out.add(msg.Field, msg.Text)
	} else {
		out.add("", msg.Text)
	}
	return out
}

// relatedFor thay {id} trong đường dẫn màn hình quan hệ.
func relatedFor(res *Resource, id string) []Related {
	if len(res.Related) == 0 {
		return nil
	}
	out := make([]Related, 0, len(res.Related))
	for _, rel := range res.Related {
		rel.Path = replaceID(rel.Path, id)
		out = append(out, rel)
	}
	return out
}

func replaceID(path, id string) string {
	const token = "{id}"
	for i := 0; i+len(token) <= len(path); i++ {
		if path[i:i+len(token)] == token {
			return path[:i] + url.PathEscape(id) + path[i+len(token):]
		}
	}
	return path
}
