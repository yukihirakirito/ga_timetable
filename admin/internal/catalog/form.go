package catalog

import (
	"context"
	"fmt"
	"strconv"
)

// Option là một dòng trong ô chọn.
type Option struct {
	Value string
	Label string
}

// FormField là một ô nhập đã sẵn sàng cho template: mô tả + giá trị đang có + lỗi của riêng nó.
type FormField struct {
	Field
	Value   string
	Options []Option
	Error   string
	// Locked: ô FixedOnCreate khi đang sửa - hiện giá trị nhưng không cho đổi.
	Locked bool
}

// options nạp danh sách cho ô chọn. Tên bộ (Field.Options) được khai trong resources.go.
//
// Nạp mỗi lần mở form chứ không cache: danh mục vừa thêm một khoa thì form môn học phải thấy ngay,
// và các bảng này đều nhỏ (lớp nhiều nhất cũng chỉ 76 dòng ở bộ large).
func optionsFor(ctx context.Context, s Store, name string) ([]Option, error) {
	switch name {
	case "departments":
		rows, err := s.OptionsDepartments(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]Option, 0, len(rows))
		for _, r := range rows {
			out = append(out, Option{Value: id32(r.ID), Label: r.Label})
		}
		return out, nil
	case "majors":
		rows, err := s.OptionsMajors(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]Option, 0, len(rows))
		for _, r := range rows {
			out = append(out, Option{Value: id32(r.ID), Label: r.Label})
		}
		return out, nil
	case "room_types":
		rows, err := s.OptionsRoomTypes(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]Option, 0, len(rows))
		for _, r := range rows {
			out = append(out, Option{Value: r.Code, Label: r.Label})
		}
		return out, nil
	case "credits":
		rows, err := s.OptionsCredits(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]Option, 0, len(rows))
		for _, r := range rows {
			out = append(out, Option{Value: strconv.Itoa(int(r.Credits)), Label: r.Label})
		}
		return out, nil
	case "classes":
		rows, err := s.OptionsStudentClasses(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]Option, 0, len(rows))
		for _, r := range rows {
			out = append(out, Option{Value: id32(r.ID), Label: r.Label})
		}
		return out, nil
	}
	return nil, fmt.Errorf("không có bộ danh sách chọn %q", name)
}

// buildForm ghép mô tả ô nhập với giá trị và lỗi. editing = true là đang sửa một dòng có sẵn.
func buildForm(ctx context.Context, s Store, res *Resource, v Values, fieldErrors map[string]string, editing bool) ([]FormField, error) {
	out := make([]FormField, 0, len(res.Fields))
	for _, f := range res.Fields {
		ff := FormField{
			Field:  f,
			Value:  v[f.Name],
			Error:  fieldErrors[f.Name],
			Locked: editing && f.FixedOnCreate,
		}
		if f.Kind == KindSelect {
			opts, err := optionsFor(ctx, s, f.Options)
			if err != nil {
				return nil, err
			}
			ff.Options = opts
		}
		out = append(out, ff)
	}
	return out, nil
}
