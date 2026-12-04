// Package dberr đổi lỗi của PostgreSQL thành thông báo tiếng Việt gắn được vào ô nhập trên form.
//
// Tương đương chỗ Laravel bắt QueryException rồi đọc $e->errorInfo[0], nhưng khác hai điểm:
//
//   - tra theo **tên ràng buộc** (`PgError.ConstraintName`) chứ không dò chuỗi thông báo của
//     PostgreSQL: thông báo đổi theo lc_messages, tên ràng buộc thì do migration quyết định;
//   - **hướng** của lỗi khoá ngoại do bên gọi cho biết (Save hay Delete) chứ không suy từ nội dung
//     lỗi. Cùng một ràng buộc subjects_department_id_fkey có hai nghĩa trái nhau: lúc lưu là "khoa
//     không tồn tại", lúc xoá là "còn môn học thuộc khoa này".
//
// Tên ràng buộc nào chưa có trong bảng thì trả về thông báo chung chung kèm tên đó, để còn lần ra
// được. Test trong package này cố tình gây **từng** lỗi trên PostgreSQL thật rồi đối chiếu, nên
// migration đổi tên ràng buộc là test đỏ ngay chứ không âm thầm rơi về thông báo chung.
package dberr

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// Message là lỗi đã dịch. Field là tên ô nhập trên form (trùng tên cột), rỗng nghĩa là lỗi của cả
// bản ghi chứ không của riêng ô nào.
type Message struct {
	Field string
	Text  string
}

func (m *Message) Error() string { return m.Text }

// rule là cách dịch một ràng buộc. save và del là hai nghĩa của cùng một ràng buộc theo hướng
// thao tác; ràng buộc nào chỉ có một hướng thì bỏ trống hướng kia.
type rule struct {
	field string
	save  string
	del   string
}

// Save dịch lỗi của INSERT/UPDATE. Trả nil nếu err không phải lỗi PostgreSQL mà ta nhận ra được
// (bên gọi cứ coi như lỗi hệ thống).
func Save(err error) *Message { return translate(err, false) }

// Delete dịch lỗi của DELETE. Tách khỏi Save vì lỗi khoá ngoại lúc xoá có nghĩa ngược lại.
func Delete(err error) *Message { return translate(err, true) }

func translate(err error, del bool) *Message {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return nil
	}

	if r, ok := rules[pg.ConstraintName]; ok {
		text := r.save
		if del {
			text = r.del
		}
		if text != "" {
			field := r.field
			if del {
				// Lỗi lúc xoá không thuộc ô nhập nào: nó là lỗi của cả bản ghi.
				field = ""
			}
			return &Message{Field: field, Text: text}
		}
	}

	// Chưa có trong bảng: dịch theo mã SQLSTATE để người dùng vẫn đọc được, kèm tên ràng buộc
	// cho người sửa code lần ra.
	switch pg.Code {
	case "23502": // not_null_violation - ô bắt buộc bị bỏ trống
		return &Message{Field: pg.ColumnName, Text: "Ô này không được để trống"}
	case "23505": // unique_violation
		return &Message{Text: with("Giá trị này đã tồn tại", pg.ConstraintName)}
	case "23503": // foreign_key_violation
		if del {
			return &Message{Text: with("Không xoá được vì dữ liệu khác còn tham chiếu tới dòng này", pg.ConstraintName)}
		}
		return &Message{Text: with("Giá trị tham chiếu tới một dòng không tồn tại", pg.ConstraintName)}
	case "23514": // check_violation
		return &Message{Text: with("Dữ liệu không thoả điều kiện của bảng", pg.ConstraintName)}
	case "22P02", "22003": // sai định dạng số / vượt khoảng kiểu số
		return &Message{Text: "Giá trị nhập không phải số hợp lệ"}
	}
	return nil
}

func with(text, constraint string) string {
	if constraint == "" {
		return text
	}
	return fmt.Sprintf("%s (ràng buộc %s)", text, constraint)
}

// rules: bảng dịch, khoá là tên ràng buộc trong db/migrations.
//
// PostgreSQL tự đặt tên cho ràng buộc không khai báo CONSTRAINT: khoá chính `<bảng>_pkey`,
// UNIQUE `<bảng>_<cột>_key`, khoá ngoại `<bảng>_<cột>_fkey`, CHECK trên một cột
// `<bảng>_<cột>_check`. Những tên tự đặt đó cũng ổn định như tên mình khai báo.
var rules = map[string]rule{
	// --- trùng mã (UNIQUE / khoá chính) ----------------------------------------
	"departments_code_key":     {field: "code", save: "Mã khoa này đã có"},
	"majors_code_key":          {field: "code", save: "Mã ngành này đã có"},
	"subjects_code_key":        {field: "code", save: "Mã môn này đã có"},
	"rooms_code_key":           {field: "code", save: "Mã phòng này đã có"},
	"lecturers_code_key":       {field: "code", save: "Mã giảng viên này đã có"},
	"student_classes_code_key": {field: "code", save: "Mã lớp này đã có"},
	"students_code_key":        {field: "code", save: "Mã sinh viên này đã có"},
	"room_types_pkey":          {field: "code", save: "Mã loại phòng này đã có"},
	"credit_rules_pkey":        {field: "credits", save: "Đã có dòng quy đổi cho số tín chỉ này"},
	"lecturer_subjects_pkey":   {field: "subject_id", save: "Giảng viên này đã được gán môn đó"},
	"curriculum_items_pkey":    {field: "subject_id", save: "Kỳ này của ngành đã có môn đó"},
	"extra_enrollments_pkey":   {field: "section_id", save: "Sinh viên này đã học thêm lớp-môn đó"},
	"semesters_name_key":       {field: "name", save: "Tên học kỳ này đã có"},

	// --- khoá ngoại: lưu thì "không tồn tại", xoá thì "còn bị dùng" -------------
	"subjects_department_id_fkey": {
		field: "department_id",
		save:  "Khoa không tồn tại",
		del:   "Không xoá được khoa này: còn môn học thuộc khoa",
	},
	"subjects_credits_fkey": {
		field: "credits",
		save:  "Chưa có dòng quy đổi cho số tín chỉ này — thêm ở mục Quy đổi tín chỉ trước",
		del:   "Không xoá được dòng quy đổi: còn môn học dùng số tín chỉ này",
	},
	"subjects_room_type_fkey": {
		field: "room_type",
		save:  "Loại phòng không tồn tại",
		del:   "Không xoá được loại phòng: còn môn học cần loại phòng này",
	},
	"rooms_room_type_fkey": {
		field: "room_type",
		save:  "Loại phòng không tồn tại",
		del:   "Không xoá được loại phòng: còn phòng thuộc loại này",
	},
	"lecturers_department_id_fkey": {
		field: "department_id",
		save:  "Khoa không tồn tại",
		del:   "Không xoá được khoa này: còn giảng viên thuộc khoa",
	},
	"student_classes_major_id_fkey": {
		field: "major_id",
		save:  "Ngành không tồn tại",
		del:   "Không xoá được ngành này: còn lớp thuộc ngành",
	},
	"students_class_id_fkey": {
		field: "class_id",
		save:  "Lớp không tồn tại",
		del:   "Không xoá được lớp này: còn sinh viên trong lớp",
	},
	// lecturer_subjects, lecturer_slots, curriculum_items, extra_enrollments đều ON DELETE CASCADE,
	// nên hướng xoá không sinh lỗi: xoá giảng viên/môn là mất luôn các dòng đó. Việc cảnh báo
	// "xoá cái này kéo theo n dòng khác" là của trang xác nhận xoá, không phải của bảng dịch lỗi.
	"lecturer_subjects_lecturer_id_fkey": {field: "lecturer_id", save: "Giảng viên không tồn tại"},
	"lecturer_subjects_subject_id_fkey":  {field: "subject_id", save: "Môn học không tồn tại"},
	"lecturer_slots_lecturer_id_fkey":    {field: "lecturer_id", save: "Giảng viên không tồn tại"},
	"curriculum_items_major_id_fkey":     {field: "major_id", save: "Ngành không tồn tại"},
	"curriculum_items_subject_id_fkey": {
		field: "subject_id",
		save:  "Môn học không tồn tại",
		del:   "Không xoá được môn này: môn còn nằm trong chương trình đào tạo",
	},
	"extra_enrollments_section_id_fkey": {field: "section_id", save: "Lớp-môn không tồn tại"},
	"extra_enrollments_student_id_fkey": {field: "student_id", save: "Sinh viên không tồn tại"},
	"course_sections_subject_id_fkey": {
		field: "subject_id",
		save:  "Môn học không tồn tại",
		del:   "Không xoá được môn này: còn lớp-môn của môn trong học kỳ",
	},
	"semester_classes_class_id_fkey": {
		field: "class_id",
		save:  "Lớp không tồn tại",
		del:   "Không xoá được lớp này: lớp còn được xếp vào một học kỳ",
	},

	// Khoá ngoại từ bảng kết quả về danh mục: xoá phòng / giảng viên đang nằm trong một lịch
	// đã lưu thì bị chặn. Đây là lỗi dễ gây hoang mang nhất nên nói rõ cách xử lý.
	// template_sessions không có cột lecturer_id: tuần mẫu chỉ giữ phòng, giảng viên nằm ở
	// section_assignments (một lớp-môn một giảng viên cho cả kỳ).
	"section_assignments_lecturer_id_fkey": {
		del: "Không xoá được giảng viên này: còn lịch đã xếp phân công cho giảng viên (xoá lần chạy đó trước)",
	},
	"calendar_sessions_lecturer_id_fkey": {
		del: "Không xoá được giảng viên này: còn lịch đã xếp dùng giảng viên (xoá lần chạy đó trước)",
	},
	"template_sessions_room_id_fkey": {
		del: "Không xoá được phòng này: còn lịch đã xếp dùng phòng (xoá lần chạy đó trước)",
	},
	"calendar_sessions_room_id_fkey": {
		del: "Không xoá được phòng này: còn lịch đã xếp dùng phòng (xoá lần chạy đó trước)",
	},

	// --- CHECK: điều kiện trên một dòng ----------------------------------------
	"rooms_capacity_check":                 {field: "capacity", save: "Sức chứa phải lớn hơn 0"},
	"lecturers_max_periods_per_week_check": {field: "max_periods_per_week", save: "Tải tối đa phải từ 1 đến 72 tiết mỗi tuần"},
	"curriculum_items_term_no_check":       {field: "term_no", save: "Kỳ đào tạo phải từ 1 trở lên"},
	"credit_rules_credits_check":           {field: "credits", save: "Số tín chỉ phải từ 1 đến 5"},
	"credit_rules_periods_per_session_check": {
		field: "periods_per_session",
		save:  "Số tiết mỗi buổi phải từ 2 đến 5",
	},
	"credit_rules_sessions_per_week_check": {
		field: "sessions_per_week",
		save:  "Số buổi mỗi tuần phải từ 1 đến 6",
	},
	"credit_rules_min_length_ck": {
		field: "periods_per_session",
		save:  "Môn từ 4 tín chỉ trở lên phải học ít nhất 3 tiết mỗi buổi",
	},
	"credit_rules_last_session_ck": {
		field: "periods_per_session",
		save:  "Chia không hết: buổi cuối chỉ còn 1 tiết, mỗi buổi phải từ 2 tiết trở lên",
	},
	"credit_rules_fits_term_ck": {
		field: "sessions_per_week",
		save:  "Với số tiết và số buổi này thì môn học không hết trong 15 tuần của học kỳ",
	},
	"lecturer_slots_day_check":         {field: "day", save: "Thứ phải từ Thứ 2 đến Thứ 7"},
	"lecturer_slots_period_from_check": {field: "period_from", save: "Tiết bắt đầu phải từ 1 đến 12"},
	"lecturer_slots_period_to_check":   {field: "period_to", save: "Tiết kết thúc phải từ 1 đến 12"},
	"lecturer_slots_kind_check":        {field: "kind", save: "Loại khung giờ chỉ có thể là bận hoặc ưu tiên"},
	"lecturer_slots_range_ck": {
		field: "period_to",
		save:  "Tiết kết thúc phải lớn hơn hoặc bằng tiết bắt đầu",
	},

	// --- học kỳ: dùng từ mốc G5, để sẵn ở đây cho bảng dịch đủ theo bảng -------
	"semester_classes_pkey":  {field: "class_id", save: "Lớp này đã nằm trong học kỳ"},
	"semester_holidays_pkey": {field: "date", save: "Ngày lễ này đã có trong học kỳ"},
	"course_sections_uq":     {field: "subject_id", save: "Lớp này đã có lớp-môn của môn đó"},
	"semester_classes_term_no_check": {
		field: "term_no",
		save:  "Kỳ đào tạo phải từ 1 trở lên",
	},
	"semesters_study_weeks_check": {field: "study_weeks", save: "Số tuần học phải lớn hơn 0"},
	"semesters_exam_weeks_check":  {field: "exam_weeks", save: "Số tuần thi không được âm"},
	"semesters_start_monday_ck": {
		field: "start_date",
		save:  "Học kỳ phải bắt đầu vào Thứ 2, vì tuần mẫu của lịch tính từ Thứ 2",
	},
	"semesters_length_ck": {
		field: "end_date",
		save:  "Khoảng ngày của học kỳ quá ngắn cho số tuần học cộng số tuần thi",
	},
}

// Known cho test biết bảng dịch có những ràng buộc nào.
func Known() []string {
	out := make([]string, 0, len(rules))
	for name := range rules {
		out = append(out, name)
	}
	return out
}

// Rule trả về hai thông báo của một ràng buộc, cho test đối chiếu.
func Rule(constraint string) (save, del string, ok bool) {
	r, ok := rules[constraint]
	return r.save, r.del, ok
}
