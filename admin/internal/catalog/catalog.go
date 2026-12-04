// Package catalog edits the reference data: departments, majors, subjects, rooms, lecturers,
// classes, students and credit rules. It also has four relation screens (subjects a lecturer can
// teach, lecturer time slots, curriculum, extra enrollments) and a data check page.
//
// The flat tables all have the same shape (list, form, delete) and differ only in columns and
// field types, so each one is described as data, a Resource, and a single handler serves them
// all. Tables that do not fit get their own pages instead of bending the Resource type; the
// relation screens in relations.go are those.
package catalog

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Kind is the input type of a form field.
type Kind string

const (
	KindText   Kind = "text"
	KindInt    Kind = "int"
	KindSelect Kind = "select"
)

// Field is a form field. Name equals the database column, so constraint errors translated by
// internal/dberr land on the right field.
type Field struct {
	Name     string
	Label    string
	Kind     Kind
	Required bool
	Min      string // KindInt only
	Max      string
	Hint     string
	Options  string // KindSelect only: which option list to load (see optionsFor)
	// FixedOnCreate fields can be set on create but not edited, as for credit_rules.credits:
	// changing a natural key means a new row, not an UPDATE.
	FixedOnCreate bool
}

// Column is a column of the list table.
type Column struct {
	Title string
	Num   bool // right-aligned, tabular digits
}

// Cell is a list table cell with its CSS classes already chosen.
type Cell struct {
	Text  string
	Class string
}

// Row is a list table row. ID goes into the URL: /catalog/<slug>/<id>/edit.
type Row struct {
	ID    string
	Cells []Cell
}

// Related links the edit page to a relation screen. {id} in Path is replaced by the row ID.
type Related struct {
	Label string
	Path  string
	Note  string
}

// ListQuery holds the list page parameters. Search and Page apply only to Paged resources.
type ListQuery struct {
	Search  string
	Page    int // 1-based
	PerPage int
}

// Page is one page of list results.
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

// Resource describes one catalog table.
type Resource struct {
	Slug    string // URL segment: /catalog/<slug>
	Title   string // singular, as in "Thêm <title>"
	Plural  string // list page heading
	Note    string // one sentence under the heading
	Columns []Column
	Fields  []Field
	Related []Related

	// ReadOnly resources cannot be edited. Room types are: code depends on their codes.
	ReadOnly bool
	// Paged resources get search and pagination. Only students need it (2 477 rows in large).
	Paged bool
	// DeleteNote warns that deleting a row cascades to other tables without any error. Deletes
	// the database blocks need no note, since internal/dberr explains them.
	DeleteNote string

	// These wrap the sqlc queries. They are funcs rather than an interface because every table
	// has its own sqlc parameter types; see resources.go.
	List   func(ctx context.Context, q ListQuery) (Page, error)
	Get    func(ctx context.Context, id string) (Values, error)
	Create func(ctx context.Context, v Values) (string, error)
	Update func(ctx context.Context, id string, v Values) error
	Remove func(ctx context.Context, id string) error
}

// FieldByName returns the field with the given name.
func (r *Resource) FieldByName(name string) (Field, bool) {
	for _, f := range r.Fields {
		if f.Name == name {
			return f, true
		}
	}
	return Field{}, false
}

// Values is a record as strings, the way forms send and display it. Each resource converts them to
// real types with a Parser.
type Values map[string]string

func (v Values) Get(name string) string { return strings.TrimSpace(v[name]) }

// Set stores value as a string; nil becomes "".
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

// InvalidInput reports input the user can fix. The handler detects it with errors.As and answers
// 422 with the form and the user's input, instead of 500.
type InvalidInput struct {
	Errors      []string
	FieldErrors map[string]string
}

func (e *InvalidInput) Error() string {
	if len(e.Errors) > 0 {
		return "invalid input: " + strings.Join(e.Errors, "; ")
	}
	parts := make([]string, 0, len(e.FieldErrors))
	for name, msg := range e.FieldErrors {
		parts = append(parts, name+": "+msg)
	}
	return "invalid input: " + strings.Join(parts, "; ")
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

// Parser converts Values to real types and collects every field error, so the user sees all
// problems at once rather than one per submit.
type Parser struct {
	res *Resource
	v   Values
	bad InvalidInput
}

func NewParser(res *Resource, v Values) *Parser { return &Parser{res: res, v: v} }

// Text returns a text field, recording an error if a required one is empty.
func (p *Parser) Text(name string) string {
	s := p.v.Get(name)
	if s == "" && p.required(name) {
		p.bad.add(name, "Chưa nhập "+strings.ToLower(p.label(name)))
	}
	return s
}

// Int returns a number field. An empty optional field is 0.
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

// Err returns the collected errors as an *InvalidInput, or nil.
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

// Txt is a plain text cell.
func Txt(s string) Cell { return Cell{Text: s, Class: "text-slate-600"} }

// Key is a code cell, darker so the first column is easy to scan.
func Key(s string) Cell { return Cell{Text: s, Class: "font-medium text-slate-900"} }

// Num is a right-aligned number cell.
func Num(v any) Cell {
	return Cell{Text: fmt.Sprint(v), Class: "text-right tabular-nums text-slate-600"}
}

// Muted is a faded cell for empty or unimportant values.
func Muted(s string) Cell { return Cell{Text: s, Class: "text-slate-400"} }

// NumOrDash shows 0 as a dash to reduce noise in the list.
func NumOrDash(n int32) Cell {
	if n == 0 {
		return Cell{Text: "—", Class: "text-right text-slate-300"}
	}
	return Num(n)
}

// parseID parses a numeric URL id. Room types are the exception; their key is a string.
func parseID(id string) (int32, error) {
	n, err := strconv.Atoi(id)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid id %q", id)
	}
	return int32(n), nil
}

// affected turns zero affected rows into ErrNotFound, so an UPDATE or DELETE of a row someone
// else just deleted gives 404 rather than success.
func affected(n int64, err error) error {
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
