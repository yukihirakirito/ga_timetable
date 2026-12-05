package timetable

import "testing"

func at(day, from, to int) Session {
	return Session{Day: day, From: from, To: to, Subject: "M", SubjectID: int32(from)}
}

type placed struct {
	from, lane, lanes int
	clash             bool
}

func layout(g Grid, day int) []placed {
	var out []placed
	for _, b := range g.Days[day-1].Blocks {
		out = append(out, placed{b.From, b.Lane, b.Lanes, b.Clash})
	}
	return out
}

func TestBuildGrid(t *testing.T) {
	cases := []struct {
		name      string
		sessions  []Session
		lanes     int
		want      []placed
		clashes   int
		markClash bool
	}{
		{"touching periods 1-3 and 4-6 do not overlap",
			[]Session{at(1, 4, 6), at(1, 1, 3)}, 1,
			[]placed{{1, 0, 1, false}, {4, 0, 1, false}}, 0, true},
		{"4-6 and 7-9 sit either side of lunch",
			[]Session{at(1, 4, 6), at(1, 7, 9)}, 1,
			[]placed{{4, 0, 1, false}, {7, 0, 1, false}}, 0, true},
		{"three sessions at once need three lanes",
			[]Session{at(1, 1, 3), at(1, 2, 4), at(1, 3, 5)}, 3,
			[]placed{{1, 0, 3, true}, {2, 1, 3, true}, {3, 2, 3, true}}, 3, true},
		{"a chain reuses a lane once it is free",
			// 1-3 and 4-6 both overlap 2-5 but not each other: two lanes, not three.
			[]Session{at(1, 1, 3), at(1, 2, 5), at(1, 4, 6)}, 2,
			[]placed{{1, 0, 2, true}, {2, 1, 2, true}, {4, 0, 2, true}}, 3, true},
		{"a lone session next to a cluster keeps the full width",
			[]Session{at(1, 1, 2), at(1, 1, 3), at(1, 7, 9)}, 2,
			[]placed{{1, 0, 2, true}, {1, 1, 2, true}, {7, 0, 1, false}}, 2, true},
		{"subjects overlap without clashing",
			[]Session{at(1, 1, 3), at(1, 1, 3)}, 2,
			[]placed{{1, 0, 2, false}, {1, 1, 2, false}}, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := buildGrid(c.sessions, c.markClash)
			if len(g.Days) != 6 {
				t.Fatalf("%d days, want 6", len(g.Days))
			}
			got := layout(g, 1)
			if len(got) != len(c.want) {
				t.Fatalf("blocks = %+v, want %+v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("block %d = %+v, want %+v", i, got[i], c.want[i])
				}
			}
			if g.Days[0].Lanes != c.lanes || g.Clashes != c.clashes {
				t.Errorf("lanes %d, clashes %d; want %d, %d", g.Days[0].Lanes, g.Clashes, c.lanes, c.clashes)
			}
			for d := 1; d < 6; d++ {
				if g.Days[d].Lanes != 1 || len(g.Days[d].Blocks) != 0 {
					t.Errorf("day %d should be empty with one lane", d+1)
				}
			}
		})
	}
}

// Afternoon periods sit one row lower than their number, below the lunch break row.
func TestBlockRows(t *testing.T) {
	for _, c := range []struct{ from, to, row, span int }{{1, 3, 1, 3}, {4, 6, 4, 3}, {7, 9, 8, 3}, {10, 12, 11, 3}} {
		b := Block{Session: Session{From: c.from, To: c.to}}
		if b.Row() != c.row || b.Span() != c.span {
			t.Errorf("periods %d-%d: row %d span %d, want %d %d", c.from, c.to, b.Row(), b.Span(), c.row, c.span)
		}
	}
	rows := Grid{}.PeriodRows()
	if len(rows) != 12 || rows[5] != (PeriodRow{6, 6}) || rows[6] != (PeriodRow{7, 8}) {
		t.Errorf("period rows = %v", rows)
	}
}

func TestSubjectColorIsStable(t *testing.T) {
	if subjectColor(3) != subjectColor(3+int32(len(subjectPalette))) {
		t.Error("colour should depend only on the subject ID modulo the palette")
	}
	if subjectColor(1) == subjectColor(2) {
		t.Error("neighbouring subjects should get different colours")
	}
}
