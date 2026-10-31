package audit

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
)

// BaselineSchemaVersion is the version of the baseline file format.
const BaselineSchemaVersion = 1

// maxBaselineSize bounds a baseline file (about 40k entries).
const maxBaselineSize = 4 << 20

// BaselineState says whether a finding was already in the baseline.
type BaselineState string

// Baseline states, named as in SARIF.
const (
	BaselineNew       BaselineState = "new"
	BaselineUnchanged BaselineState = "unchanged"
)

// Baseline is the set of findings a project accepted at one point, so CI can
// fail on new findings only. It holds check ids and fingerprints, never code
// or paths.
type Baseline struct {
	SchemaVersion int             `json:"schemaVersion"`
	Findings      []BaselineEntry `json:"findings"`
}

// BaselineEntry is one accepted finding.
type BaselineEntry struct {
	CheckID     string `json:"checkId"`
	Fingerprint string `json:"fingerprint"`
}

// BaselineSummary counts findings against a baseline.
type BaselineSummary struct {
	New, Existing, Fixed int
}

var (
	fingerprintRe = regexp.MustCompile(`^[0-9a-f]{32}$`)
	checkIDRe     = regexp.MustCompile(`^[a-z0-9_-]+(\.[a-z0-9_-]+)+$`)
)

// NewBaseline records every finding of r, sorted so the file diffs cleanly.
func NewBaseline(r *Report) *Baseline {
	b := &Baseline{SchemaVersion: BaselineSchemaVersion, Findings: []BaselineEntry{}}
	for _, f := range r.Findings {
		b.Findings = append(b.Findings, BaselineEntry{CheckID: f.CheckID, Fingerprint: f.Fingerprint})
	}
	slices.SortFunc(b.Findings, func(x, y BaselineEntry) int {
		return cmp.Or(cmp.Compare(x.CheckID, y.CheckID), cmp.Compare(x.Fingerprint, y.Fingerprint))
	})
	return b
}

// Marshal returns the baseline file contents.
func (b *Baseline) Marshal() ([]byte, error) {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// LoadBaseline reads a baseline file. Unknown fields, another schema
// version, or a malformed entry are errors, so a typo never silently turns
// every finding into an accepted one.
func LoadBaseline(path string) (*Baseline, error) {
	f, err := os.Open(path) //nolint:gosec // G304: a path the user passed with --baseline
	if err != nil {
		return nil, fmt.Errorf("baseline: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBaselineSize+1))
	if err != nil {
		return nil, fmt.Errorf("baseline %s: %w", path, err)
	}
	b, err := parseBaseline(data)
	if err != nil {
		return nil, fmt.Errorf("baseline %s: %w", path, err)
	}
	return b, nil
}

func parseBaseline(data []byte) (*Baseline, error) {
	if len(data) > maxBaselineSize {
		return nil, fmt.Errorf("larger than %d bytes", maxBaselineSize)
	}
	var b Baseline
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return nil, fmt.Errorf("not a SeniorKit baseline: %w", err)
	}
	if dec.More() {
		return nil, errors.New("not a SeniorKit baseline: trailing data")
	}
	if b.SchemaVersion != BaselineSchemaVersion {
		return nil, fmt.Errorf("schemaVersion %d is not supported (want %d); write a new one with --write-baseline", b.SchemaVersion, BaselineSchemaVersion)
	}
	for i, e := range b.Findings {
		if !checkIDRe.MatchString(e.CheckID) || !fingerprintRe.MatchString(e.Fingerprint) {
			return nil, fmt.Errorf("findings[%d]: want a check id and a 32-character hex fingerprint", i)
		}
	}
	return &b, nil
}

// Apply marks each finding of r as new or unchanged and counts the
// baseline entries no longer found. Entries are matched as a multiset: two
// accepted findings with one fingerprint cover two findings.
func (b *Baseline) Apply(r *Report) BaselineSummary {
	left := map[string]int{}
	for _, e := range b.Findings {
		left[e.CheckID+"\x00"+e.Fingerprint]++
	}
	var s BaselineSummary
	for i := range r.Findings {
		f := &r.Findings[i]
		k := f.CheckID + "\x00" + f.Fingerprint
		if left[k] > 0 {
			left[k]--
			f.BaselineState = BaselineUnchanged
			s.Existing++
		} else {
			f.BaselineState = BaselineNew
			s.New++
		}
	}
	for _, n := range left {
		s.Fixed += n
	}
	r.Baseline = &s
	return s
}

// NewAtLeast returns the scored findings at or above sev that are not in an
// applied baseline (every finding, when no baseline was applied).
func (r *Report) NewAtLeast(sev Severity) []Finding {
	var out []Finding
	for _, f := range r.Findings {
		if !f.Experimental && f.BaselineState != BaselineUnchanged && f.Severity.AtLeast(sev) {
			out = append(out, f)
		}
	}
	return out
}

// ParseSeverity validates a severity name.
func ParseSeverity(s string) (Severity, error) {
	sev := Severity(s)
	if sev.rank() == len(Severities) {
		return "", fmt.Errorf("unknown severity %q: want critical, high, medium, or low", s)
	}
	return sev, nil
}
