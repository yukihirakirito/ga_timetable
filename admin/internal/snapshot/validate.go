package snapshot

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// Bản Go của contracts/validate.py: JSON Schema cho cấu trúc, rồi kiểm tra chéo cho những ràng buộc
// phải nhìn nhiều object cùng lúc. Hai bản phải báo cùng một tập lỗi trên cùng một snapshot;
// Go chạy trước khi tạo job để người dùng thấy lỗi ngay, Python chạy lại khi worker nạp snapshot.

const periodsPerCredit = 15

// schemaID là $id khai báo trong chính file schema.
const schemaID = "https://ga-timetable.local/contracts/input_snapshot.schema.json"

type Validator struct {
	schema *jsonschema.Schema
}

// SchemaPath là đường dẫn tới hợp đồng dùng chung với Python. Không nhúng bằng go:embed vì file
// nằm ngoài module admin/; giữ một bản duy nhất ở contracts/ quan trọng hơn là binary tự chứa.
func SchemaPath(repoRoot string) string {
	return filepath.Join(repoRoot, "contracts", "input_snapshot.schema.json")
}

func NewValidator(schemaPath string) (*Validator, error) {
	f, err := os.Open(schemaPath)
	if err != nil {
		return nil, fmt.Errorf("mở JSON Schema: %w", err)
	}
	defer func() { _ = f.Close() }()

	doc, err := jsonschema.UnmarshalJSON(f)
	if err != nil {
		return nil, fmt.Errorf("đọc JSON Schema: %w", err)
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat() // bật kiểm tra format date / date-time như FormatChecker bên Python
	if err := c.AddResource(schemaID, doc); err != nil {
		return nil, fmt.Errorf("nạp JSON Schema: %w", err)
	}
	schema, err := c.Compile(schemaID)
	if err != nil {
		return nil, fmt.Errorf("biên dịch JSON Schema: %w", err)
	}
	return &Validator{schema: schema}, nil
}

// Validate trả về danh sách lỗi; rỗng nghĩa là hợp lệ. Cấu trúc sai thì dừng luôn, không kiểm tra
// chéo nữa (giống validate.py: kiểm tra chéo trên dữ liệu méo chỉ sinh lỗi rác).
func (v *Validator) Validate(s *Snapshot) []string {
	if errs := v.schemaErrors(s); len(errs) > 0 {
		return errs
	}
	return SemanticErrors(s)
}

func (v *Validator) schemaErrors(s *Snapshot) []string {
	raw, err := json.Marshal(s)
	if err != nil {
		return []string{"schema: không chuyển được snapshot sang JSON: " + err.Error()}
	}
	var inst any
	if err := json.Unmarshal(raw, &inst); err != nil {
		return []string{"schema: JSON sinh ra không đọc lại được: " + err.Error()}
	}
	err = v.schema.Validate(inst)
	if err == nil {
		return nil
	}
	var ve *jsonschema.ValidationError
	if !asValidationError(err, &ve) {
		return []string{"schema: " + err.Error()}
	}
	out := collectLeaves(ve, nil)
	sort.Strings(out)
	return out
}

func asValidationError(err error, target **jsonschema.ValidationError) bool {
	ve, ok := err.(*jsonschema.ValidationError)
	if ok {
		*target = ve
	}
	return ok
}

// collectLeaves lấy các lỗi lá (lỗi cụ thể nhất) kèm vị trí trong snapshot, cho ra thông báo
// cùng dạng với validate.py: "schema: /sections/3/size: ...".
func collectLeaves(e *jsonschema.ValidationError, out []string) []string {
	if len(e.Causes) == 0 {
		p := message.NewPrinter(language.English)
		return append(out, fmt.Sprintf("schema: /%s: %s",
			strings.Join(e.InstanceLocation, "/"), e.ErrorKind.LocalizedString(p)))
	}
	for _, c := range e.Causes {
		out = collectLeaves(c, out)
	}
	return out
}

// SemanticErrors kiểm tra những ràng buộc JSON Schema không diễn đạt được.
func SemanticErrors(s *Snapshot) []string {
	var errs []string
	errs = append(errs, semesterErrors(s)...)

	shifts := append([]Shift(nil), s.TimeGrid.Shifts...)
	sort.Slice(shifts, func(i, j int) bool { return shifts[i].FirstPeriod < shifts[j].FirstPeriod })
	maxShift := 0
	for i, sh := range shifts {
		if sh.FirstPeriod > sh.LastPeriod {
			errs = append(errs, fmt.Sprintf("time_grid: ca %s có first_period > last_period", sh.Code))
		}
		if n := sh.LastPeriod - sh.FirstPeriod + 1; n > maxShift {
			maxShift = n
		}
		if i > 0 && shifts[i-1].LastPeriod >= sh.FirstPeriod {
			errs = append(errs, fmt.Sprintf("time_grid: ca %s chồng ca %s", shifts[i-1].Code, sh.Code))
		}
	}

	_, e := index(s.Rooms, "rooms", func(r Room) (int, string) { return r.ID, r.Code })
	errs = append(errs, e...)
	_, e = index(s.Lecturers, "lecturers", func(l Lecturer) (int, string) { return l.ID, l.Code })
	errs = append(errs, e...)
	subjects, e := index(s.Subjects, "subjects", func(x Subject) (int, string) { return x.ID, x.Code })
	errs = append(errs, e...)
	classes, e := index(s.Classes, "classes", func(c Class) (int, string) { return c.ID, c.Code })
	errs = append(errs, e...)
	sections, e := index(s.Sections, "sections", func(x Section) (int, string) { return x.ID, "" })
	errs = append(errs, e...)

	for _, lec := range s.Lecturers {
		for _, sid := range lec.SubjectIDs {
			if _, ok := subjects[sid]; !ok {
				errs = append(errs, fmt.Sprintf("lecturer %s: subject_id %d không tồn tại", lec.Code, sid))
			}
		}
		for kind, ranges := range map[string][]TimeRange{"unavailable": lec.Unavailable, "preferred": lec.Preferred} {
			for _, r := range ranges {
				if r.PeriodFrom > r.PeriodTo {
					errs = append(errs, fmt.Sprintf("lecturer %s: %s có period_from > period_to", lec.Code, kind))
				}
			}
		}
	}

	// Môn nào có giảng viên dạy được
	taught := map[int]bool{}
	for _, lec := range s.Lecturers {
		for _, sid := range lec.SubjectIDs {
			taught[sid] = true
		}
	}

	seenPairs := map[[2]int]bool{}
	for _, sec := range s.Sections {
		tag := fmt.Sprintf("section %d", sec.ID)
		_, hasClass := classes[sec.ClassID]
		sub, hasSubject := subjects[sec.SubjectID]
		if !hasClass {
			errs = append(errs, fmt.Sprintf("%s: class_id %d không tồn tại", tag, sec.ClassID))
		}
		if !hasSubject {
			errs = append(errs, fmt.Sprintf("%s: subject_id %d không tồn tại", tag, sec.SubjectID))
		}
		pair := [2]int{sec.ClassID, sec.SubjectID}
		if seenPairs[pair] {
			errs = append(errs, fmt.Sprintf("%s: lớp %d học môn %d hai lần", tag, pair[0], pair[1]))
		}
		seenPairs[pair] = true
		if !hasSubject {
			continue
		}

		if want := periodsPerCredit * sub.Credits; sec.TotalPeriods != want {
			errs = append(errs, fmt.Sprintf("%s: total_periods %d != 15 x %d TC", tag, sec.TotalPeriods, sub.Credits))
		}
		if want := ceilDiv(sec.TotalPeriods, sec.PeriodsPerSession); sec.TotalSessions != want {
			errs = append(errs, fmt.Sprintf("%s: total_sessions phải = ceil(%d/%d)",
				tag, sec.TotalPeriods, sec.PeriodsPerSession))
		}
		if last := sec.TotalPeriods - (sec.TotalSessions-1)*sec.PeriodsPerSession; last < 2 {
			errs = append(errs, fmt.Sprintf("%s: buổi cuối chỉ còn %d tiết (< 2)", tag, last))
		}
		if sub.Credits >= 4 && sec.PeriodsPerSession < 3 {
			errs = append(errs, fmt.Sprintf("%s: môn >= 4 TC phải có >= 3 tiết/buổi", tag))
		}
		if sec.PeriodsPerSession > maxShift {
			errs = append(errs, fmt.Sprintf("%s: buổi %d tiết dài hơn ca dài nhất", tag, sec.PeriodsPerSession))
		}
		if weeks := ceilDiv(sec.TotalSessions, sec.SessionsPerWeek); weeks > s.Semester.StudyWeeks {
			errs = append(errs, fmt.Sprintf("%s: cần %d tuần > %d tuần học (H9)",
				tag, weeks, s.Semester.StudyWeeks))
		}

		// Thiếu giảng viên hoặc phòng thì bài toán vô nghiệm ngay, không cần chạy GA
		if !taught[sub.ID] {
			errs = append(errs, fmt.Sprintf("%s: không giảng viên nào dạy được môn %s", tag, sub.Code))
		}
		fits := false
		for _, r := range s.Rooms {
			if r.RoomType == sub.RoomType && r.Capacity >= sec.Size {
				fits = true
				break
			}
		}
		if !fits {
			errs = append(errs, fmt.Sprintf("%s: không có phòng %s chứa được %d SV", tag, sub.RoomType, sec.Size))
		}
	}
	return append(errs, studentGroupErrors(s, classes, sections)...)
}

func semesterErrors(s *Snapshot) []string {
	var errs []string
	sem := s.Semester
	start, err := time.Parse(dateLayout, sem.StartDate)
	if err != nil {
		return []string{"semester: start_date không đọc được: " + err.Error()}
	}
	end, err := time.Parse(dateLayout, sem.EndDate)
	if err != nil {
		return []string{"semester: end_date không đọc được: " + err.Error()}
	}
	if start.Weekday() != time.Monday {
		errs = append(errs, "semester: start_date phải là Thứ 2")
	}
	minEnd := start.AddDate(0, 0, (sem.StudyWeeks+sem.ExamWeeks)*7-2)
	if end.Before(minEnd) {
		errs = append(errs, fmt.Sprintf("semester: end_date phải >= %s", minEnd.Format(dateLayout)))
	}
	for _, h := range sem.Holidays {
		d, err := time.Parse(dateLayout, h.Date)
		if err != nil {
			errs = append(errs, fmt.Sprintf("semester: ngày lễ %s không đọc được", h.Date))
			continue
		}
		if d.Before(start) || d.After(end) {
			errs = append(errs, fmt.Sprintf("semester: ngày lễ %s nằm ngoài học kỳ", h.Date))
		}
	}
	return errs
}

// studentGroupErrors: nhóm sinh viên học thêm (H10) và sĩ số lớp-môn = sĩ số lớp + số SV học thêm.
func studentGroupErrors(s *Snapshot, classes map[int]Class, sections map[int]Section) []string {
	var errs []string

	ownSubjects := map[int]map[int]bool{} // lớp -> tập môn lớp đang học
	for _, sec := range s.Sections {
		if ownSubjects[sec.ClassID] == nil {
			ownSubjects[sec.ClassID] = map[int]bool{}
		}
		ownSubjects[sec.ClassID][sec.SubjectID] = true
	}

	extraStudents := map[int]int{}      // lớp-môn -> số SV học thêm
	withExtras := map[int]int{}         // lớp -> số SV có học thêm
	seen := map[string]bool{}           // (lớp, tập lớp-môn học thêm) đã gặp
	classOrder := make([]int, 0)        // giữ thứ tự để thông báo lỗi ổn định

	for i, g := range s.StudentGroups {
		tag := fmt.Sprintf("student_group %d (lớp %d)", i, g.ClassID)
		if _, ok := classes[g.ClassID]; !ok {
			errs = append(errs, fmt.Sprintf("%s: class_id %d không tồn tại", tag, g.ClassID))
			continue
		}
		sorted := append([]int(nil), g.ExtraSectionIDs...)
		sort.Ints(sorted)
		key := fmt.Sprintf("%d|%v", g.ClassID, sorted)
		if seen[key] {
			errs = append(errs, tag+": trùng nhóm khác cùng lớp, cùng tập lớp-môn học thêm (phải gộp lại)")
		}
		seen[key] = true
		if _, ok := withExtras[g.ClassID]; !ok {
			classOrder = append(classOrder, g.ClassID)
		}
		withExtras[g.ClassID] += g.Students

		extraSubjects := map[int]bool{}
		for _, sid := range g.ExtraSectionIDs {
			sec, ok := sections[sid]
			if !ok {
				errs = append(errs, fmt.Sprintf("%s: lớp-môn học thêm %d không tồn tại", tag, sid))
				continue
			}
			if sec.ClassID == g.ClassID {
				errs = append(errs, fmt.Sprintf("%s: lớp-môn %d thuộc chính lớp của nhóm, không phải học thêm", tag, sid))
			} else if ownSubjects[g.ClassID][sec.SubjectID] {
				errs = append(errs, fmt.Sprintf("%s: lớp-môn %d trùng môn %d mà lớp đang học", tag, sid, sec.SubjectID))
			}
			if extraSubjects[sec.SubjectID] {
				errs = append(errs, fmt.Sprintf("%s: học thêm môn %d hai lần", tag, sec.SubjectID))
			}
			extraSubjects[sec.SubjectID] = true
			extraStudents[sid] += g.Students
		}
	}

	for _, cid := range classOrder {
		if cls := classes[cid]; withExtras[cid] > cls.Size {
			errs = append(errs, fmt.Sprintf("class %s: %d sinh viên có học thêm > sĩ số lớp %d",
				cls.Code, withExtras[cid], cls.Size))
		}
	}
	for _, sec := range s.Sections {
		cls, ok := classes[sec.ClassID]
		if !ok {
			continue
		}
		if want := cls.Size + extraStudents[sec.ID]; sec.Size != want {
			errs = append(errs, fmt.Sprintf("section %d: size %d != sĩ số lớp %d + %d SV học thêm",
				sec.ID, sec.Size, cls.Size, extraStudents[sec.ID]))
		}
	}
	return errs
}

func index[T any](items []T, name string, key func(T) (int, string)) (map[int]T, []string) {
	var errs []string
	out := make(map[int]T, len(items))
	codes := map[string]bool{}
	dupCode := false
	for _, it := range items {
		id, code := key(it)
		if _, ok := out[id]; ok {
			errs = append(errs, fmt.Sprintf("%s: trùng id %d", name, id))
		}
		out[id] = it
		if code != "" {
			if codes[code] {
				dupCode = true
			}
			codes[code] = true
		}
	}
	if dupCode {
		errs = append(errs, name+": trùng code")
	}
	return out, errs
}

func ceilDiv(a, b int) int {
	if b == 0 {
		return 0
	}
	return (a + b - 1) / b
}
