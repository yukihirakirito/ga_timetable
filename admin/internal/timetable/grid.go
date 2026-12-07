package timetable

import (
	"sort"
	"strconv"
	"time"
)

// Days and periods of the week grid. Sessions never cross the lunch break between periods 6
// and 7 (H8), which the grid draws as a thin extra row.
const (
	gridDays      = 6
	morningPeriod = 6
)

// Session is one session of a timetable, from either the template week or a real week.
type Session struct {
	SectionID    int32
	SubjectID    int32
	Subject      string // code
	SubjectName  string
	ClassID      int32
	Class        string
	LecturerID   int32
	Lecturer     string // code
	LecturerName string
	RoomID       int32 // 0: the solver found no room
	Room         string
	Day          int // 1 = Monday ... 6 = Saturday
	From, To     int // periods, 1-based, To inclusive
	Date         time.Time
	Makeup       bool
}

// Block is a session placed on the grid.
type Block struct {
	Session
	// Lane and Lanes place the block within its day column. A block that overlaps nothing has
	// Lanes == 1 and spans the whole column; overlapping blocks share it side by side.
	Lane, Lanes int
	// Clash marks a block that overlaps another one when that is a conflict: for a class,
	// student, lecturer or room, but not for a subject, whose classes may well meet at once.
	Clash bool
	Color string
}

// Row is the first grid row of the block, counting the lunch break row.
func (b Block) Row() int {
	if b.From > morningPeriod {
		return b.From + 1
	}
	return b.From
}

// Span is how many periods the block covers.
func (b Block) Span() int { return b.To - b.From + 1 }

// Column is the block's CSS grid column within its day: a lone block spans the whole day,
// and a block in a cluster takes one column.
func (b Block) Column() int { return b.Lane + 1 }

// Day is one column of the grid.
type Day struct {
	Weekday int       // 1 = Monday
	Date    time.Time // zero in the template week
	Holiday string    // name of the holiday on Date, if any
	Lanes   int       // columns the day is split into, at least 1
	Blocks  []Block
}

// Label is the column heading, e.g. "Thứ 2" for Monday.
func (d Day) Label() string { return "Thứ " + strconv.Itoa(d.Weekday+1) }

// Periods numbers the periods of the day, for the column headings of the overview tables.
func (Day) Periods() []int {
	out := make([]int, 2*morningPeriod)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

// PeriodRow places a period label on the grid.
type PeriodRow struct{ Period, Row int }

// PeriodRows labels the twelve periods, skipping the lunch break row like Block.Row.
func (Grid) PeriodRows() []PeriodRow {
	out := make([]PeriodRow, 0, 2*morningPeriod)
	for p := 1; p <= 2*morningPeriod; p++ {
		out = append(out, PeriodRow{p, Block{Session: Session{From: p}}.Row()})
	}
	return out
}

// Grid is a week of sessions laid out Monday to Saturday.
type Grid struct {
	Days    []Day
	Clashes int // blocks marked Clash
}

// buildGrid lays out sessions day by day. In each day, sessions that overlap, directly or
// through a chain, form a cluster; a cluster gets as many lanes as it needs (interval
// partitioning: each session takes the first lane free at its start).
func buildGrid(sessions []Session, markClashes bool) Grid {
	g := Grid{Days: make([]Day, gridDays)}
	byDay := make([][]Session, gridDays)
	for i := range g.Days {
		g.Days[i] = Day{Weekday: i + 1, Lanes: 1}
	}
	for _, s := range sessions {
		if s.Day >= 1 && s.Day <= gridDays {
			byDay[s.Day-1] = append(byDay[s.Day-1], s)
		}
	}

	for d, list := range byDay {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].From != list[j].From {
				return list[i].From < list[j].From
			}
			return list[i].To > list[j].To
		})
		day := &g.Days[d]
		for start := 0; start < len(list); {
			// The cluster grows while the next session starts before every earlier one has ended.
			end, last := start+1, list[start].To
			for end < len(list) && list[end].From <= last {
				last = max(last, list[end].To)
				end++
			}
			var laneEnds []int // last period of the latest block in each lane
			blocks := make([]Block, 0, end-start)
			for _, s := range list[start:end] {
				lane := 0
				for lane < len(laneEnds) && laneEnds[lane] >= s.From {
					lane++
				}
				if lane == len(laneEnds) {
					laneEnds = append(laneEnds, 0)
				}
				laneEnds[lane] = s.To
				blocks = append(blocks, Block{Session: s, Lane: lane, Color: subjectColor(s.SubjectID)})
			}
			for i := range blocks {
				blocks[i].Lanes = len(laneEnds)
				blocks[i].Clash = markClashes && len(blocks) > 1
				if blocks[i].Clash {
					g.Clashes++
				}
			}
			day.Lanes = max(day.Lanes, len(laneEnds))
			day.Blocks = append(day.Blocks, blocks...)
			start = end
		}
	}
	return g
}

// subjectPalette is written out class by class: Tailwind finds classes by scanning the source,
// so a class built by concatenation would never be generated.
var subjectPalette = []string{
	"bg-sky-100 text-sky-900 border-sky-300",
	"bg-emerald-100 text-emerald-900 border-emerald-300",
	"bg-amber-100 text-amber-900 border-amber-300",
	"bg-violet-100 text-violet-900 border-violet-300",
	"bg-pink-100 text-pink-900 border-pink-300",
	"bg-teal-100 text-teal-900 border-teal-300",
	"bg-orange-100 text-orange-900 border-orange-300",
	"bg-indigo-100 text-indigo-900 border-indigo-300",
	"bg-lime-100 text-lime-900 border-lime-300",
	"bg-cyan-100 text-cyan-900 border-cyan-300",
	"bg-fuchsia-100 text-fuchsia-900 border-fuchsia-300",
	"bg-yellow-100 text-yellow-900 border-yellow-300",
}

// subjectColor gives each subject the same colour on every page.
func subjectColor(subjectID int32) string {
	return subjectPalette[int(subjectID)%len(subjectPalette)]
}
