package reportschema

import "testing"

// FuzzValidate feeds arbitrary upload bodies to the report validator. A body
// it accepts must also summarize.
func FuzzValidate(f *testing.F) {
	f.Add([]byte(valid))
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"schemaVersion":"1","findings":[{"snippet":"x"}]}`))
	f.Add([]byte(`[`))
	f.Add([]byte(`"\ud800"`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		if Validate(raw) != nil {
			return
		}
		if _, err := Summarize(raw); err != nil {
			t.Fatalf("valid report does not summarize: %v", err)
		}
	})
}
