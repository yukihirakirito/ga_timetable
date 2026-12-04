package runs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/yukihirakirito/ga_timetable/admin/internal/contract"
)

const paramsSchemaID = "https://ga-timetable.local/contracts/run_params.schema.json"

// ParamsSchemaPath returns the location of the run params contract shared with the solver.
func ParamsSchemaPath(repoRoot string) string {
	return filepath.Join(repoRoot, "contracts", "run_params.schema.json")
}

// Field is one parameter of the contract, in the shape the form template needs.
type Field struct {
	Section  string // "ga" or "weights"
	Name     string // "pop_size"
	Key      string // "ga.pop_size", the name attribute of the <input>
	Label    string // the description in the schema
	Kind     string // "int", "number" or "bool"
	Nullable bool   // may be left empty (only time_limit for now)
	Min      string // min attribute of the <input>, empty if the schema sets none
	Max      string
	Step     string
	Range    string // allowed range, shown next to the label
	Value    string // prefilled value: the default, or what the user just sent
	Checked  bool   // for Kind == "bool"
	Error    string // error for this field only
}

// Section is a group of fields on the form.
type Section struct {
	Name   string
	Title  string
	Fields []Field
}

var sectionTitles = map[string]string{
	"ga":      "Giải thuật di truyền",
	"weights": "Trọng số điểm phạt",
}

// ParamsSchema is the loaded contracts/run_params.schema.json. The one file drives the run form
// (field order, labels, ranges, defaults), parses the submitted form into params JSON, and
// validates that JSON before it is stored. Defaults therefore live in a single place (the
// "default" keys, which a Python test pins to GAParams/Weights), and a parameter added to the
// contract shows up on the form without code changes.
type ParamsSchema struct {
	compiled *jsonschema.Schema
	sections []Section
}

type propDoc struct {
	Type             any             `json:"type"`
	Minimum          *float64        `json:"minimum"`
	Maximum          *float64        `json:"maximum"`
	ExclusiveMinimum *float64        `json:"exclusiveMinimum"`
	Default          json.RawMessage `json:"default"`
	Description      string          `json:"description"`
}

type objectDoc struct {
	Properties json.RawMessage `json:"properties"`
}

func NewParamsSchema(path string) (*ParamsSchema, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	compiled, err := contract.Compile(path, paramsSchemaID)
	if err != nil {
		return nil, err
	}

	sections, err := parseSections(raw)
	if err != nil {
		return nil, err
	}
	return &ParamsSchema{compiled: compiled, sections: sections}, nil
}

func parseSections(raw []byte) ([]Section, error) {
	var root objectDoc
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	names, err := orderedKeys(root.Properties)
	if err != nil {
		return nil, err
	}
	var byName map[string]objectDoc
	if err := json.Unmarshal(root.Properties, &byName); err != nil {
		return nil, err
	}

	out := make([]Section, 0, len(names))
	for _, name := range names {
		props := byName[name].Properties
		keys, err := orderedKeys(props)
		if err != nil {
			return nil, err
		}
		var docs map[string]propDoc
		if err := json.Unmarshal(props, &docs); err != nil {
			return nil, err
		}
		title := sectionTitles[name]
		if title == "" {
			title = name
		}
		sec := Section{Name: name, Title: title, Fields: make([]Field, 0, len(keys))}
		for _, k := range keys {
			f, err := toField(name, k, docs[k])
			if err != nil {
				return nil, err
			}
			sec.Fields = append(sec.Fields, f)
		}
		out = append(out, sec)
	}
	return out, nil
}

// orderedKeys returns the keys of a JSON object in file order. Go maps do not keep order, so it
// walks the token stream.
func orderedKeys(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, errors.New("no properties object")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("properties is not a JSON object")
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := tok.(string)
		if !ok {
			return nil, fmt.Errorf("non-string key %v", tok)
		}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, nil
}

func toField(section, name string, d propDoc) (Field, error) {
	f := Field{Section: section, Name: name, Key: section + "." + name, Label: d.Description}

	switch t := d.Type.(type) {
	case string:
		f.Kind = t
	case []any: // e.g. ["number", "null"]
		for _, v := range t {
			s, _ := v.(string)
			if s == "null" {
				f.Nullable = true
			} else {
				f.Kind = s
			}
		}
	default:
		return f, fmt.Errorf("%s: unreadable \"type\"", f.Key)
	}

	switch f.Kind {
	case "integer":
		f.Kind, f.Step = "int", "1"
	case "number":
		f.Step = "any"
	case "boolean":
		f.Kind = "bool"
	default:
		return f, fmt.Errorf("%s: type %q is not supported on the form", f.Key, f.Kind)
	}

	if d.Minimum != nil {
		f.Min = trimNum(*d.Minimum)
	}
	if d.Maximum != nil {
		f.Max = trimNum(*d.Maximum)
	}
	// The HTML min attribute is inclusive and cannot express exclusiveMinimum, so it only goes into
	// the hint; the schema still rejects the value on submit.
	switch {
	case d.ExclusiveMinimum != nil && f.Max != "":
		f.Range = "> " + trimNum(*d.ExclusiveMinimum) + ", ≤ " + f.Max
	case d.ExclusiveMinimum != nil:
		f.Range = "> " + trimNum(*d.ExclusiveMinimum)
	case f.Min != "" && f.Max != "":
		f.Range = f.Min + " … " + f.Max
	case f.Min != "":
		f.Range = "≥ " + f.Min
	}

	if len(d.Default) == 0 {
		return f, fmt.Errorf("%s: no \"default\" in the contract", f.Key)
	}
	var def any
	if err := json.Unmarshal(d.Default, &def); err != nil {
		return f, err
	}
	switch v := def.(type) {
	case nil:
		f.Value = ""
	case bool:
		f.Checked, f.Value = v, "true"
	case float64:
		f.Value = trimNum(v)
	default:
		return f, fmt.Errorf("%s: default %v is not supported on the form", f.Key, def)
	}
	return f, nil
}

// trimNum formats a number without trailing zeros: 30, not 30.000000.
func trimNum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Form returns the field groups to render. With no values every field shows its default;
// otherwise it shows what the user sent, so a form with errors keeps the input.
func (s *ParamsSchema) Form(values map[string]string, fieldErrors map[string]string) []Section {
	out := make([]Section, len(s.sections))
	for i, sec := range s.sections {
		fields := make([]Field, len(sec.Fields))
		copy(fields, sec.Fields)
		for j := range fields {
			f := &fields[j]
			f.Error = fieldErrors[f.Key]
			if values == nil {
				continue
			}
			if f.Kind == "bool" {
				// browsers send nothing for an unchecked checkbox
				_, on := values[f.Key]
				f.Checked, f.Value = on, "true"
				continue
			}
			if v, ok := values[f.Key]; ok {
				f.Value = strings.TrimSpace(v)
			}
		}
		out[i] = Section{Name: sec.Name, Title: sec.Title, Fields: fields}
	}
	return out
}

// Defaults returns complete params with every default filled in.
func (s *ParamsSchema) Defaults() map[string]any {
	p, _, _ := s.ParseForm(nil)
	return p
}

// ParseForm builds complete params from the form, with defaults for empty fields. Storing every
// value, as the solver's enqueue does, keeps old runs meaningful after a default changes.
// It returns per-field errors plus a list of messages for the page.
func (s *ParamsSchema) ParseForm(values map[string]string) (map[string]any, map[string]string, []string) {
	params := make(map[string]any, len(s.sections))
	fieldErrors := map[string]string{}
	var errs []string

	for _, sec := range s.sections {
		obj := make(map[string]any, len(sec.Fields))
		for _, f := range sec.Fields {
			if f.Kind == "bool" {
				if values == nil {
					obj[f.Name] = f.Checked
				} else {
					_, on := values[f.Key]
					obj[f.Name] = on
				}
				continue
			}

			raw, sent := "", false
			if values != nil {
				raw, sent = values[f.Key]
				raw = strings.TrimSpace(raw)
			}
			if !sent || raw == "" {
				// empty: null if nullable, otherwise the contract default
				if f.Nullable {
					obj[f.Name] = nil
				} else if f.Value != "" {
					obj[f.Name] = mustNum(f)
				}
				continue
			}
			if f.Kind == "int" {
				n, err := strconv.Atoi(raw)
				if err != nil {
					fieldErrors[f.Key] = "phải là số nguyên"
					errs = append(errs, f.Key+": phải là số nguyên")
					continue
				}
				obj[f.Name] = n
				continue
			}
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				fieldErrors[f.Key] = "phải là số"
				errs = append(errs, f.Key+": phải là số")
				continue
			}
			obj[f.Name] = v
		}
		params[sec.Name] = obj
	}
	return params, fieldErrors, errs
}

func mustNum(f Field) any {
	if f.Kind == "int" {
		n, _ := strconv.Atoi(f.Value)
		return n
	}
	v, _ := strconv.ParseFloat(f.Value, 64)
	return v
}

// ValidateParams checks params against the contract, then the two cross-field rules JSON Schema
// cannot express. They are the same two rules solver/src/solver/params.py checks.
func (s *ParamsSchema) ValidateParams(params map[string]any) []string {
	// Round-trip through JSON so values have the types the library expects (float64, map[string]any).
	raw, err := json.Marshal(params)
	if err != nil {
		return []string{"không mã hoá được params: " + err.Error()}
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return []string{"params không phải JSON hợp lệ: " + err.Error()}
	}
	if errs := contract.Errors("params", s.compiled.Validate(inst)); len(errs) > 0 {
		return errs
	}

	ga, _ := params["ga"].(map[string]any)
	popSize, okPop := numOf(ga["pop_size"])
	elite, okElite := numOf(ga["elite"])
	k, okK := numOf(ga["tournament_k"])
	var errs []string
	if okPop && okElite && elite >= popSize {
		errs = append(errs, fmt.Sprintf("ga: elite (%s) phải nhỏ hơn pop_size (%s)", trimNum(elite), trimNum(popSize)))
	}
	if okPop && okK && k > popSize {
		errs = append(errs, fmt.Sprintf("ga: tournament_k (%s) không được lớn hơn pop_size (%s)", trimNum(k), trimNum(popSize)))
	}
	return errs
}

func numOf(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

// Values flattens stored params (schedule_runs.params) into "ga.pop_size" -> string, so Form can
// show them with the contract's order and labels. A boolean appears only when true, matching how
// Form treats checkboxes.
func (s *ParamsSchema) Values(raw []byte) (map[string]string, error) {
	if len(raw) == 0 {
		return map[string]string{}, nil
	}
	var doc map[string]map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	out := make(map[string]string)
	for _, sec := range s.sections {
		for _, f := range sec.Fields {
			v, ok := doc[sec.Name][f.Name]
			if !ok || v == nil {
				continue
			}
			switch x := v.(type) {
			case bool:
				if x {
					out[f.Key] = "true"
				}
			case float64:
				out[f.Key] = trimNum(x)
			default:
				out[f.Key] = fmt.Sprint(x)
			}
		}
	}
	return out, nil
}
