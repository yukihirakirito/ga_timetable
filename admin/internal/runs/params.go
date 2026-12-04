// Phần params của một run: đọc contracts/run_params.schema.json rồi dùng chính nó làm ba việc
// - sinh form tạo run (thứ tự trường, nhãn, khoảng giá trị, giá trị mặc định),
// - đọc form người dùng gửi lên thành JSON params,
// - kiểm tra JSON đó trước khi ghi vào schedule_runs.params.
//
// Nhờ vậy mặc định chỉ khai báo một chỗ (khoá "default" trong schema, có test Python chốt nó khớp
// GAParams/Weights), và thêm tham số mới vào hợp đồng là nó tự hiện trên giao diện.
package runs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/yukihirakirito/ga_timetable/admin/internal/contract"
)

const paramsSchemaID = "https://ga-timetable.local/contracts/run_params.schema.json"

// ParamsSchemaPath trả về đường dẫn hợp đồng params. Đọc lúc chạy (không go:embed) để chỉ có
// một bản dùng chung với Python, giống cách internal/snapshot đọc input_snapshot.schema.json.
func ParamsSchemaPath(repoRoot string) string {
	return filepath.Join(repoRoot, "contracts", "run_params.schema.json")
}

// Field là một tham số trong hợp đồng, đã chuyển sang dạng template dùng trực tiếp được.
type Field struct {
	Section  string // "ga" hoặc "weights"
	Name     string // "pop_size"
	Key      string // "ga.pop_size" - thuộc tính name của <input>
	Label    string // description trong schema
	Kind     string // "int", "number" hoặc "bool"
	Nullable bool   // cho phép bỏ trống (hiện chỉ có time_limit)
	Min      string // thuộc tính min của <input>, rỗng nếu schema không chặn
	Max      string
	Step     string
	Range    string // gợi ý khoảng giá trị hiển thị cạnh nhãn
	Value    string // giá trị điền sẵn (mặc định, hoặc thứ người dùng vừa gửi)
	Checked  bool   // dùng cho Kind == "bool"
	Error    string // lỗi của riêng trường này
}

// Section là một nhóm trường trên form.
type Section struct {
	Name   string
	Title  string
	Fields []Field
}

var sectionTitles = map[string]string{
	"ga":      "Giải thuật di truyền",
	"weights": "Trọng số điểm phạt",
}

// ParamsSchema là hợp đồng params đã nạp: bản biên dịch để kiểm tra, cộng danh sách trường
// theo đúng thứ tự trong file.
type ParamsSchema struct {
	compiled *jsonschema.Schema
	sections []Section
}

// --- nạp schema ----------------------------------------------------------------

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
		return nil, fmt.Errorf("đọc hợp đồng params: %w", err)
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

// orderedKeys trả về khoá của một object JSON theo đúng thứ tự trong file; map của Go không giữ
// thứ tự nên phải đọc bằng luồng token.
func orderedKeys(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("thiếu khối properties")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, fmt.Errorf("properties phải là object JSON")
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := tok.(string)
		if !ok {
			return nil, fmt.Errorf("khoá không phải chuỗi: %v", tok)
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
	case []any: // ví dụ ["number", "null"]
		for _, v := range t {
			s, _ := v.(string)
			if s == "null" {
				f.Nullable = true
			} else {
				f.Kind = s
			}
		}
	default:
		return f, fmt.Errorf("%s: không đọc được \"type\"", f.Key)
	}

	switch f.Kind {
	case "integer":
		f.Kind, f.Step = "int", "1"
	case "number":
		f.Step = "any"
	case "boolean":
		f.Kind = "bool"
	default:
		return f, fmt.Errorf("%s: kiểu %q chưa hỗ trợ trên form", f.Key, f.Kind)
	}

	if d.Minimum != nil {
		f.Min = trimNum(*d.Minimum)
	}
	if d.Maximum != nil {
		f.Max = trimNum(*d.Maximum)
	}
	// exclusiveMinimum không diễn đạt được bằng thuộc tính min của HTML (min là bao gồm),
	// nên chỉ ghi vào gợi ý; schema vẫn chặn khi gửi lên.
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
		return f, fmt.Errorf("%s: thiếu khoá \"default\" trong hợp đồng", f.Key)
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
		return f, fmt.Errorf("%s: mặc định %v chưa hỗ trợ trên form", f.Key, def)
	}
	return f, nil
}

// trimNum in số không có số 0 thừa: 30 chứ không phải 30.000000, 0.8 chứ không phải 0.80000.
func trimNum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// --- form ----------------------------------------------------------------------

// Form trả về các nhóm trường để render. values rỗng thì mọi trường mang giá trị mặc định;
// ngược lại giữ đúng thứ người dùng vừa gửi (để form báo lỗi mà không mất dữ liệu đã nhập).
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
				// checkbox không được tick thì trình duyệt không gửi gì cả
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

// Defaults trả về params đầy đủ toàn bộ mặc định.
func (s *ParamsSchema) Defaults() map[string]any {
	p, _, _ := s.ParseForm(nil)
	return p
}

// ParseForm dựng params **đầy đủ** (mọi trường, đã điền mặc định cho chỗ bỏ trống) từ form.
// Lưu đầy đủ như worker.enqueue để sau này đổi mặc định không làm đổi nghĩa run cũ.
// Trả về lỗi theo từng trường cộng danh sách lỗi để hiển thị.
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
				// Bỏ trống: trường nullable thành null, còn lại lấy mặc định của hợp đồng.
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

// --- kiểm tra ------------------------------------------------------------------

// ValidateParams kiểm tra params theo hợp đồng, rồi thêm hai điều kiện chéo mà JSON Schema
// không diễn đạt được - đúng hai điều kiện solver/src/solver/params.py đang kiểm.
func (s *ParamsSchema) ValidateParams(params map[string]any) []string {
	// Đi qua một vòng JSON để giá trị đúng kiểu thư viện mong đợi (float64, map[string]any...).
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

// --- đọc params đã lưu ---------------------------------------------------------

// Values trải params JSON (cột schedule_runs.params) thành map "ga.pop_size" -> chuỗi, để hiển thị
// lại bằng Form theo đúng thứ tự và nhãn của hợp đồng. Trường boolean chỉ có mặt trong map khi
// bằng true, đúng quy ước checkbox của Form.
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
