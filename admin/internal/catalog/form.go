package catalog

import (
	"context"
	"fmt"
	"strconv"
)

// Option is one choice of a select field.
type Option struct {
	Value string
	Label string
}

// FormField is a Field with its current value and error, ready for the template.
type FormField struct {
	Field
	Value   string
	Options []Option
	Error   string
	// Locked is set on FixedOnCreate fields when editing: shown, not editable.
	Locked bool
}

// optionsFor loads the option list a select field names in Field.Options.
//
// Lists are loaded on every form rather than cached, so a department added a moment ago shows up
// in the subject form. The tables are small: at most 76 classes in the large seed.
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
	return nil, fmt.Errorf("unknown option list %q", name)
}

// buildForm pairs the fields with values and errors. editing is true for an existing row.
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
				return nil, fmt.Errorf("options %s: %w", f.Options, err)
			}
			ff.Options = opts
		}
		out = append(out, ff)
	}
	return out, nil
}
