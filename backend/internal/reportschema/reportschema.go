// Package reportschema validates uploaded audit reports against
// schemas/audit-report.v1.json. The schema is the upload allowlist: unknown
// fields, absolute paths, and oversized values are rejected.
package reportschema

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// A copy of /schemas/audit-report.v1.json (go:embed cannot reach outside the
// module); a test keeps the two identical.
//
//go:embed audit-report.v1.json
var schemaJSON []byte

var schema = func() *jsonschema.Schema {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		panic(err)
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource("audit-report.v1.json", doc); err != nil {
		panic(err)
	}
	return c.MustCompile("audit-report.v1.json")
}()

// FieldError is one schema violation.
type FieldError struct {
	Field   string // JSON pointer
	Message string
}

// Error lists every violation of an invalid report.
type Error struct{ Fields []FieldError }

func (e *Error) Error() string {
	var parts []string
	for _, f := range e.Fields {
		parts = append(parts, f.Field+": "+f.Message)
	}
	return "invalid report: " + strings.Join(parts, "; ")
}

// maxFieldErrors bounds the violations reported back to a client.
const maxFieldErrors = 20

// Validate checks raw (one JSON value) against the schema.
func Validate(raw []byte) error {
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return &Error{Fields: []FieldError{{Field: "/", Message: "not valid JSON"}}}
	}
	err = schema.Validate(inst)
	var ve *jsonschema.ValidationError
	if err == nil {
		return nil
	}
	if !errors.As(err, &ve) {
		return err
	}
	out := &Error{}
	p := message.NewPrinter(language.English)
	var walk func(*jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(out.Fields) >= maxFieldErrors {
			return
		}
		if len(e.Causes) == 0 {
			out.Fields = append(out.Fields, FieldError{Field: "/" + strings.Join(e.InstanceLocation, "/"), Message: e.ErrorKind.LocalizedString(p)})
			return
		}
		for _, c := range e.Causes {
			walk(c)
		}
	}
	walk(ve)
	return out
}

// Summary is what the server indexes from a valid report.
type Summary struct {
	ToolVersion string
	GeneratedAt string
	Score       int
	Findings    int
}

// Summarize extracts indexed fields from a report that passed Validate.
func Summarize(raw []byte) (Summary, error) {
	var r struct {
		ToolVersion string `json:"toolVersion"`
		GeneratedAt string `json:"generatedAt"`
		Score       struct {
			Overall int `json:"overall"`
		} `json:"score"`
		Findings []json.RawMessage `json:"findings"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return Summary{}, fmt.Errorf("summarize report: %w", err)
	}
	return Summary{ToolVersion: r.ToolVersion, GeneratedAt: r.GeneratedAt, Score: r.Score.Overall, Findings: len(r.Findings)}, nil
}
