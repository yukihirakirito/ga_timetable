package timetable

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// MaxCompared is how many entities the compare page puts side by side.
const MaxCompared = 4

// CompareKinds are the kinds that can be compared. A subject is left out: it has no free time
// of its own to find.
var CompareKinds = []KindOption{
	{"class", "Lớp"},
	{"student", "Sinh viên"},
	{"lecturer", "Giảng viên"},
	{"room", "Phòng"},
}

// Entity is one thing to compare, written "kind:id" in the URL, or "student:code".
type Entity struct {
	Kind string
	ID   int32
	Code string
}

// Token is the entity as the URL writes it.
func (e Entity) Token() string {
	if e.Kind == "student" {
		return "student:" + e.Code
	}
	return e.Kind + ":" + strconv.Itoa(int(e.ID))
}

// ParseEntity reads a "kind:id" or "student:code" token.
func ParseEntity(token string) (Entity, error) {
	kind, value, ok := strings.Cut(token, ":")
	if !ok || value == "" || !validCompareKind(kind) {
		return Entity{}, &BadQuery{fmt.Sprintf("không hiểu đối tượng %q (cần dạng loại:mã)", token)}
	}
	if kind == "student" {
		return Entity{Kind: kind, Code: value}, nil
	}
	id, err := strconv.ParseInt(value, 10, 32)
	if err != nil || id <= 0 {
		return Entity{}, &BadQuery{fmt.Sprintf("không hiểu đối tượng %q (cần dạng loại:mã)", token)}
	}
	return Entity{Kind: kind, ID: int32(id)}, nil
}

// CompareQuery says what to compare. AddKind picks the list the "add" picker shows.
type CompareQuery struct {
	Entities []Entity
	Week     int
	AddKind  string
}

// CompareItem is one compared entity and its row.
type CompareItem struct {
	Entity
	Label   string
	Missing string // why the entity has no row, e.g. an unknown student code
	Row     OverviewRow
}

// CommonSegment is a run of periods of one day with the same number of busy entities.
type CommonSegment struct {
	From, To int
	Busy     int // entities with at least one session, whatever the number of sessions
	Total    int
	Holiday  bool
}

func (s CommonSegment) Span() int { return s.To - s.From + 1 }

// Free reports whether every entity is free and the day is not a holiday.
func (s CommonSegment) Free() bool { return s.Busy == 0 && !s.Holiday }

// FreeSpan is a stretch of periods when every compared entity is free.
type FreeSpan struct {
	Day      Day
	From, To int
}

func (f FreeSpan) Periods() int { return f.To - f.From + 1 }

// Compare is everything the compare page shows.
type Compare struct {
	RunID      int64
	Semester   string
	Status     string
	Published  bool
	Query      CompareQuery
	Weeks      []WeekOption
	Days       []Day
	Items      []CompareItem
	Common     [][]CommonSegment // empty when fewer than one entity has a row
	Free       []FreeSpan
	Dropped    int      // entities over MaxCompared that were left out
	AddOptions []Option // entities of Query.AddKind not compared yet
}

// Full reports whether no more entity can be added.
func (c Compare) Full() bool { return len(c.Query.Entities) >= MaxCompared }

// Tokens lists the compared entities as URL tokens, to carry them through the forms.
func (c Compare) Tokens() []string {
	out := make([]string, len(c.Query.Entities))
	for i, e := range c.Query.Entities {
		out[i] = e.Token()
	}
	return out
}

// Without lists the tokens of every compared entity but one, for its remove link.
func (c Compare) Without(token string) []string {
	var out []string
	for _, t := range c.Tokens() {
		if t != token {
			out = append(out, t)
		}
	}
	return out
}

// HasWeek reports whether the page shows a real week rather than the template week.
func (c Compare) HasWeek() bool { return c.Query.Week > 0 }

// WeekLabel names the week shown, as in the week picker.
func (c Compare) WeekLabel() string {
	for _, w := range c.Weeks {
		if w.Week == c.Query.Week {
			return w.Label
		}
	}
	return ""
}

// Compare lays out up to MaxCompared entities of any kind one row each, plus a row of the
// periods when they are all free. Red cells keep the meaning they have everywhere else: an
// entity attending two sessions at once. Two entities busy at the same time is no conflict.
func (s *Service) Compare(ctx context.Context, runID int64, q CompareQuery) (Compare, error) {
	if q.AddKind == "" {
		q.AddKind = "class"
	}
	if !validCompareKind(q.AddKind) {
		return Compare{}, &BadQuery{"không so sánh được loại " + q.AddKind}
	}
	rw, err := s.loadRunWeek(ctx, runID, q.Week)
	if err != nil {
		return Compare{}, err
	}

	// The same entity twice is one row; past MaxCompared the rest is dropped with a note, since
	// ticking one box too many on the overview is a slip, not a broken URL.
	seen := make(map[string]bool)
	var entities []Entity
	dropped := 0
	for _, e := range q.Entities {
		if seen[e.Token()] {
			continue
		}
		seen[e.Token()] = true
		if len(entities) == MaxCompared {
			dropped++
			continue
		}
		entities = append(entities, e)
	}
	q.Entities = entities

	c := Compare{RunID: rw.run.ID, Semester: rw.run.SemesterName, Status: rw.run.Status, Published: rw.run.Published, Query: q,
		Weeks: rw.weeks, Dropped: dropped}
	if c.Days, err = s.weekDays(ctx, rw); err != nil {
		return Compare{}, err
	}
	holidays := make([]bool, gridDays)
	for i, d := range c.Days {
		holidays[i] = d.Holiday != ""
	}

	options := make(map[string][]Option)
	list := func(kind string) ([]Option, error) {
		if o, ok := options[kind]; ok {
			return o, nil
		}
		o, err := s.options(ctx, rw.run, kind)
		options[kind] = o
		return o, err
	}

	var found [][]Session
	for _, e := range entities {
		item := CompareItem{Entity: e}
		var f filter
		if e.Kind == "student" {
			st, err := s.store.GetStudentByCode(ctx, e.Code)
			switch {
			case errors.Is(err, pgx.ErrNoRows):
				item.Missing = "Không có sinh viên mã " + e.Code + "."
			case err != nil:
				return Compare{}, fmt.Errorf("get student %s: %w", e.Code, err)
			default:
				item.Label = "Sinh viên " + st.Code + " · " + st.Name
				f.student = &st.ID
			}
		} else {
			opts, err := list(e.Kind)
			if err != nil {
				return Compare{}, err
			}
			for _, o := range opts {
				if o.ID == e.ID {
					item.Label = kindTitle(e.Kind) + " " + o.Label
				}
			}
			if item.Label == "" {
				item.Missing = fmt.Sprintf("Không có %s #%d trong lần chạy này.", strings.ToLower(kindTitle(e.Kind)), e.ID)
			}
			id := e.ID
			switch e.Kind {
			case "class":
				f.class = &id
			case "lecturer":
				f.lecturer = &id
			case "room":
				f.room = &id
			}
		}
		if item.Missing == "" {
			sessions, err := s.sessions(ctx, rw, f)
			if err != nil {
				return Compare{}, err
			}
			item.Row = OverviewRow{ID: e.ID, Code: e.Code, Label: item.Label, Sessions: len(sessions)}
			item.Row.Days, item.Row.Red = buildRow(sessions, true, holidays)
			found = append(found, sessions)
		}
		c.Items = append(c.Items, item)
	}

	if len(found) > 0 {
		c.Common = commonRow(found, holidays)
		c.Free = freeSpans(c.Common, c.Days)
	}

	if q.AddKind != "student" {
		opts, err := list(q.AddKind)
		if err != nil {
			return Compare{}, err
		}
		for _, o := range opts {
			if !seen[Entity{Kind: q.AddKind, ID: o.ID}.Token()] {
				c.AddOptions = append(c.AddOptions, o)
			}
		}
	}
	return c, nil
}

// commonRow counts, period by period, how many entities are busy. An entity counts once
// however many sessions it has, so a class and its lecturer at one session are two busy
// entities: no new session fits there. Segments break at period 7 like buildRow's.
func commonRow(entities [][]Session, holidays []bool) [][]CommonSegment {
	days := make([][]CommonSegment, gridDays)
	for d := range days {
		for p := 1; p <= 2*morningPeriod; p++ {
			busy := 0
			for _, sessions := range entities {
				for _, s := range sessions {
					if s.Day == d+1 && s.From <= p && p <= s.To {
						busy++
						break
					}
				}
			}
			n := len(days[d])
			if n == 0 || p == morningPeriod+1 || days[d][n-1].Busy != busy {
				days[d] = append(days[d], CommonSegment{From: p, Busy: busy, Total: len(entities), Holiday: holidays[d]})
				n++
			}
			days[d][n-1].To = p
		}
	}
	return days
}

// freeSpans lists the free segments, already merged and cut at lunch, since a session never
// crosses it.
func freeSpans(common [][]CommonSegment, days []Day) []FreeSpan {
	var out []FreeSpan
	for d, segments := range common {
		for _, s := range segments {
			if s.Free() {
				out = append(out, FreeSpan{Day: days[d], From: s.From, To: s.To})
			}
		}
	}
	return out
}

func validCompareKind(k string) bool {
	for _, o := range CompareKinds {
		if o.Key == k {
			return true
		}
	}
	return false
}
