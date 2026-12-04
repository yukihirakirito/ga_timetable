// Package contract compiles the JSON Schemas in contracts/ and turns validation errors into
// sorted, located messages.
//
// The schemas are read from contracts/ at run time rather than embedded with go:embed: the files
// live outside the admin module, and sharing a single copy with the Python solver matters more
// than a self-contained binary.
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

// Compile loads the schema at path and compiles it under id, which must equal the file's $id;
// otherwise the $refs inside it do not resolve.
func Compile(path, id string) (*jsonschema.Schema, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	doc, err := jsonschema.UnmarshalJSON(f)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat() // check date and date-time formats, like FormatChecker on the Python side
	if err := c.AddResource(id, doc); err != nil {
		return nil, fmt.Errorf("add schema %s: %w", id, err)
	}
	schema, err := c.Compile(id)
	if err != nil {
		return nil, fmt.Errorf("compile schema %s: %w", id, err)
	}
	return schema, nil
}

// Errors flattens an error returned by Validate into sorted messages of the form
// "<prefix>: /sections/3/size: ...", matching contracts/validate.py. A nil err yields nil.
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

// leaves keeps only the most specific errors. Their parents just say "does not match schema",
// which tells the reader nothing.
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
