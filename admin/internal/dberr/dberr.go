// Package dberr turns PostgreSQL constraint errors into Vietnamese messages that can be attached
// to form fields.
//
// Errors are looked up by constraint name, never by message text: PostgreSQL localizes its
// messages through lc_messages, while constraint names are fixed by the migrations.
//
// The caller says whether it was saving or deleting, because a foreign key means opposite things
// in the two directions. subjects_department_id_fkey on save means the department does not exist;
// on delete it means the department still has subjects. The error alone cannot tell them apart:
// on delete PostgreSQL reports the child table.
//
// A constraint missing from the table falls back to a generic message by SQLSTATE that names the
// constraint. The tests trigger every constraint on a real database, so a migration that renames
// one fails the tests instead of silently falling back.
package dberr

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// Message is a translated error. Field is the form field it belongs to (the column name); empty
// means it concerns the whole record.
type Message struct {
	Field string
	Text  string
}

func (m *Message) Error() string { return m.Text }

// rule translates one constraint. save and del are its meanings when saving and when deleting;
// a constraint that can only fail one way leaves the other empty.
type rule struct {
	field string
	save  string
	del   string
}

// Save translates an error from INSERT or UPDATE. It returns nil for errors it does not
// recognize, which the caller should treat as system errors.
func Save(err error) *Message { return translate(err, false) }

// Delete translates an error from DELETE.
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
				// a failed delete concerns the record, not a field
				field = ""
			}
			return &Message{Field: field, Text: text}
		}
	}

	// Not in the table: fall back to the SQLSTATE, naming the constraint so it can be traced.
	switch pg.Code {
	case "23502": // not_null_violation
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
	case "22P02", "22003": // invalid_text_representation, numeric_value_out_of_range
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

// rules is keyed by the constraint names in db/migrations.
//
// Constraints declared without a name get one from PostgreSQL: <table>_pkey, <table>_<column>_key
// for UNIQUE, <table>_<column>_fkey, and <table>_<column>_check for a single-column CHECK. Those
// generated names are as stable as explicit ones.
var rules = map[string]rule{
	// unique keys and primary keys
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

	// foreign keys: "does not exist" on save, "still in use" on delete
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
	// lecturer_subjects, lecturer_slots, curriculum_items and extra_enrollments are ON DELETE
	// CASCADE, so deleting the parent never fails on them. Warning about the cascade is the job of
	// the delete confirmation page.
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

	// Result tables block deleting a room or lecturer used by a stored schedule. This is the most
	// confusing error for users, so the message says what to do. template_sessions has no
	// lecturer_id: the lecturer of a section lives in section_assignments.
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

	// Migration 000005 made these three RESTRICT instead of CASCADE, so deleting a section that a
	// finished run covers no longer wipes part of that schedule in silence. All three carry the same
	// text on purpose: whichever one fires is up to trigger order, so the user must not get a
	// different sentence depending on which table Postgres happened to check first.
	"section_assignments_section_id_fkey": {
		del: "Không xoá được lớp-môn này: đã có lần chạy lịch xếp cho nó (xoá lần chạy đó trước)",
	},
	"template_sessions_section_id_fkey": {
		del: "Không xoá được lớp-môn này: đã có lần chạy lịch xếp cho nó (xoá lần chạy đó trước)",
	},
	"calendar_sessions_section_id_fkey": {
		del: "Không xoá được lớp-môn này: đã có lần chạy lịch xếp cho nó (xoá lần chạy đó trước)",
	},

	// CHECK constraints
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

	// semester tables, listed now so the table covers every constraint
	"semester_classes_pkey":              {field: "class_id", save: "Lớp này đã nằm trong học kỳ"},
	"semester_holidays_pkey":             {field: "date", save: "Ngày lễ này đã có trong học kỳ"},
	"course_sections_uq":                 {field: "subject_id", save: "Lớp này đã có lớp-môn của môn đó"},
	"semester_holidays_semester_id_fkey": {field: "semester_id", save: "Học kỳ không tồn tại (có thể vừa bị xoá)"},
	"semester_classes_semester_id_fkey":  {field: "semester_id", save: "Học kỳ không tồn tại (có thể vừa bị xoá)"},
	// Sections are generated from semester_classes, so this fires only when a class leaves the
	// semester while its sections are being generated. Removing the class never fails on this key:
	// it cascades to the sections, and what can block it is the RESTRICT keys of the result tables.
	"course_sections_semester_class_fk": {field: "class_id", save: "Lớp này không còn nằm trong học kỳ"},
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

// Known lists the constraints in the table. Tests use it to check coverage.
func Known() []string {
	out := make([]string, 0, len(rules))
	for name := range rules {
		out = append(out, name)
	}
	return out
}

// Rule returns the two messages of a constraint, for tests.
func Rule(constraint string) (save, del string, ok bool) {
	r, ok := rules[constraint]
	return r.save, r.del, ok
}
