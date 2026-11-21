package pack

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

const schemaPath = "schema/pack.schema.json"

// Pack is a parsed, validated stack pack.
type Pack struct {
	Schema  int    `yaml:"schema"`
	ID      string `yaml:"id"`
	Version string `yaml:"version"`
	Name    string `yaml:"name"`
	// Addon marks a pack for code that lives inside other projects (shell
	// scripts, SQL): it adds rules and checks without sides of its own.
	Addon    bool       `yaml:"addon"`
	Detect   Detect     `yaml:"detect"`
	Rules    []Rule     `yaml:"rules"`
	Verify   []Verify   `yaml:"verify"`
	DepAudit []DepAudit `yaml:"dep_audit"`
	Checks   []Check    `yaml:"checks"`
	// Roles maps a project side ("frontend", "backend") to the facet
	// condition under which this pack provides it. An empty condition
	// always holds.
	Roles map[string]string `yaml:"roles"`
	// Runs is the facet condition under which the project runs as an app or
	// API a QA engineer can start and test (empty = always; nil = never).
	Runs *string `yaml:"runs"`
	// Skills are the fallback agent skills the pack bundles (skills/<name>/).
	Skills []Skill `yaml:"skills"`
}

// Skill is a bundled agent skill: reference material an agent loads, used
// when the web search finds nothing better or is not available. Core lists
// the agent kinds that preload it, OnDemand the kinds that load it when a
// task touches its topic.
type Skill struct {
	Name     string   `yaml:"name"`
	Core     []string `yaml:"core"`
	OnDemand []string `yaml:"on_demand"`
	// Side limits the skill to one side's dev and reviewer, and to the
	// whole-project agents of a project that has that side.
	Side string `yaml:"side"`
	When string `yaml:"when"`
}

// SkillsDir holds a pack's bundled skills.
const SkillsDir = "skills"

// SkillFile is one file of a bundled skill.
type SkillFile struct {
	Path    string // relative to the skill's folder, slash-separated
	Content []byte
}

// SkillFiles reads every file of a pack's bundled skill, sorted by path.
func SkillFiles(fsys fs.FS, packID, name string) ([]SkillFile, error) {
	root := path.Join(packID, SkillsDir, name)
	var out []SkillFile
	err := fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		out = append(out, SkillFile{Path: strings.TrimPrefix(p, root+"/"), Content: data})
		return nil
	})
	return out, err
}

// Project sides a pack can provide. Each detected side gets its own
// developer and reviewer agents.
const (
	RoleFrontend = "frontend"
	RoleBackend  = "backend"
	RoleMobile   = "mobile"
	// RoleSmartContract is on-chain code (Solidity): its agents are smart-contract-dev and smart-contract-reviewer.
	RoleSmartContract = "smart-contract"
)

// Roles lists every side in the order their agents are rendered.
var Roles = []string{RoleFrontend, RoleBackend, RoleMobile, RoleSmartContract}

// Agent kinds in a project's agent team.
const (
	AgentDev      = "dev"
	AgentReviewer = "reviewer"
	AgentSecurity = "security"
	AgentTest     = "test"
	AgentQA       = "qa"
)

// Check is a declarative audit check with exactly one detector.
type Check struct {
	ID           string   `yaml:"id"`
	Category     string   `yaml:"category"`
	Severity     string   `yaml:"severity"`
	Confidence   float64  `yaml:"confidence"`
	Title        string   `yaml:"title"`
	Fix          string   `yaml:"fix"`
	When         string   `yaml:"when"`
	Experimental bool     `yaml:"experimental"`
	Regex        *Regex   `yaml:"regex"`
	AbsentRegex  *Regex   `yaml:"absent_regex"`
	AbsentFile   []string `yaml:"absent_file"`
	JSONPath     *JSONRef `yaml:"json_path_missing"`
	ManifestDep  *Deps    `yaml:"manifest_dep"`
}

// Regex selects files by glob and matches an RE2 pattern in them.
type Regex struct {
	Files   []string `yaml:"files"`
	Exclude []string `yaml:"exclude"`
	Pattern string   `yaml:"pattern"`
	Unless  string   `yaml:"unless"`
	Tests   bool     `yaml:"tests"`
	// IgnoreComments skips matches on lines that are only a comment.
	IgnoreComments bool `yaml:"ignore_comments"`
}

// Deps lists dependencies by ecosystem.
type Deps struct {
	NPM    []string `yaml:"npm"`
	Go     []string `yaml:"go"`
	Python []string `yaml:"python"`
}

// Detectors counts the detectors set on c; a valid check has exactly one.
func (c Check) Detectors() int {
	n := 0
	for _, set := range []bool{c.Regex != nil, c.AbsentRegex != nil, len(c.AbsentFile) > 0, c.JSONPath != nil, c.ManifestDep != nil} {
		if set {
			n++
		}
	}
	return n
}

// Verify is a command the pre-commit hook runs. Run is a text template with
// the same helpers as rule text.
type Verify struct {
	Name string `yaml:"name"`
	Run  string `yaml:"run"`
	When string `yaml:"when"`
	// Args are globs: the hook appends the matching project files to the
	// command (linters such as shellcheck take files, and there is no shell
	// to expand a glob), and skips the step when none match.
	Args []string `yaml:"args"`
}

// DepAudit is a dependency audit the dep-audit hook runs when a commit
// touches one of Files.
type DepAudit struct {
	Run    string   `yaml:"run"`
	Format string   `yaml:"format"`
	Files  []string `yaml:"files"`
	When   string   `yaml:"when"`
}

// Detect holds the declarative detection rules.
type Detect struct {
	Applies []Condition `yaml:"applies"`
	// Unless keeps the pack off when any condition matches, even if Applies
	// does: a Flutter app's android/ and ios/ folders are not Kotlin or Swift
	// projects of their own.
	Unless []Condition `yaml:"unless"`
	Facets []FacetRule `yaml:"facets"`
}

// FacetRule sets Facet=Value when any condition matches. With an empty Value,
// its single json_keys condition supplies the values.
type FacetRule struct {
	Facet string      `yaml:"facet"`
	Value string      `yaml:"value"`
	Any   []Condition `yaml:"any"`
}

// Condition is exactly one detection rule type.
type Condition struct {
	FileExists   string        `yaml:"file_exists,omitempty" json:"file_exists,omitempty"`
	ConfigFile   string        `yaml:"config_file,omitempty" json:"config_file,omitempty"`
	Glob         string        `yaml:"glob,omitempty" json:"glob,omitempty"`
	GomodRequire string        `yaml:"gomod_require,omitempty" json:"gomod_require,omitempty"`
	PyRequire    string        `yaml:"py_require,omitempty" json:"py_require,omitempty"`
	JSONPath     *JSONRef      `yaml:"json_path,omitempty" json:"json_path,omitempty"`
	JSONKeys     *JSONRef      `yaml:"json_keys,omitempty" json:"json_keys,omitempty"`
	ContentRegex *ContentRegex `yaml:"content_regex,omitempty" json:"content_regex,omitempty"`

	// Compiled is set by Load for content_regex conditions.
	Compiled *regexp.Regexp `yaml:"-" json:"-"`
}

// JSONRef points at a dotted path inside a JSON file.
type JSONRef struct {
	File string `yaml:"file" json:"file"`
	Path string `yaml:"path" json:"path"`
}

// ContentRegex matches an RE2 pattern against files selected by a glob.
type ContentRegex struct {
	Files   string `yaml:"files" json:"files"`
	Pattern string `yaml:"pattern" json:"pattern"`
}

// Rule is one entry of the shared rule model.
type Rule struct {
	ID        string `yaml:"id"`
	Section   string `yaml:"section"`
	Level     string `yaml:"level"`
	Text      string `yaml:"text"`
	When      string `yaml:"when"`
	Targets   string `yaml:"targets"`
	Rationale string `yaml:"rationale"`
}

// LoadAll loads and validates every pack in fsys, sorted by id.
func LoadAll(fsys fs.FS) ([]*Pack, error) {
	ids, err := IDs(fsys)
	if err != nil {
		return nil, err
	}
	schema, err := compileSchema(fsys)
	if err != nil {
		return nil, err
	}
	var errs []error
	packs := make([]*Pack, 0, len(ids))
	for _, id := range ids {
		p, err := load(fsys, schema, id)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		packs = append(packs, p)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	// Stack packs first, add-ons after: generated rules and skills lead with
	// the project's language, then shell, SQL, GraphQL, and workflow guidance.
	slices.SortStableFunc(packs, func(a, b *Pack) int {
		switch {
		case a.Addon == b.Addon:
			return 0
		case b.Addon:
			return -1
		default:
			return 1
		}
	})
	return packs, nil
}

func compileSchema(fsys fs.FS) (*jsonschema.Schema, error) {
	data, err := fs.ReadFile(fsys, schemaPath)
	if err != nil {
		return nil, fmt.Errorf("read pack schema: %w", err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parse pack schema: %w", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(schemaPath, doc); err != nil {
		return nil, fmt.Errorf("add pack schema: %w", err)
	}
	s, err := c.Compile(schemaPath)
	if err != nil {
		return nil, fmt.Errorf("compile pack schema: %w", err)
	}
	return s, nil
}

func load(fsys fs.FS, schema *jsonschema.Schema, id string) (*Pack, error) {
	file := path.Join(id, manifestName)
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	// Validate the generic document first so errors point at the exact field.
	var doc any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: invalid YAML: %w", file, err)
	}
	if err := validate(schema, doc); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	var p Pack
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if p.ID != id {
		return nil, fmt.Errorf("%s: /id: %q must match its directory name %q", file, p.ID, id)
	}
	if err := p.check(); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	seen := map[string]bool{}
	for i, s := range p.Skills {
		if seen[s.Name] {
			return nil, fmt.Errorf("%s: /skills/%d/name: duplicate skill %q", file, i, s.Name)
		}
		seen[s.Name] = true
		if _, err := fs.Stat(fsys, path.Join(id, SkillsDir, s.Name, "SKILL.md")); err != nil {
			return nil, fmt.Errorf("%s: /skills/%d: %s/%s/SKILL.md is missing", file, i, SkillsDir, s.Name)
		}
	}
	return &p, nil
}

// validate checks doc against the schema and returns one line per leaf error,
// each prefixed with its JSON pointer.
func validate(schema *jsonschema.Schema, doc any) error {
	// Round-trip through JSON so YAML scalars become JSON types.
	raw, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("convert to JSON: %w", err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	verr := schema.Validate(inst)
	if verr == nil {
		return nil
	}
	var ve *jsonschema.ValidationError
	if !errors.As(verr, &ve) {
		return verr
	}
	var lines []string
	seen := map[string]bool{}
	printer := message.NewPrinter(language.English)
	var walk func(e *jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) > 0 {
			for _, c := range e.Causes {
				walk(c)
			}
			return
		}
		line := "/" + strings.Join(e.InstanceLocation, "/") + ": " + e.ErrorKind.LocalizedString(printer)
		if !seen[line] {
			seen[line] = true
			lines = append(lines, line)
		}
	}
	walk(ve)
	return errors.New(strings.Join(lines, "; "))
}

// check enforces rules the JSON Schema cannot express.
func (p *Pack) check() error {
	var errs []error
	for i := range p.Detect.Applies {
		if err := compileCondition(&p.Detect.Applies[i]); err != nil {
			errs = append(errs, fmt.Errorf("/detect/applies/%d: %w", i, err))
		}
	}
	for i := range p.Detect.Unless {
		if err := compileCondition(&p.Detect.Unless[i]); err != nil {
			errs = append(errs, fmt.Errorf("/detect/unless/%d: %w", i, err))
		}
	}
	for i := range p.Detect.Facets {
		fr := &p.Detect.Facets[i]
		at := fmt.Sprintf("/detect/facets/%d", i)
		for j := range fr.Any {
			c := &fr.Any[j]
			if err := compileCondition(c); err != nil {
				errs = append(errs, fmt.Errorf("%s/any/%d: %w", at, j, err))
			}
			if c.JSONKeys != nil && (fr.Value != "" || len(fr.Any) != 1) {
				errs = append(errs, fmt.Errorf("%s: json_keys must be the only condition of a facet rule without a value", at))
			}
		}
		if fr.Value == "" && (len(fr.Any) != 1 || fr.Any[0].JSONKeys == nil) {
			errs = append(errs, fmt.Errorf("%s: value is required unless the rule uses json_keys", at))
		}
	}
	seen := map[string]bool{}
	for i, r := range p.Rules {
		if seen[r.ID] {
			errs = append(errs, fmt.Errorf("/rules/%d/id: duplicate rule id %q", i, r.ID))
		}
		seen[r.ID] = true
		if !strings.HasPrefix(r.ID, p.ID+".") {
			errs = append(errs, fmt.Errorf("/rules/%d/id: %q must start with %q", i, r.ID, p.ID+"."))
		}
		if strings.Count(strings.TrimSpace(r.Text), "\n") > 1 {
			errs = append(errs, fmt.Errorf("/rules/%d/text: at most 2 lines", i))
		}
	}
	checks := map[string]bool{}
	for i, c := range p.Checks {
		if checks[c.ID] {
			errs = append(errs, fmt.Errorf("/checks/%d/id: duplicate check id %q", i, c.ID))
		}
		checks[c.ID] = true
		if !strings.HasPrefix(c.ID, p.ID+".") {
			errs = append(errs, fmt.Errorf("/checks/%d/id: %q must start with %q", i, c.ID, p.ID+"."))
		}
		if c.Detectors() != 1 {
			errs = append(errs, fmt.Errorf("/checks/%d: want exactly one detector, got %d", i, c.Detectors()))
		}
	}
	return errors.Join(errs...)
}

func compileCondition(c *Condition) error {
	if c.ContentRegex == nil {
		return nil
	}
	re, err := regexp.Compile(c.ContentRegex.Pattern)
	if err != nil {
		return fmt.Errorf("content_regex.pattern: %w", err)
	}
	c.Compiled = re
	return nil
}
