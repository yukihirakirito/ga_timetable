package timetable

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

type common struct{ from, to, busy int }

func commons(day []CommonSegment) []common {
	var out []common
	for _, s := range day {
		out = append(out, common{s.From, s.To, s.Busy})
	}
	return out
}

// checkCommon asserts what must hold for any compare: every day covers periods 1..12 with a
// break at 7, the busy count of a period is the number of entities with a session there
// however many sessions they have, and free periods are the ones with no busy entity on a day
// that is not a holiday.
func checkCommon(t *testing.T, entities [][]Session, holidays []bool, days [][]CommonSegment) {
	t.Helper()
	for d, day := range days {
		next, lunch := 1, false
		for _, s := range day {
			if s.From != next || s.To < s.From || s.Total != len(entities) {
				t.Fatalf("day %d: bad segment %+v after period %d", d+1, s, next-1)
			}
			lunch = lunch || s.From == morningPeriod+1
			for p := s.From; p <= s.To; p++ {
				busy := 0
				for _, sessions := range entities {
					for _, x := range sessions {
						if x.Day == d+1 && x.From <= p && p <= x.To {
							busy++
							break
						}
					}
				}
				if busy != s.Busy {
					t.Errorf("day %d period %d: busy %d, want %d", d+1, p, s.Busy, busy)
				}
				if s.Free() != (busy == 0 && !holidays[d]) {
					t.Errorf("day %d period %d: free %v with %d busy, holiday %v", d+1, p, s.Free(), busy, holidays[d])
				}
			}
			next = s.To + 1
		}
		if next != 2*morningPeriod+1 || !lunch {
			t.Errorf("day %d: %v does not cover 1-12 with a break at 7", d+1, commons(day))
		}
	}
}

func TestCommonRow(t *testing.T) {
	x1 := sess(1, 1, 1, 3)
	cases := []struct {
		name     string
		entities [][]Session
		holiday  bool // Monday is a holiday
		monday   []common
		free     int // free spans over the week
	}{
		{"nobody busy: every day is free, split at lunch",
			[][]Session{nil, nil}, false, []common{{1, 6, 0}, {7, 12, 0}}, 12},
		{"a class and its lecturer at one session are both busy",
			[][]Session{{x1}, {x1}}, false, []common{{1, 3, 2}, {4, 6, 0}, {7, 12, 0}}, 12},
		{"an entity with two sessions at once counts once",
			[][]Session{{x1, sess(2, 1, 2, 4)}, nil}, false, []common{{1, 4, 1}, {5, 6, 0}, {7, 12, 0}}, 12},
		{"busy at different periods leaves no common free time there",
			[][]Session{{x1}, {sess(2, 1, 4, 6)}}, false, []common{{1, 6, 1}, {7, 12, 0}}, 11},
		{"a holiday is never free, even with a make-up session on it",
			[][]Session{{x1}, nil}, true, []common{{1, 3, 1}, {4, 6, 0}, {7, 12, 0}}, 10},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			holidays := make([]bool, gridDays)
			holidays[0] = c.holiday
			days := commonRow(c.entities, holidays)
			checkCommon(t, c.entities, holidays, days)
			if got := commons(days[0]); fmt.Sprint(got) != fmt.Sprint(c.monday) {
				t.Errorf("Monday %v, want %v", got, c.monday)
			}
			week := make([]Day, gridDays)
			if free := freeSpans(days, week); len(free) != c.free {
				t.Errorf("%d free spans, want %d", len(free), c.free)
			}
		})
	}
}

func TestCommonRowRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for i := 0; i < 300; i++ {
		entities := make([][]Session, 1+r.IntN(MaxCompared))
		for e := range entities {
			for j := range r.IntN(8) {
				day, length := 1+r.IntN(gridDays), 2+r.IntN(4)
				from := 1 + r.IntN(morningPeriod-length+1) + morningPeriod*r.IntN(2)
				entities[e] = append(entities[e], sess(int32(j), day, from, from+length-1))
			}
		}
		holidays := make([]bool, gridDays)
		holidays[r.IntN(gridDays)] = r.IntN(2) == 1
		checkCommon(t, entities, holidays, commonRow(entities, holidays))
	}
}

func TestParseEntity(t *testing.T) {
	for _, c := range []struct {
		token string
		want  Entity
	}{{"class:12", Entity{Kind: "class", ID: 12}}, {"student:SV00086", Entity{Kind: "student", Code: "SV00086"}},
		{"lecturer:5", Entity{Kind: "lecturer", ID: 5}}, {"room:1", Entity{Kind: "room", ID: 1}}} {
		got, err := ParseEntity(c.token)
		if err != nil || got != c.want || got.Token() != c.token {
			t.Errorf("%s: %+v, %v", c.token, got, err)
		}
	}
	for _, bad := range []string{"", "class", "class:", "class:x", "class:-1", "subject:3", "teacher:1", "student:"} {
		if _, err := ParseEntity(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}
