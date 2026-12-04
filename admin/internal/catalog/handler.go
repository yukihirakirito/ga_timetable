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

// perPage is the page size of paged resources.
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

// Routes registers the generic CRUD pages and the relation screens. ServeMux prefers the more
// specific pattern, so "/catalog/check" wins over "/catalog/{res}".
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
	h.log.Error("render catalog page", "template", tmpl, "err", err)
	h.renderer.Render(w, http.StatusInternalServerError, tmpl, vm)
}

func (h *Handler) index(w http.ResponseWriter, r *http.Request) {
	vm := indexVM{pageVM: page("Danh mục"), Resources: h.resources}
	h.renderer.Render(w, http.StatusOK, "catalog.html", vm)
}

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
	// A search can leave fewer pages; show the last one rather than an empty table.
	if res.Paged && q.Page > p.Pages() {
		q.Page = p.Pages()
		if p, err = res.List(r.Context(), q); err != nil {
			vm.DBOnline, vm.Error = false, err.Error()
			h.fail(w, "catalog_list.html", vm, err)
			return
		}
	}
	vm.Page = p

	// Search and pagination through htmx replace only the table.
	if web.IsHTMX(r) {
		h.renderer.RenderPartial(w, http.StatusOK, "catalog_list.html", "table", vm)
		return
	}
	h.renderer.Render(w, http.StatusOK, "catalog_list.html", vm)
}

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
		h.log.Info("row created", "resource", res.Slug, "id", newID)
		// 303, so refreshing the list does not submit the form again.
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
		h.log.Info("row updated", "resource", res.Slug, "id", id)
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
		h.log.Info("row deleted", "resource", res.Slug, "id", id)
		http.Redirect(w, r, "/catalog/"+res.Slug, http.StatusSeeOther)
		return
	case errors.Is(err, ErrNotFound):
		http.NotFound(w, r)
		return
	}

	// A delete blocked by a foreign key is routine, so show the list with the translated reason
	// rather than a 500 page.
	msg := dberr.Delete(err)
	if msg == nil {
		vm := listVM{pageVM: page(res.Plural), Resource: res}
		vm.Error = err.Error()
		h.fail(w, "catalog_list.html", vm, err)
		return
	}

	h.log.Info("delete blocked", "resource", res.Slug, "id", id, "reason", msg.Text)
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

// renderFormError shows the form again with the user's input and field errors. System errors
// (lost connection, bad SQL) still give 500.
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

// userError merges the two kinds of user errors, Parser errors and constraint violations
// translated by internal/dberr. It returns nil for system errors.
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
	// Attach the message to its field if the form has one, otherwise show it at the top.
	if _, ok := res.FieldByName(msg.Field); ok && msg.Field != "" {
		out.add(msg.Field, msg.Text)
	} else {
		out.add("", msg.Text)
	}
	return out
}

// relatedFor fills {id} in the relation screen paths.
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
