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
	// scripts, SQL): it adds rules, checks, and skills without sides of its
	// own, and its role-less skills go to every side's agents.
	Addon    bool       `yaml:"addon"`
	Detect   Detect     `yaml:"detect"`
	Rules    []Rule     `yaml:"rules"`
	Verify   []Verify   `yaml:"verify"`
	DepAudit []DepAudit `yaml:"dep_audit"`
	Skills   []Skill    `yaml:"skills"`
	Checks   []Check    `yaml:"checks"`
	// Roles maps a project side ("frontend", "backend") to the facet
	// condition under which this pack provides it. An empty condition
	// always holds.
	Roles map[string]string `yaml:"roles"`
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

// Agent kinds a skill can be given to.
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

// Skill is a Claude Code skill template. Body is read from Template by Load.
type Skill struct {
	ID       string `yaml:"id"`
	Template string `yaml:"template"`
	When     string `yaml:"when"`
	// Role is the side whose agents get this skill; it must be one of the
	// pack's roles.
	Role string `yaml:"role"`
	// Agents lists the agent kinds that load it; dev and reviewer by default.
	Agents []string `yaml:"agents"`
	Body   string   `yaml:"-"`
}

// AgentKinds returns the agent kinds that load the skill.
func (s Skill) AgentKinds() []string {
	if len(s.Agents) == 0 {
		return []string{AgentDev, AgentReviewer}
	}
	return s.Agents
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
	for i := range p.Skills {
		sk := &p.Skills[i]
		body, err := fs.ReadFile(fsys, path.Join(id, sk.Template))
		if err != nil {
			return nil, fmt.Errorf("%s: /skills/%d/template: %w", file, i, err)
		}
		sk.Body = string(body)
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
	skills := map[string]bool{}
	for i, sk := range p.Skills {
		if skills[sk.ID] {
			errs = append(errs, fmt.Errorf("/skills/%d/id: duplicate skill id %q", i, sk.ID))
		}
		skills[sk.ID] = true
		if !strings.HasPrefix(sk.ID, p.ID+"-") {
			errs = append(errs, fmt.Errorf("/skills/%d/id: %q must start with %q", i, sk.ID, p.ID+"-"))
		}
		// An add-on has no sides of its own; its skill may name any side to
		// reach only that side's agents (GraphQL client skills: frontend).
		if _, ok := p.Roles[sk.Role]; sk.Role != "" && !ok && (!p.Addon || !slices.Contains(Roles, sk.Role)) {
			errs = append(errs, fmt.Errorf("/skills/%d/role: %q is not one of the pack's roles", i, sk.Role))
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
