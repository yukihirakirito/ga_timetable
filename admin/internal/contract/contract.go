// Package contract là phần dùng chung cho hai hợp đồng JSON ở contracts/: biên dịch JSON Schema
// và đổi lỗi của thư viện thành danh sách thông báo có vị trí.
//
// Cả hai hợp đồng (input_snapshot và run_params) được đọc từ contracts/ lúc chạy chứ không nhúng
// bằng go:embed: file nằm ngoài module admin/, và giữ một bản duy nhất dùng chung với Python
// quan trọng hơn là binary tự chứa.
package contract

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// Compile nạp schema ở path và biên dịch dưới đúng $id của nó (id phải khớp $id trong file,
// nếu không các tham chiếu $ref bên trong sẽ không giải được).
func Compile(path, id string) (*jsonschema.Schema, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("mở JSON Schema: %w", err)
	}
	defer func() { _ = f.Close() }()

	doc, err := jsonschema.UnmarshalJSON(f)
	if err != nil {
		return nil, fmt.Errorf("đọc JSON Schema %s: %w", path, err)
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat() // bật kiểm tra format date / date-time như FormatChecker bên Python
	if err := c.AddResource(id, doc); err != nil {
		return nil, fmt.Errorf("nạp JSON Schema: %w", err)
	}
	schema, err := c.Compile(id)
	if err != nil {
		return nil, fmt.Errorf("biên dịch JSON Schema: %w", err)
	}
	return schema, nil
}

// Errors đổi lỗi do Validate trả về thành danh sách thông báo đã sắp xếp, dạng
// "<prefix>: /sections/3/size: ...", cùng kiểu với contracts/validate.py.
// err == nil thì trả về nil.
func Errors(prefix string, err error) []string {
	if err == nil {
		return nil
	}
	ve, ok := err.(*jsonschema.ValidationError)
	if !ok {
		return []string{prefix + ": " + err.Error()}
	}
	out := leaves(prefix, ve, nil)
	sort.Strings(out)
	return out
}

// leaves lấy các lỗi lá (lỗi cụ thể nhất) kèm vị trí trong dữ liệu; lỗi cha chỉ nói chung chung
// kiểu "không khớp schema" nên bỏ.
func leaves(prefix string, e *jsonschema.ValidationError, out []string) []string {
	if len(e.Causes) == 0 {
		p := message.NewPrinter(language.English)
		return append(out, fmt.Sprintf("%s: /%s: %s",
			prefix, strings.Join(e.InstanceLocation, "/"), e.ErrorKind.LocalizedString(p)))
	}
	for _, c := range e.Causes {
		out = leaves(prefix, c, out)
	}
	return out
}
