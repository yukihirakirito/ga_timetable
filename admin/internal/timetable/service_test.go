package timetable

import "testing"

// A broken run can have thousands of conflicts: the page lists MaxRows of them, but the summary
// still counts every one.
func TestCheckListsAtMostMaxRows(t *testing.T) {
	rows := make([]Conflict, MaxRows+5)
	for i := range rows {
		rows[i] = Conflict{Who: "K" + string(rune('A'+i%3)), From: 2, To: 3}
	}
	c := check("class", "Lớp", "H1", map[string]int{"H1": 7}, rows, distinctWho(rows))
	if c.Pairs != MaxRows+5 || c.Periods != 2*(MaxRows+5) || c.Affected != 3 || c.GACount != 7 {
		t.Errorf("pairs %d, periods %d, affected %d, GA %d", c.Pairs, c.Periods, c.Affected, c.GACount)
	}
	if len(c.Rows) != MaxRows || c.Hidden() != 5 {
		t.Errorf("%d rows listed, %d hidden; want %d and 5", len(c.Rows), c.Hidden(), MaxRows)
	}
}

func TestCheckWithoutGACode(t *testing.T) {
	c := check("room", "Phòng", "", map[string]int{"": 9, "H3": 4}, nil, 0)
	if c.GACount != 0 || c.Pairs != 0 || c.Hidden() != 0 {
		t.Errorf("empty room check = %+v", c)
	}
}
