package testdb

import "testing"

func TestSuffixed(t *testing.T) {
	tests := []struct {
		suffix  string
		want    string
		wantErr bool
	}{
		{suffix: "", want: "timetable_gotest_runs"},
		{suffix: "g6", want: "timetable_gotest_runs_g6"},
		{suffix: "wt_2", want: "timetable_gotest_runs_wt_2"},
		{suffix: "G6", wantErr: true},
		{suffix: "g-6", wantErr: true},
		{suffix: "g6; DROP DATABASE timetable", wantErr: true},
	}
	for _, tc := range tests {
		got, err := suffixed("timetable_gotest_runs", tc.suffix)
		if tc.wantErr {
			if err == nil {
				t.Errorf("suffixed(%q) = %q, want error", tc.suffix, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("suffixed(%q) = %q, %v; want %q", tc.suffix, got, err, tc.want)
		}
	}
}
