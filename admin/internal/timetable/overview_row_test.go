package timetable

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

func sess(id int32, day, from, to int) Session {
	return Session{SectionID: id, SubjectID: id, Subject: fmt.Sprint("M", id), Day: day, From: from, To: to}
}

type seg struct{ from, to, n int }

func segs(day []Segment) []seg {
	var out []seg
	for _, s := range day {
		out = append(out, seg{s.From, s.To, len(s.Sessions)})
	}
	return out
}

// checkRow asserts what must hold for any row: every day covers periods 1..12 exactly, breaks
// at lunch, and the red count is the number of periods two sessions or more attend, counted
// straight from the sessions rather than from the segments.
func checkRow(t *testing.T, sessions []Session, days [][]Segment, red int, mark bool) {
	t.Helper()
	if len(days) != gridDays {
		t.Fatalf("%d days, want %d", len(days), gridDays)
	}
	want, fromSegments := 0, 0
	for d, day := range days {
		next, lunch := 1, false
		for _, s := range day {
			if s.From != next || s.To < s.From {
				t.Fatalf("day %d: segment %d-%d after period %d", d+1, s.From, s.To, next-1)
			}
			if s.From == morningPeriod+1 {
				lunch = true
			}
			if s.Clash {
				fromSegments += s.Span()
			}
			next = s.To + 1
		}
		if next != 2*morningPeriod+1 || !lunch {
			t.Errorf("day %d: segments %v do not cover 1-12 with a break at 7", d+1, segs(day))
		}
		for p := 1; p <= 2*morningPeriod; p++ {
			n := 0
			for _, s := range sessions {
				if s.Day == d+1 && s.From <= p && p <= s.To {
					n++
				}
			}
			if mark && n > 1 {
				want++
			}
		}
	}
	if red != want || red != fromSegments {
		t.Errorf("red %d, periods with 2+ sessions %d, red segment periods %d", red, want, fromSegments)
	}
}

func TestBuildRow(t *testing.T) {
	free := []seg{{7, 12, 0}}
	cases := []struct {
		name     string
		sessions []Session
		mark     bool
		monday   []seg
		red      int
	}{
		{"touching periods 1-3 and 4-6 are not red",
			[]Session{sess(1, 1, 4, 6), sess(2, 1, 1, 3)}, true,
			append([]seg{{1, 3, 1}, {4, 6, 1}}, free...), 0},
		{"only the shared periods of 1-3 and 2-4 are red",
			[]Session{sess(1, 1, 1, 3), sess(2, 1, 2, 4)}, true,
			append([]seg{{1, 1, 1}, {2, 3, 2}, {4, 4, 1}, {5, 6, 0}}, free...), 2},
		{"three sessions",
			[]Session{sess(1, 1, 1, 3), sess(2, 1, 2, 4), sess(3, 1, 3, 5)}, true,
			append([]seg{{1, 1, 1}, {2, 2, 2}, {3, 3, 3}, {4, 4, 2}, {5, 5, 1}, {6, 6, 0}}, free...), 3},
		{"two sessions of the same periods, unmarked",
			[]Session{sess(1, 1, 7, 9), sess(2, 1, 7, 9)}, false,
			[]seg{{1, 6, 0}, {7, 9, 2}, {10, 12, 0}}, 0},
		{"a free day breaks at lunch, Sunday is dropped",
			[]Session{sess(1, 7, 1, 3), sess(2, 0, 1, 3)}, true,
			[]seg{{1, 6, 0}, {7, 12, 0}}, 0},
		{"the same section twice in one day is two sessions",
			[]Session{sess(1, 1, 1, 3), sess(1, 1, 3, 5)}, true,
			append([]seg{{1, 2, 1}, {3, 3, 2}, {4, 5, 1}, {6, 6, 0}}, free...), 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			days, red := buildRow(c.sessions, c.mark, make([]bool, gridDays))
			checkRow(t, c.sessions, days, red, c.mark)
			if got := segs(days[0]); fmt.Sprint(got) != fmt.Sprint(c.monday) {
				t.Errorf("Monday %v, want %v", got, c.monday)
			}
			if red != c.red {
				t.Errorf("red %d, want %d", red, c.red)
			}
		})
	}
}

func TestBuildRowRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 500; i++ {
		var sessions []Session
		for j := range r.IntN(12) {
			day, length := 1+r.IntN(gridDays), 2+r.IntN(4)
			from := 1 + r.IntN(morningPeriod-length+1)
			if r.IntN(2) == 1 {
				from += morningPeriod
			}
			sessions = append(sessions, sess(int32(j), day, from, from+length-1))
		}
		days, red := buildRow(sessions, true, make([]bool, gridDays))
		checkRow(t, sessions, days, red, true)
	}
}

func TestBuildRowMarksHolidays(t *testing.T) {
	holidays := make([]bool, gridDays)
	holidays[2] = true
	days, _ := buildRow(nil, true, holidays)
	for d, day := range days {
		for _, s := range day {
			if s.Holiday != (d == 2) {
				t.Errorf("day %d segment %d-%d: holiday %v", d+1, s.From, s.To, s.Holiday)
			}
		}
	}
}
