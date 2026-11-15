package run

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ModelTier is how strong a model a task gets. Each agent maps the three
// tiers to its own models: Claude Code to the haiku, sonnet, and opus aliases
// (which the installed version resolves to its latest models), Codex to its
// reasoning effort on the user's configured model.
type ModelTier string

// Model tiers, cheapest first.
const (
	ModelLight    ModelTier = "light"    // simple, well-bounded work: docs, copy, small static pages
	ModelStandard ModelTier = "standard" // ordinary features, fixes, and tests
	ModelDeep     ModelTier = "deep"     // architecture, hard debugging, security, money, data migrations
)

// ModelTiers lists the tiers, cheapest first.
var ModelTiers = []ModelTier{ModelLight, ModelStandard, ModelDeep}

func (m ModelTier) rank() int { return slices.Index(ModelTiers, m) }

// Above reports whether m is a stronger tier than o.
func (m ModelTier) Above(o ModelTier) bool { return m.rank() > o.rank() }

// lower is the next cheaper tier, or "" for the cheapest.
func (m ModelTier) lower() ModelTier {
	if i := m.rank(); i > 0 {
		return ModelTiers[i-1]
	}
	return ""
}

var tierNames = map[string]ModelTier{
	"light": ModelLight, "haiku": ModelLight, "low": ModelLight, "simple": ModelLight,
	"standard": ModelStandard, "sonnet": ModelStandard, "medium": ModelStandard,
	"deep": ModelDeep, "opus": ModelDeep, "high": ModelDeep, "complex": ModelDeep,
}

// ParseModelTier reads a tier by its own name, its Claude model, or its
// Codex effort: light|haiku|low, standard|sonnet|medium, deep|opus|high.
func ParseModelTier(s string) (ModelTier, bool) {
	t, ok := tierNames[strings.ToLower(strings.TrimSpace(s))]
	return t, ok
}

// CodexModel is what a tier means in Codex: a reasoning effort, and a model
// only when the user names one (otherwise Codex's own default).
type CodexModel struct {
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

// Routing is the user's model settings, from .seniorkit/models.json. Every
// field is optional.
type Routing struct {
	// Auto picks each task's model from the task; false uses Default for all.
	Auto *bool `json:"auto,omitempty"`
	// Default is the tier when nothing points elsewhere; standard.
	Default ModelTier `json:"default,omitempty"`
	// Max is the strongest tier SeniorKit picks by itself; a stronger one
	// is used only when the user approves it or passes --model.
	Max ModelTier `json:"max,omitempty"`
	// Rules choose a tier for tasks whose title or text matches, first match
	// first; they apply with Auto off too.
	Rules []Rule `json:"rules,omitempty"`
	// Escalation is "ask" (default): an agent may ask for a stronger model,
	// and the user decides; "never": such requests are declined at once.
	Escalation string `json:"escalation,omitempty"`
	// MaxParallel is the default for --max.
	MaxParallel int `json:"maxParallel,omitempty"`
	// TokenBudgetFactor stops a task that used this many times its token
	// estimate and asks the user whether to go on; 0 uses 3, -1 turns it off.
	TokenBudgetFactor float64 `json:"tokenBudgetFactor,omitempty"`
	// Claude maps each tier to a Claude Code model alias or full model id.
	Claude map[ModelTier]string `json:"claude,omitempty"`
	// CodexCfg is how tiers become Codex models and reasoning efforts.
	CodexCfg CodexConfig `json:"codex,omitzero"`
}

// CodexConfig sets Codex's models and efforts. Models are discovered from
// the user's Codex; nothing here is required.
type CodexConfig struct {
	// Model is the preferred model; default: the one Codex marks default.
	Model string `json:"model,omitempty"`
	// Tiers pins a tier's model or effort.
	Tiers map[ModelTier]CodexModel `json:"tiers,omitempty"`
	// AutoModel runs light tasks on a smaller discovered model; default on.
	AutoModel *bool `json:"autoModel,omitempty"`
	// AutoEffort picks low, medium, or high reasoning per task; off uses
	// each model's default. Default on.
	AutoEffort *bool `json:"autoEffort,omitempty"`
	// EffortUpgrade is "ask" (default): more reasoning on the same model
	// needs the user's OK too; "auto": it does not. A different model
	// always needs the user.
	EffortUpgrade string `json:"effortUpgrade,omitempty"`
}

func (c CodexConfig) autoModel() bool  { return c.AutoModel == nil || *c.AutoModel }
func (c CodexConfig) autoEffort() bool { return c.AutoEffort == nil || *c.AutoEffort }

// Rule assigns a tier to tasks matching a regular expression.
type Rule struct {
	Match string    `json:"match"`
	Model ModelTier `json:"model"`
	re    *regexp.Regexp
}

// RoutingPath is the project's model settings file.
const RoutingPath = ".seniorkit/models.json"

var defaultClaudeModels = map[ModelTier]string{ModelLight: "haiku", ModelStandard: "sonnet", ModelDeep: "opus"}

// LoadRouting reads the model settings; a missing file gives the defaults.
func LoadRouting(root string) (Routing, error) {
	var r Routing
	data, err := os.ReadFile(filepath.Join(root, RoutingPath)) //nolint:gosec // G304: the project's own settings file
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return r, err
	default:
		if err := json.Unmarshal(data, &r); err != nil {
			return r, fmt.Errorf("%s: %w", RoutingPath, err)
		}
	}
	return r, r.normalize()
}

func (r *Routing) normalize() error {
	norm := func(field string, t *ModelTier, def ModelTier) error {
		if *t == "" {
			*t = def
			return nil
		}
		v, ok := ParseModelTier(string(*t))
		if !ok {
			return fmt.Errorf("%s: %s %q: use light, standard, or deep (or haiku, sonnet, opus)", RoutingPath, field, *t)
		}
		*t = v
		return nil
	}
	if err := norm("default", &r.Default, ModelStandard); err != nil {
		return err
	}
	if err := norm("max", &r.Max, ModelDeep); err != nil {
		return err
	}
	for i := range r.Rules {
		if err := norm("rules model", &r.Rules[i].Model, ""); err != nil || r.Rules[i].Model == "" {
			return fmt.Errorf("%s: rule %d needs a model: light, standard, or deep", RoutingPath, i+1)
		}
		re, err := regexp.Compile("(?i)" + r.Rules[i].Match)
		if err != nil {
			return fmt.Errorf("%s: rule %d: %w", RoutingPath, i+1, err)
		}
		r.Rules[i].re = re
	}
	switch r.Escalation {
	case "":
		r.Escalation = "ask"
	case "ask", "never":
	default:
		return fmt.Errorf("%s: escalation %q: use ask or never (SeniorKit never upgrades a model without you)", RoutingPath, r.Escalation)
	}
	if r.TokenBudgetFactor == 0 {
		r.TokenBudgetFactor = 3
	}
	switch r.CodexCfg.EffortUpgrade {
	case "":
		r.CodexCfg.EffortUpgrade = "ask"
	case "ask", "auto":
	default:
		return fmt.Errorf("%s: codex.effortUpgrade %q: use ask or auto", RoutingPath, r.CodexCfg.EffortUpgrade)
	}
	for t, m := range r.CodexCfg.Tiers {
		if _, ok := ParseModelTier(string(t)); !ok {
			return fmt.Errorf("%s: codex.tiers %q: use light, standard, or deep", RoutingPath, t)
		}
		if m.Effort != "" && effortRank(m.Effort) < 0 {
			return fmt.Errorf("%s: codex.tiers.%s.effort %q: use %s", RoutingPath, t, m.Effort, strings.Join(codexEfforts[1:], ", "))
		}
	}
	if len(r.CodexCfg.Tiers) > 0 {
		tiers := map[ModelTier]CodexModel{}
		for t, m := range r.CodexCfg.Tiers {
			n, _ := ParseModelTier(string(t))
			tiers[n] = m
		}
		r.CodexCfg.Tiers = tiers
	}
	return nil
}

// AutoOn reports whether SeniorKit picks models by itself.
func (r Routing) AutoOn() bool { return r.Auto == nil || *r.Auto }

// claudeModel is the --model value for a tier.
func (r Routing) claudeModel(t ModelTier) string {
	if m := r.Claude[t]; m != "" {
		return m
	}
	return defaultClaudeModels[t]
}

// ModelName is how users know a tier in the agent that runs it; for Codex,
// without the models discovered from it.
func (r Routing) ModelName(agent string, t ModelTier) string {
	if t == "" {
		return ""
	}
	if agent == "codex" {
		return codexName(chooseCodex(t, r, nil))
	}
	m := r.claudeModel(t)
	if _, alias := tierNames[m]; alias {
		return strings.ToUpper(m[:1]) + m[1:]
	}
	return m
}

// Route is the model a task gets, and why.
type Route struct {
	Model  ModelTier `json:"model"`
	Name   string    `json:"modelName"` // in the agent's terms, such as Sonnet
	Why    string    `json:"why"`
	Source string    `json:"source"` // flag, plan, rule, auto, or default
	Tokens int64     `json:"estimatedTokens"`
	// ModelID and Effort are what the agent is started with; Note says why
	// they differ from the settings (a model or effort not available).
	ModelID string `json:"modelId,omitempty"`
	Effort  string `json:"effort,omitempty"`
	Note    string `json:"note,omitempty"`
}

var (
	// Work where a weaker model often gets it subtly wrong.
	heavyRe = regexp.MustCompile(`(?i)\b(architect\w*|refactor\w*|migrat\w*|schema|concurren\w*|race conditions?|deadlocks?|performance|optimi[sz]\w*|security|auth\w*|permissions?|roles?|payments?|billing|checkout|stripe|invoices?|encrypt\w*|crypto\w*|sync\w*|real-?time|websockets?|distributed|queues?|caching|debug\w*|investigat\w*|integrat\w*|multi-?tenan\w*|transactions?|state machines?|algorithms?|webhooks?)\b`)
	// Bounded work a fast model does well.
	lightRe = regexp.MustCompile(`(?i)\b(docs?|documentation|readme|copy|texts?|typos?|wording|renam\w*|labels?|translations?|i18n|comments?|changelog|static|about|faq|footer|styl\w*|colou?rs?|icons?|seo|meta tags?|placeholder)\b`)
)

// routeTask picks a task's tier. The order: --model, the plan's Model line,
// the user's rules, then (with Auto on) the task's size and what it touches.
// Only --model may go above Max: anything stronger needs the user.
func routeTask(t Task, force ModelTier, cfg Routing) Route {
	text := t.Title + "\n" + t.text
	if force != "" {
		return Route{Model: force, Source: "flag", Why: "you chose it with --model"}
	}
	capped := func(r Route) Route {
		if r.Model.Above(cfg.Max) {
			r.Why += fmt.Sprintf("; capped at %s by %s", cfg.Max, RoutingPath)
			r.Model = cfg.Max
		}
		return r
	}
	if cfg.AutoOn() && t.Model != "" {
		return capped(Route{Model: t.Model, Source: "plan", Why: "the plan sets it"})
	}
	for _, rule := range cfg.Rules {
		if rule.re != nil && rule.re.MatchString(text) {
			return capped(Route{Model: rule.Model, Source: "rule", Why: fmt.Sprintf("your rule %q matches", rule.Match)})
		}
	}
	if !cfg.AutoOn() {
		return capped(Route{Model: cfg.Default, Source: "default", Why: "automatic selection is off"})
	}
	score := map[string]int{"S": 0, "M": 1, "L": 2, "": 1}[t.Size]
	var reasons []string
	if t.Size != "" {
		reasons = append(reasons, "size "+t.Size)
	}
	heavy := distinct(heavyRe.FindAllString(text, -1))
	score += min(len(heavy), 2)
	if len(heavy) > 0 {
		reasons = append(reasons, "touches "+strings.Join(heavy[:min(len(heavy), 3)], ", "))
	}
	if t.Exclusive {
		score++
		reasons = append(reasons, "changes the database or dependencies")
	}
	simple := false
	if light := distinct(lightRe.FindAllString(text, -1)); len(light) > 0 && len(heavy) == 0 {
		simple = true
		score--
		reasons = append(reasons, "simple ("+strings.Join(light[:min(len(light), 2)], ", ")+")")
	}
	// The fast model only gets small work that also looks simple; plain
	// features, fixes, and tests get the standard one.
	tier := ModelStandard
	switch {
	case score <= 0 && simple:
		tier = ModelLight
	case score >= 3:
		tier = ModelDeep
	}
	why := strings.Join(reasons, "; ")
	if why == "" {
		why = "an ordinary task"
	}
	return capped(Route{Model: tier, Source: "auto", Why: why})
}

func distinct(words []string) []string {
	var out []string
	for _, w := range words {
		w = strings.ToLower(w)
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// tokenGuess is the tokens one task takes with the whole agent team, before
// SeniorKit measured any: input, output, and cache writes (cache reads are
// not counted, as the sessions report them apart).
var tokenGuess = map[string]int64{"S": 400_000, "M": 1_200_000, "L": 3_000_000}

// modelWeight is how much faster a tier uses the plan's usage windows than
// the standard tier, a first guess that measured costs replace.
var modelWeight = map[string]map[ModelTier]float64{
	"claude": {ModelLight: 0.35, ModelStandard: 1, ModelDeep: 1.7},
	"codex":  {ModelLight: 0.6, ModelStandard: 1, ModelDeep: 1.5},
}

func weight(agent string, t ModelTier) float64 {
	if w := modelWeight[agent][t]; w > 0 {
		return w
	}
	return 1
}

// Escalation is an agent's request for a stronger model, and what the user
// decided. Only an approved request ever starts the stronger model.
type Escalation struct {
	From     ModelTier `json:"from"`
	To       ModelTier `json:"to"`
	FromName string    `json:"fromName"`
	ToName   string    `json:"toName"`
	// The concrete models and Codex reasoning efforts on each side.
	FromModel  string `json:"fromModel,omitempty"`
	ToModel    string `json:"toModel,omitempty"`
	FromEffort string `json:"fromEffort,omitempty"`
	ToEffort   string `json:"toEffort,omitempty"`
	Reason     string `json:"reason"`
	// ExtraTokens is about how many more tokens the stronger model takes to
	// finish (the rest of the estimate), and ExtraUsage its share of the
	// five-hour window.
	ExtraTokens int64   `json:"extraTokens,omitempty"`
	ExtraUsage  float64 `json:"extraUsage,omitempty"`
	// Decision is "" (waiting for the user), approved, rejected, or skipped.
	Decision string `json:"decision,omitempty"`
}

// Model decisions the user can give for a task that asked for a stronger model.
const (
	ModelApprove = "approve"
	ModelReject  = "reject"
	ModelSkip    = "skip"
)

var needsModelRe = regexp.MustCompile(`NEEDS-MODEL:\s*([A-Za-z]+)\s*[:\-–—]?\s*(.*)`)

// needsModel returns the tier and reason an agent asked for, if any.
func needsModel(text string) (ModelTier, string, bool) {
	for line := range strings.SplitSeq(text, "\n") {
		m := needsModelRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		t, ok := ParseModelTier(m[1])
		if !ok {
			continue
		}
		return t, strings.TrimSpace(m[2]), true
	}
	return "", "", false
}

var (
	// A failure worth one more try: the service, not the task.
	transientRe = regexp.MustCompile(`(?i)overloaded|\b(500|502|503|504|529)\b|internal server error|ECONNRESET|ETIMEDOUT|socket hang up|fetch failed|network (error|is unreachable)|connection (reset|refused|closed)|timed out`)
	// The model itself cannot be used: try the next cheaper one.
	modelGoneRe = regexp.MustCompile(`(?i)model\b.{0,60}\b(not found|not available|unavailable|does not exist|is not supported|invalid|no access|not allowed)|(unknown|invalid) model`)
	// The session ran out of room: a smaller task helps, a stronger model not.
	contextRe = regexp.MustCompile(`(?i)context[_ ](window|length)|maximum context|context_length_exceeded|prompt is too long|too many tokens`)
	// Codex's sandbox or a permission said no; SeniorKit never loosens it.
	sandboxRe = regexp.MustCompile(`(?i)sandbox|operation not permitted|permission denied|EACCES|EPERM|not allowed by (the )?(policy|approval)`)
)

// failureKind sorts a failed session so SeniorKit never escalates a model
// for the wrong reason: "model" when the model is unavailable, "context"
// when the session ran out of context, "sandbox" for a sandbox or permission
// refusal, "transient" for a service or network error, else "task" (the
// work itself went wrong). None of them upgrades the model.
func failureKind(text string) string {
	switch {
	case modelGoneRe.MatchString(text):
		return "model"
	case contextRe.MatchString(text):
		return "context"
	case sandboxRe.MatchString(text):
		return "sandbox"
	case transientRe.MatchString(text):
		return "transient"
	}
	return "task"
}
