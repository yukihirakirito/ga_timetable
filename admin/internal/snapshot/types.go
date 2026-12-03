// Package snapshot dựng và kiểm tra input_snapshot 2.0 - ranh giới duy nhất giữa web quản trị (Go)
// và solver (Python). Xem contracts/README.md và contracts/input_snapshot.schema.json.
//
// Khi tạo job, toàn bộ đầu vào được đóng băng vào schedule_runs.input_snapshot; solver chỉ đọc
// snapshot, không truy vấn bảng danh mục. Mọi giá trị suy ra từ tín chỉ do Go tính sẵn.
package snapshot

// Version là giá trị schema_version mà Go sinh ra. Đổi cấu trúc thì tăng ở đây lẫn trong
// contracts/input_snapshot.schema.json và solver/src/solver/problem.py.
const Version = "2.0"

// Thứ tự trường được giữ đúng như trong JSON Schema để JSON sinh ra dễ so sánh với
// db/seeds/*.snapshot.json bằng mắt lẫn bằng diff.
type Snapshot struct {
	SchemaVersion string         `json:"schema_version"`
	GeneratedAt   string         `json:"generated_at"`
	Semester      Semester       `json:"semester"`
	TimeGrid      TimeGrid       `json:"time_grid"`
	Rooms         []Room         `json:"rooms"`
	Lecturers     []Lecturer     `json:"lecturers"`
	Subjects      []Subject      `json:"subjects"`
	Classes       []Class        `json:"classes"`
	Sections      []Section      `json:"sections"`
	StudentGroups []StudentGroup `json:"student_groups"`
}

type Semester struct {
	ID         int       `json:"id"`
	Name       string    `json:"name"`
	StartDate  string    `json:"start_date"` // YYYY-MM-DD, luôn là Thứ 2
	EndDate    string    `json:"end_date"`
	StudyWeeks int       `json:"study_weeks"`
	ExamWeeks  int       `json:"exam_weeks"`
	Holidays   []Holiday `json:"holidays"`
}

type Holiday struct {
	Date string `json:"date"`
	Name string `json:"name"`
}

// TimeGrid là hằng số của bài toán (12 tiết/ngày, 6 ngày/tuần, 2 ca), không lấy từ DB.
// Đưa vào snapshot để solver không phải hard-code ranh giới ca (H8).
type TimeGrid struct {
	DaysPerWeek   int     `json:"days_per_week"`
	PeriodsPerDay int     `json:"periods_per_day"`
	Shifts        []Shift `json:"shifts"`
}

type Shift struct {
	Code        string `json:"code"`
	FirstPeriod int    `json:"first_period"`
	LastPeriod  int    `json:"last_period"`
}

// DefaultTimeGrid khớp bảng tiết trong docs/decisions.md §3.
func DefaultTimeGrid() TimeGrid {
	return TimeGrid{
		DaysPerWeek:   6,
		PeriodsPerDay: 12,
		Shifts: []Shift{
			{Code: "MORNING", FirstPeriod: 1, LastPeriod: 6},
			{Code: "AFTERNOON", FirstPeriod: 7, LastPeriod: 12},
		},
	}
}

type Room struct {
	ID       int    `json:"id"`
	Code     string `json:"code"`
	RoomType string `json:"room_type"`
	Capacity int    `json:"capacity"`
}

type Lecturer struct {
	ID                int         `json:"id"`
	Code              string      `json:"code"`
	MaxPeriodsPerWeek int         `json:"max_periods_per_week"`
	SubjectIDs        []int       `json:"subject_ids"`
	Unavailable       []TimeRange `json:"unavailable"` // H5
	Preferred         []TimeRange `json:"preferred"`   // S5
}

type TimeRange struct {
	Day        int `json:"day"` // 1 = Thứ 2 ... 6 = Thứ 7
	PeriodFrom int `json:"period_from"`
	PeriodTo   int `json:"period_to"`
}

type Subject struct {
	ID       int    `json:"id"`
	Code     string `json:"code"`
	Credits  int    `json:"credits"`
	RoomType string `json:"room_type"`
}

type Class struct {
	ID     int    `json:"id"`
	Code   string `json:"code"`
	TermNo int    `json:"term_no"`
	Size   int    `json:"size"` // đếm từ bảng students
}

type Section struct {
	ID                int `json:"id"`
	ClassID           int `json:"class_id"`
	SubjectID         int `json:"subject_id"`
	TotalPeriods      int `json:"total_periods"`
	PeriodsPerSession int `json:"periods_per_session"`
	SessionsPerWeek   int `json:"sessions_per_week"`
	TotalSessions     int `json:"total_sessions"`
	Size              int `json:"size"` // sĩ số lớp + số sinh viên học thêm
}

// StudentGroup: `Students` sinh viên của lớp `ClassID` học toàn bộ lớp-môn của lớp mình, cộng
// các lớp-môn `ExtraSectionIDs` của lớp khác (H10). Sinh viên không học thêm không tạo nhóm.
type StudentGroup struct {
	ClassID         int   `json:"class_id"`
	ExtraSectionIDs []int `json:"extra_section_ids"`
	Students        int   `json:"students"`
}
