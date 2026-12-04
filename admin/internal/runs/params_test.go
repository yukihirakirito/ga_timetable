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

// Các test này không cần database: chỉ đọc contracts/run_params.schema.json.

func paramsSchema(t *testing.T) *runs.ParamsSchema {
	t.Helper()
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatalf("gốc repo: %v", err)
	}
	s, err := runs.NewParamsSchema(runs.ParamsSchemaPath(root))
	if err != nil {
		t.Fatalf("NewParamsSchema: %v", err)
	}
	return s
}

// Form phải bám đúng hợp đồng: thêm tham số vào schema là nó tự hiện trên giao diện.
func TestFormBamTheoHopDong(t *testing.T) {
	s := paramsSchema(t)
	sections := s.Form(nil, nil)
	if len(sections) != 2 || sections[0].Name != "ga" || sections[1].Name != "weights" {
		t.Fatalf("các nhóm = %+v, muốn ga rồi weights", sections)
	}

	// Thứ tự trường phải đúng như trong file, không phải thứ tự ngẫu nhiên của map Go.
	var names []string
	for _, f := range sections[0].Fields {
		names = append(names, f.Name)
		if f.Label == "" {
			t.Errorf("%s: thiếu nhãn (description)", f.Key)
		}
		if f.Key != "ga."+f.Name {
			t.Errorf("%s: Key = %q", f.Name, f.Key)
		}
	}
	if got := strings.Join(names[:4], ","); got != "pop_size,generations,elite,tournament_k" {
		t.Errorf("thứ tự trường ga = %s", got)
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
		t.Errorf("local_search = %+v, muốn bool đang bật", f)
	}
	if f := byName["ga.time_limit"]; !f.Nullable || f.Value != "" {
		t.Errorf("time_limit = %+v, muốn nullable và trống", f)
	}
	if f := byName["ga.crossover_rate"]; f.Kind != "number" || f.Value != "0.8" {
		t.Errorf("crossover_rate = %+v", f)
	}
	if f := byName["weights.hard"]; f.Value != "10000" || !strings.HasPrefix(f.Range, "> 0") {
		t.Errorf("weights.hard = %+v", f)
	}
}

// Params luôn được lưu ở dạng đầy đủ, giống worker.enqueue, để đổi mặc định sau này không làm
// đổi nghĩa run cũ.
func TestParseFormLuonDayDuVaDienMacDinh(t *testing.T) {
	s := paramsSchema(t)
	params, fieldErrors, errs := s.ParseForm(nil)
	if len(errs) > 0 || len(fieldErrors) > 0 {
		t.Fatalf("mặc định mà vẫn lỗi: %v %v", errs, fieldErrors)
	}
	ga, ok := params["ga"].(map[string]any)
	if !ok {
		t.Fatalf("params[ga] = %T", params["ga"])
	}
	if len(ga) != 14 {
		t.Errorf("ga có %d trường, muốn 14", len(ga))
	}
	if ga["pop_size"] != 30 || ga["local_search"] != true || ga["crossover_rate"] != 0.8 {
		t.Errorf("mặc định ga sai: %v", ga)
	}
	if v, ok := ga["time_limit"]; !ok || v != nil {
		t.Errorf("time_limit = %v (có mặt: %v), muốn null", v, ok)
	}
	w := params["weights"].(map[string]any)
	if len(w) != 8 || w["hard"] != 10000.0 || w["S2"] != 5.0 {
		t.Errorf("mặc định weights sai: %v", w)
	}
	if errs := s.ValidateParams(params); len(errs) > 0 {
		t.Errorf("mặc định phải hợp lệ, nhưng: %v", errs)
	}

	// Ô bỏ trống thì lấy mặc định, không phải 0.
	params, _, errs = s.ParseForm(map[string]string{"ga.generations": "5", "ga.pop_size": "", "ga.local_search": "true"})
	if len(errs) > 0 {
		t.Fatalf("lỗi: %v", errs)
	}
	ga = params["ga"].(map[string]any)
	if ga["generations"] != 5 || ga["pop_size"] != 30 {
		t.Errorf("generations=%v pop_size=%v, muốn 5 và 30", ga["generations"], ga["pop_size"])
	}
}

// Checkbox không được tick thì trình duyệt không gửi gì cả: phải hiểu là false, không phải mặc định.
func TestParseFormHieuCheckboxKhongTick(t *testing.T) {
	s := paramsSchema(t)
	params, _, _ := s.ParseForm(map[string]string{"ga.generations": "5"})
	if ga := params["ga"].(map[string]any); ga["local_search"] != false {
		t.Errorf("local_search = %v, muốn false", ga["local_search"])
	}
}

func TestParseFormBatGiaTriKhongPhaiSo(t *testing.T) {
	s := paramsSchema(t)
	_, fieldErrors, errs := s.ParseForm(map[string]string{"ga.pop_size": "ba mươi", "weights.S1": "x"})
	if len(errs) != 2 {
		t.Errorf("lỗi = %v, muốn 2", errs)
	}
	if fieldErrors["ga.pop_size"] == "" || fieldErrors["weights.S1"] == "" {
		t.Errorf("lỗi theo trường = %v", fieldErrors)
	}
}

// Hai điều kiện chéo phải khớp solver/src/solver/params.py, nếu không Go cho tạo run mà worker
// lại đánh FAILED ngay.
func TestValidateParamsBatLoiNhuBenPython(t *testing.T) {
	s := paramsSchema(t)
	cases := []struct {
		name   string
		values map[string]string
		want   string
	}{
		{"pop_size dưới mức tối thiểu", map[string]string{"ga.pop_size": "1"}, "pop_size"},
		{"generations âm", map[string]string{"ga.generations": "-1"}, "generations"},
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
				t.Fatal("muốn có lỗi")
			}
			if !strings.Contains(strings.Join(errs, "\n"), c.want) {
				t.Errorf("lỗi không nhắc %q: %v", c.want, errs)
			}
		})
	}
}

// Trang chi tiết hiện lại params đã lưu, theo đúng thứ tự và nhãn của hợp đồng.
func TestValuesDocLaiParamsDaLuu(t *testing.T) {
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
		t.Error("local_search = false thì không được có trong map (quy ước checkbox)")
	}
	if _, ok := values["ga.time_limit"]; ok {
		t.Error("time_limit null thì không được có trong map")
	}

	byKey := map[string]runs.Field{}
	for _, sec := range s.Form(values, nil) {
		for _, f := range sec.Fields {
			byKey[f.Key] = f
		}
	}
	if f := byKey["ga.pop_size"]; f.Value != "12" {
		t.Errorf("pop_size hiện lại = %q", f.Value)
	}
	if f := byKey["ga.local_search"]; f.Checked {
		t.Error("local_search phải hiện là tắt")
	}
}

// Form sai thì trả lại đúng thứ người dùng vừa nhập, kèm lỗi của từng ô.
func TestFormGiuGiaTriVaLoiCuaTungO(t *testing.T) {
	s := paramsSchema(t)
	values := map[string]string{"ga.pop_size": "ba mươi"}
	sections := s.Form(values, map[string]string{"ga.pop_size": "phải là số nguyên"})
	for _, f := range sections[0].Fields {
		if f.Key != "ga.pop_size" {
			continue
		}
		if f.Value != "ba mươi" || f.Error == "" {
			t.Errorf("pop_size = %+v, muốn giữ giá trị cũ kèm lỗi", f)
		}
		return
	}
	t.Fatal("không tìm thấy trường ga.pop_size")
}

func TestNewParamsSchemaBaoLoiKhiThieuFile(t *testing.T) {
	if _, err := runs.NewParamsSchema(filepath.Join(os.TempDir(), "khong-co-file-nay.json")); err == nil {
		t.Fatal("muốn có lỗi khi thiếu hợp đồng params")
	}
}
