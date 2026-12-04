package runs_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yukihirakirito/ga_timetable/admin/internal/config"
	"github.com/yukihirakirito/ga_timetable/admin/internal/runs"
)

func paramsSchema(t *testing.T) *runs.ParamsSchema {
	t.Helper()
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	s, err := runs.NewParamsSchema(runs.ParamsSchemaPath(root))
	if err != nil {
		t.Fatalf("NewParamsSchema: %v", err)
	}
	return s
}

// A parameter added to the schema must show up on the form by itself.
func TestFormFollowsSchema(t *testing.T) {
	s := paramsSchema(t)
	sections := s.Form(nil, nil)
	if len(sections) != 2 || sections[0].Name != "ga" || sections[1].Name != "weights" {
		t.Fatalf("sections = %+v, want ga then weights", sections)
	}

	// Fields keep file order, not Go's random map order.
	var names []string
	for _, f := range sections[0].Fields {
		names = append(names, f.Name)
		if f.Label == "" {
			t.Errorf("%s: no label (description)", f.Key)
		}
		if f.Key != "ga."+f.Name {
			t.Errorf("%s: Key = %q", f.Name, f.Key)
		}
	}
	if got := strings.Join(names[:4], ","); got != "pop_size,generations,elite,tournament_k" {
		t.Errorf("ga field order = %s", got)
	}

	byName := map[string]runs.Field{}
	for _, sec := range sections {
		for _, f := range sec.Fields {
			byName[f.Key] = f
		}
	}
	if f := byName["ga.pop_size"]; f.Kind != "int" || f.Value != "30" || f.Min != "2" || f.Max != "1000" {
		t.Errorf("pop_size = %+v", f)
	}
	if f := byName["ga.local_search"]; f.Kind != "bool" || !f.Checked {
		t.Errorf("local_search = %+v, want a checked bool", f)
	}
	if f := byName["ga.time_limit"]; !f.Nullable || f.Value != "" {
		t.Errorf("time_limit = %+v, want nullable and empty", f)
	}
	if f := byName["ga.crossover_rate"]; f.Kind != "number" || f.Value != "0.8" {
		t.Errorf("crossover_rate = %+v", f)
	}
	if f := byName["weights.hard"]; f.Value != "10000" || !strings.HasPrefix(f.Range, "> 0") {
		t.Errorf("weights.hard = %+v", f)
	}
}

// Params are always stored complete, as the solver's enqueue stores them, so changing a default
// later does not change the meaning of old runs.
func TestParseFormFillsDefaults(t *testing.T) {
	s := paramsSchema(t)
	params, fieldErrors, errs := s.ParseForm(nil)
	if len(errs) > 0 || len(fieldErrors) > 0 {
		t.Fatalf("defaults produce errors: %v %v", errs, fieldErrors)
	}
	ga, ok := params["ga"].(map[string]any)
	if !ok {
		t.Fatalf("params[ga] = %T", params["ga"])
	}
	if len(ga) != 14 {
		t.Errorf("ga has %d fields, want 14", len(ga))
	}
	if ga["pop_size"] != 30 || ga["local_search"] != true || ga["crossover_rate"] != 0.8 {
		t.Errorf("wrong ga defaults: %v", ga)
	}
	if v, ok := ga["time_limit"]; !ok || v != nil {
		t.Errorf("time_limit = %v (present: %v), want null", v, ok)
	}
	w := params["weights"].(map[string]any)
	if len(w) != 8 || w["hard"] != 10000.0 || w["S2"] != 5.0 {
		t.Errorf("wrong weight defaults: %v", w)
	}
	if errs := s.ValidateParams(params); len(errs) > 0 {
		t.Errorf("defaults are invalid: %v", errs)
	}

	// An empty field takes the default, not 0.
	params, _, errs = s.ParseForm(map[string]string{"ga.generations": "5", "ga.pop_size": "", "ga.local_search": "true"})
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	ga = params["ga"].(map[string]any)
	if ga["generations"] != 5 || ga["pop_size"] != 30 {
		t.Errorf("generations=%v pop_size=%v, want 5 and 30", ga["generations"], ga["pop_size"])
	}
}

// Browsers send nothing for an unchecked checkbox; that means false, not the default.
func TestParseFormUncheckedCheckbox(t *testing.T) {
	s := paramsSchema(t)
	params, _, _ := s.ParseForm(map[string]string{"ga.generations": "5"})
	if ga := params["ga"].(map[string]any); ga["local_search"] != false {
		t.Errorf("local_search = %v, want false", ga["local_search"])
	}
}

func TestParseFormRejectsNonNumbers(t *testing.T) {
	s := paramsSchema(t)
	_, fieldErrors, errs := s.ParseForm(map[string]string{"ga.pop_size": "ba mươi", "weights.S1": "x"})
	if len(errs) != 2 {
		t.Errorf("errors = %v, want 2", errs)
	}
	if fieldErrors["ga.pop_size"] == "" || fieldErrors["weights.S1"] == "" {
		t.Errorf("field errors = %v", fieldErrors)
	}
}

// The cross-field rules must match solver/src/solver/params.py, or Go would accept runs that the
// worker then marks FAILED.
func TestValidateParamsMatchesPython(t *testing.T) {
	s := paramsSchema(t)
	cases := []struct {
		name   string
		values map[string]string
		want   string
	}{
		{"pop_size below minimum", map[string]string{"ga.pop_size": "1"}, "pop_size"},
		{"negative generations", map[string]string{"ga.generations": "-1"}, "generations"},
		{"crossover_rate > 1", map[string]string{"ga.crossover_rate": "1.5"}, "crossover_rate"},
		{"hard = 0", map[string]string{"weights.hard": "0"}, "hard"},
		{"elite >= pop_size", map[string]string{"ga.pop_size": "4", "ga.elite": "4"}, "elite"},
		{"tournament_k > pop_size", map[string]string{"ga.pop_size": "2", "ga.tournament_k": "3"}, "tournament_k"},
		{"time_limit = 0", map[string]string{"ga.time_limit": "0"}, "time_limit"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			params, _, errs := s.ParseForm(c.values)
			errs = append(errs, s.ValidateParams(params)...)
			if len(errs) == 0 {
				t.Fatal("want an error")
			}
			if !strings.Contains(strings.Join(errs, "\n"), c.want) {
				t.Errorf("errors do not mention %q: %v", c.want, errs)
			}
		})
	}
}

// The detail page shows stored params with the contract's order and labels.
func TestValuesFromStoredParams(t *testing.T) {
	s := paramsSchema(t)
	raw, err := json.Marshal(map[string]any{
		"ga":      map[string]any{"pop_size": 12, "local_search": false, "time_limit": nil, "crossover_rate": 0.55},
		"weights": map[string]any{"S2": 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	values, err := s.Values(raw)
	if err != nil {
		t.Fatalf("Values: %v", err)
	}
	if values["ga.pop_size"] != "12" || values["ga.crossover_rate"] != "0.55" || values["weights.S2"] != "3" {
		t.Errorf("values = %v", values)
	}
	if _, ok := values["ga.local_search"]; ok {
		t.Error("local_search = false must be absent from the map, like an unchecked checkbox")
	}
	if _, ok := values["ga.time_limit"]; ok {
		t.Error("null time_limit must be absent from the map")
	}

	byKey := map[string]runs.Field{}
	for _, sec := range s.Form(values, nil) {
		for _, f := range sec.Fields {
			byKey[f.Key] = f
		}
	}
	if f := byKey["ga.pop_size"]; f.Value != "12" {
		t.Errorf("pop_size shown as %q", f.Value)
	}
	if f := byKey["ga.local_search"]; f.Checked {
		t.Error("local_search shown as checked, want unchecked")
	}
}

func TestFormKeepsValuesAndFieldErrors(t *testing.T) {
	s := paramsSchema(t)
	values := map[string]string{"ga.pop_size": "ba mươi"}
	sections := s.Form(values, map[string]string{"ga.pop_size": "phải là số nguyên"})
	for _, f := range sections[0].Fields {
		if f.Key != "ga.pop_size" {
			continue
		}
		if f.Value != "ba mươi" || f.Error == "" {
			t.Errorf("pop_size = %+v, want the input kept with its error", f)
		}
		return
	}
	t.Fatal("no ga.pop_size field")
}

func TestNewParamsSchemaMissingFile(t *testing.T) {
	if _, err := runs.NewParamsSchema(filepath.Join(os.TempDir(), "khong-co-file-nay.json")); err == nil {
		t.Fatal("want an error for a missing params contract")
	}
}
