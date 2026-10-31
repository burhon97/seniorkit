package audit

import (
	"cmp"
	"encoding/json"
	"io"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"
)

// SARIF output (SARIF 2.1.0, as GitHub code scanning reads it). Like the
// JSON report it carries locations and fixed messages only: no snippet,
// contextRegion, or any other copy of the code.

const (
	sarifSchema  = "https://json.schemastore.org/sarif-2.1.0.json"
	toolURI      = "https://github.com/burhon97/senior-kit"
	checksDocURI = toolURI + "/blob/main/docs/checks.md"
	// FingerprintKey names SeniorKit's fingerprint in partialFingerprints.
	FingerprintKey = "seniorkit/v1"
)

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool        sarifTool         `json:"tool"`
	Invocations []sarifInvocation `json:"invocations"`
	Results     []sarifResult     `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	Version        string      `json:"version,omitempty"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID                   string         `json:"id"`
	ShortDescription     sarifText      `json:"shortDescription"`
	Help                 sarifText      `json:"help"`
	HelpURI              string         `json:"helpUri"`
	DefaultConfiguration sarifConfig    `json:"defaultConfiguration"`
	Properties           map[string]any `json:"properties"`
}

type sarifText struct {
	Text string `json:"text"`
}

type sarifConfig struct {
	Level string `json:"level"`
}

type sarifInvocation struct {
	ExecutionSuccessful        bool                `json:"executionSuccessful"`
	ToolExecutionNotifications []sarifNotification `json:"toolExecutionNotifications,omitempty"`
}

type sarifNotification struct {
	Level   string    `json:"level"`
	Message sarifText `json:"message"`
}

type sarifResult struct {
	RuleID              string             `json:"ruleId"`
	RuleIndex           int                `json:"ruleIndex"`
	Level               string             `json:"level"`
	Message             sarifText          `json:"message"`
	Locations           []sarifLocation    `json:"locations"`
	PartialFingerprints map[string]string  `json:"partialFingerprints,omitempty"`
	BaselineState       BaselineState      `json:"baselineState,omitempty"`
	Suppressions        []sarifSuppression `json:"suppressions,omitempty"`
	Properties          map[string]any     `json:"properties,omitempty"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysical `json:"physicalLocation"`
}

type sarifPhysical struct {
	ArtifactLocation sarifArtifact `json:"artifactLocation"`
	Region           sarifRegion   `json:"region"`
}

type sarifArtifact struct {
	URI       string `json:"uri"`
	URIBaseID string `json:"uriBaseId"`
}

type sarifRegion struct {
	StartLine int `json:"startLine"`
}

type sarifSuppression struct {
	Kind          string `json:"kind"`
	Justification string `json:"justification"`
}

// sarifLevel maps a severity to a SARIF level.
func sarifLevel(s Severity) string {
	switch s {
	case Critical, High:
		return "error"
	case Medium:
		return "warning"
	}
	return "note"
}

// securitySeverity is GitHub's 0-10 score: it buckets 9+ as critical, 7+ as
// high, 4+ as medium, and the rest as low.
var securitySeverity = map[Severity]string{Critical: "9.5", High: "8.0", Medium: "5.5", Low: "3.0"}

// WriteSARIF writes the report as a SARIF 2.1.0 log with one run.
func (r *Report) WriteSARIF(w io.Writer) error {
	rules := r.sarifRules()
	index := map[string]int{}
	for i, rule := range rules {
		index[rule.ID] = i
	}
	run := sarifRun{
		Tool:        sarifTool{Driver: sarifDriver{Name: "SeniorKit", Version: r.ToolVersion, InformationURI: toolURI, Rules: rules}},
		Invocations: []sarifInvocation{{ExecutionSuccessful: true}},
		Results:     []sarifResult{},
	}
	for _, e := range r.Errors {
		run.Invocations[0].ToolExecutionNotifications = append(run.Invocations[0].ToolExecutionNotifications,
			sarifNotification{Level: "warning", Message: sarifText{Text: "check failed to run: " + e}})
	}
	for _, f := range r.Findings {
		res := r.sarifResult(f.CheckID, f.Severity, f.File, f.Line, f.Message, index)
		if f.Fingerprint != "" {
			res.PartialFingerprints = map[string]string{FingerprintKey: f.Fingerprint}
		}
		res.BaselineState = f.BaselineState
		res.Properties["confidence"] = f.Confidence
		if f.Experimental {
			res.Properties["experimental"] = true
		}
		run.Results = append(run.Results, res)
	}
	for _, s := range r.Suppressed {
		m := r.rules[s.CheckID]
		res := r.sarifResult(s.CheckID, m.Severity, s.File, s.Line, m.Title, index)
		kind := "external"
		if s.Inline {
			kind = "inSource"
		}
		res.Suppressions = []sarifSuppression{{Kind: kind, Justification: s.Reason}}
		run.Results = append(run.Results, res)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(sarifLog{Schema: sarifSchema, Version: "2.1.0", Runs: []sarifRun{run}})
}

// sarifRules lists every check that ran, plus any check a finding names
// that did not (the expired-suppression finding), sorted by id.
func (r *Report) sarifRules() []sarifRule {
	metas := maps.Clone(r.rules)
	if metas == nil {
		metas = map[string]Meta{}
	}
	for _, f := range r.Findings {
		if _, ok := metas[f.CheckID]; !ok {
			metas[f.CheckID] = Meta{ID: f.CheckID, Category: f.Category, Severity: f.Severity, Confidence: f.Confidence, Title: f.Message, Fix: f.Fix}
		}
	}
	rules := make([]sarifRule, 0, len(metas))
	for _, m := range metas {
		props := map[string]any{"tags": []string{string(m.Category)}, "precision": precision(m.Confidence)}
		if m.Category == Security {
			props["tags"] = []string{"security"}
			props["security-severity"] = securitySeverity[m.Severity]
		}
		if m.Experimental {
			props["experimental"] = true
		}
		rules = append(rules, sarifRule{
			ID:                   m.ID,
			ShortDescription:     sarifText{Text: m.Title},
			Help:                 sarifText{Text: m.Fix},
			HelpURI:              checksDocURI,
			DefaultConfiguration: sarifConfig{Level: sarifLevel(m.Severity)},
			Properties:           props,
		})
	}
	slices.SortFunc(rules, func(a, b sarifRule) int { return cmp.Compare(a.ID, b.ID) })
	return rules
}

func precision(confidence float64) string {
	switch {
	case confidence >= 0.9:
		return "high"
	case confidence >= 0.6:
		return "medium"
	}
	return "low"
}

func (r *Report) sarifResult(checkID string, sev Severity, file string, line int, msg string, index map[string]int) sarifResult {
	res := sarifResult{RuleID: checkID, RuleIndex: index[checkID], Level: sarifLevel(sev), Message: sarifText{Text: msg}, Properties: map[string]any{}}
	uri := file
	if line < 1 {
		line = 1
	}
	if anchor, ok := r.anchor(checkID, file); ok {
		uri = anchor
		res.Properties["projectLevel"] = true
		where := "the repository"
		if file != "" {
			where = file + "/"
		}
		res.Message.Text += " (applies to " + where + ")"
	}
	res.Locations = []sarifLocation{{PhysicalLocation: sarifPhysical{
		ArtifactLocation: sarifArtifact{URI: escapePath(uri), URIBaseID: "%SRCROOT%"},
		Region:           sarifRegion{StartLine: line},
	}}}
	return res
}

// anchor picks a file for a finding about a whole package (no file, or a
// workspace directory), because code scanning needs a file to show an
// alert on: the package's agent config for AI-setup checks, else its
// manifest or README, else the repository's. It reports false for a
// finding that already names a file.
func (r *Report) anchor(checkID, file string) (string, bool) {
	exists := func(p string) bool { return r.Index != nil && r.Index.Has(p) }
	if file != "" && (r.Index == nil || !slices.Contains(r.Index.Workspaces, file)) {
		return "", false
	}
	names := []string{"package.json", "go.mod", "README.md"}
	if m, ok := r.rules[checkID]; ok && m.Category == AISetup {
		names = append([]string{"CLAUDE.md", "AGENTS.md"}, names...)
	}
	var candidates []string
	for _, dir := range slices.Compact([]string{file, ""}) {
		for _, n := range names {
			candidates = append(candidates, path.Join(dir, n))
		}
	}
	for _, c := range candidates {
		if exists(c) {
			return c, true
		}
	}
	return candidates[0], true
}

// escapePath percent-encodes each segment of a relative path for a URI.
func escapePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}
