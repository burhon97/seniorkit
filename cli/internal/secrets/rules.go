package secrets

import "regexp"

// Rule is one secret pattern.
type Rule struct {
	ID          string
	Description string
	// Keywords prefilter lines cheaply: at least one (lowercase) must appear
	// in the lowercased line before the regex runs.
	Keywords []string
	Re       *regexp.Regexp
	// Group is the capture group holding the secret value; 0 is the whole match.
	Group int
	// MinEntropy rejects low-entropy values (Shannon bits per char); 0 disables.
	MinEntropy float64
	// Generic rules match on variable names, not a provider format, so
	// placeholder values are filtered more aggressively.
	Generic bool
	// Anchors, when set, replace the unanchored search: Re must start with ^
	// and every repeat in it must be bounded ({0,64}, not *), or a line dense
	// with anchors costs the square of its length (each start can read to
	// the end of the line).
	// and is tried only at each occurrence of an anchor. A regex without a
	// literal prefix otherwise restarts at every byte of every line.
	Anchors []string
	// Fold rules are written in lowercase and run against the ASCII-lowercased
	// line: much faster than (?i), and byte offsets still map to the original.
	Fold bool
	// Provider rules have a recognizable format and are safe to apply to
	// command lines as well as files.
	Provider bool
}

// Rules is the built-in rule set, shared by the hooks and audit.
var Rules = []Rule{
	{
		ID: "aws-access-key", Description: "AWS access key ID", Provider: true,
		Keywords: []string{"akia", "asia"},
		Re:       regexp.MustCompile(`\b((?:AKIA|ASIA)[0-9A-Z]{16})\b`), Group: 1,
	},
	{
		ID: "aws-secret-key", Description: "AWS secret access key", Provider: true,
		Keywords: []string{"aws"}, Anchors: []string{"aws"},
		Re: regexp.MustCompile(`^aws_?secret_?(?:access_?)?key\w{0,64}["']?\s*[:=]\s*["']?([a-z0-9/+=]{40})\b`), Group: 1,
		MinEntropy: 3.5, Fold: true,
	},
	{
		ID: "gcp-api-key", Description: "Google API key", Provider: true,
		Keywords: []string{"aiza"},
		Re:       regexp.MustCompile(`\b(AIza[0-9A-Za-z_-]{35})\b`), Group: 1,
	},
	{
		ID: "github-token", Description: "GitHub token", Provider: true,
		Keywords: []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"},
		Re:       regexp.MustCompile(`\b((?:gh[pousr]_[A-Za-z0-9]{36,255})|(?:github_pat_[A-Za-z0-9_]{60,255}))\b`), Group: 1,
	},
	{
		ID: "gitlab-token", Description: "GitLab personal access token", Provider: true,
		Keywords: []string{"glpat-"},
		Re:       regexp.MustCompile(`\b(glpat-[A-Za-z0-9_-]{20,})\b`), Group: 1,
	},
	{
		ID: "stripe-key", Description: "Stripe live secret key", Provider: true,
		Keywords: []string{"sk_live_", "rk_live_"},
		Re:       regexp.MustCompile(`\b((?:sk|rk)_live_[0-9A-Za-z]{24,})\b`), Group: 1,
	},
	{
		ID: "slack-token", Description: "Slack token", Provider: true,
		Keywords: []string{"xox"},
		Re:       regexp.MustCompile(`\b(xox[baprs]-[0-9A-Za-z-]{10,})\b`), Group: 1,
	},
	{
		ID: "slack-webhook", Description: "Slack incoming webhook URL", Provider: true,
		Keywords: []string{"hooks.slack.com"},
		Re:       regexp.MustCompile(`(https://hooks\.slack\.com/services/T[0-9A-Z]{8,}/B[0-9A-Z]{8,}/[0-9A-Za-z]{20,})`), Group: 1,
	},
	{
		ID: "openai-key", Description: "OpenAI API key", Provider: true,
		Keywords: []string{"sk-"},
		Re:       regexp.MustCompile(`\b(sk-(?:proj-|svcacct-|admin-)?[A-Za-z0-9_-]{20,}T3BlbkFJ[A-Za-z0-9_-]{20,})\b`), Group: 1,
	},
	{
		ID: "anthropic-key", Description: "Anthropic API key", Provider: true,
		Keywords: []string{"sk-ant-"},
		Re:       regexp.MustCompile(`\b(sk-ant-(?:api|admin)\d{2}-[A-Za-z0-9_-]{80,})`), Group: 1,
	},
	{
		ID: "sendgrid-key", Description: "SendGrid API key", Provider: true,
		Keywords: []string{"sg."},
		Re:       regexp.MustCompile(`\b(SG\.[A-Za-z0-9_-]{22}\.[A-Za-z0-9_-]{43})\b`), Group: 1,
	},
	{
		ID: "npm-token", Description: "npm access token", Provider: true,
		Keywords: []string{"npm_"},
		Re:       regexp.MustCompile(`\b(npm_[A-Za-z0-9]{36})\b`), Group: 1,
	},
	{
		ID: "private-key", Description: "private key", Provider: true,
		Keywords: []string{"private key"},
		Re:       regexp.MustCompile(`-----BEGIN ((?:RSA |EC |DSA |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY(?: BLOCK)?)-----`), Group: 1,
	},
	{
		ID: "jwt", Description: "JSON Web Token", Provider: true,
		Keywords: []string{"eyj"},
		Re:       regexp.MustCompile(`\b(eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,})`), Group: 1,
	},
	{
		ID: "database-url", Description: "connection string with a password",
		Keywords: []string{"://"},
		Re:       regexp.MustCompile(`\b(?:postgres(?:ql)?|mysql|mariadb|mongodb(?:\+srv)?|redis|rediss|amqps?)://[^:@\s/"'` + "`" + `]+:([^@\s"'` + "`" + `]{8,})@`), Group: 1,
		MinEntropy: 3.0, Generic: true,
	},
	{
		ID: "generic-assignment", Description: "hardcoded secret assigned to a variable",
		Keywords: []string{"pass", "secret", "token", "key", "credential"},
		Anchors:  []string{"pass", "secret", "token", "credential", "api", "auth", "access", "private", "client"},
		Re: regexp.MustCompile(`^(?:password|passwd|secret|token|(?:api|auth|access|private)_?key|client_?secret|credentials?)[\w.-]{0,64}["']?\s*(?::=|=>|[:=])\s*` +
			"[\"'`]" + `([^"'` + "`" + `\s]{8,})` + "[\"'`]"), Group: 1,
		MinEntropy: 3.0, Generic: true, Fold: true,
	},
	{
		ID: "dotenv-assignment", Description: "secret in an env-style assignment",
		Keywords: []string{"pass", "secret", "token", "key"},
		Re:       regexp.MustCompile(`^\s*(?:export\s+)?[A-Z0-9_]*(?:PASSWORD|PASSWD|SECRET|TOKEN|API_KEY|PRIVATE_KEY|ACCESS_KEY)[A-Z0-9_]*\s*=\s*([^\s"'#$]{8,})\s*$`), Group: 1,
		MinEntropy: 3.0, Generic: true,
	},
}
