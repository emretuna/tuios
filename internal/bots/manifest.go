package bots

import (
	"bytes"
	"slices"
	"strings"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/errfmt"
	"github.com/pelletier/go-toml/v2"
)

const (
	RuntimeTUI   = "tui"
	RuntimeACP   = "acp"
	RuntimeCodex = "codex"
)

const (
	IsolationShared   = "shared"
	IsolationWorktree = "worktree"
)

const (
	TriggerManual   = "manual"
	TriggerInterval = "interval"
	TriggerCron     = "cron"
	TriggerOnce     = "once"
	TriggerEvent    = "event"
)

const (
	OverlapSkip  = "skip"
	OverlapQueue = "queue"
	OverlapAllow = "allow"
)

const (
	KeepPaneOnError = "on_error"
	KeepPaneAlways  = "always"
	KeepPaneNever   = "never"
)

const (
	DefaultAgent                  = "claude"
	DefaultOverlap                = OverlapSkip
	DefaultKeepPane               = KeepPaneOnError
	DefaultMaxConcurrent          = 1
	DefaultMaxConsecutiveFailures = 3
	DefaultTimeout                = "30m"
)

// RuntimeModes lists every valid runtime_mode value.
var RuntimeModes = []string{RuntimeTUI, RuntimeACP, RuntimeCodex}

// IsolationModes lists every valid isolation value.
var IsolationModes = []string{IsolationShared, IsolationWorktree}

// TriggerKinds lists every valid trigger kind.
var TriggerKinds = []string{TriggerManual, TriggerInterval, TriggerCron, TriggerOnce, TriggerEvent}

// OverlapPolicies lists every valid overlap policy.
var OverlapPolicies = []string{OverlapSkip, OverlapQueue, OverlapAllow}

// KeepPanePolicies lists every valid keep_pane policy.
var KeepPanePolicies = []string{KeepPaneOnError, KeepPaneAlways, KeepPaneNever}

// Trigger describes one condition that starts a bot run.
type Trigger struct {
	Kind   string   `toml:"kind" json:"kind"`
	Every  string   `toml:"every,omitempty" json:"every,omitempty"`
	Expr   string   `toml:"expr,omitempty" json:"expr,omitempty"`
	TZ     string   `toml:"tz,omitempty" json:"tz,omitempty"`
	At     string   `toml:"at,omitempty" json:"at,omitempty"`
	On     []string `toml:"on,omitempty" json:"on,omitempty"`
	Filter string   `toml:"filter,omitempty" json:"filter,omitempty"`
}

// BotManifest is the parsed bot.toml definition stored in <configDir>/bots/<id>/.
type BotManifest struct {
	ID                     string            `toml:"id" json:"id"`
	Name                   string            `toml:"name" json:"name"`
	Description            string            `toml:"description,omitempty" json:"description,omitempty"`
	Template               string            `toml:"template,omitempty" json:"template,omitempty"`
	Enabled                bool              `toml:"enabled" json:"enabled"`
	RuntimeMode            string            `toml:"runtime_mode" json:"runtime_mode"`
	Agent                  string            `toml:"agent" json:"agent"`
	Preset                 string            `toml:"preset,omitempty" json:"preset,omitempty"`
	Model                  string            `toml:"model,omitempty" json:"model,omitempty"`
	Effort                 string            `toml:"effort,omitempty" json:"effort,omitempty"`
	PermissionMode         string            `toml:"permission_mode,omitempty" json:"permission_mode,omitempty"`
	Args                   []string          `toml:"args,omitempty" json:"args,omitempty"`
	Env                    map[string]string `toml:"env,omitempty" json:"env,omitempty"`
	Grants                 []string          `toml:"grants,omitempty" json:"grants,omitempty"`
	Cwd                    string            `toml:"cwd,omitempty" json:"cwd,omitempty"`
	Session                string            `toml:"session,omitempty" json:"session,omitempty"`
	Isolation              string            `toml:"isolation,omitempty" json:"isolation,omitempty"`
	BaseBranch             string            `toml:"base_branch,omitempty" json:"base_branch,omitempty"`
	Overlap                string            `toml:"overlap,omitempty" json:"overlap,omitempty"`
	MaxConcurrent          int               `toml:"max_concurrent,omitempty" json:"max_concurrent,omitempty"`
	QuietHours             string            `toml:"quiet_hours,omitempty" json:"quiet_hours,omitempty"`
	Timeout                string            `toml:"timeout,omitempty" json:"timeout,omitempty"`
	KeepPane               string            `toml:"keep_pane,omitempty" json:"keep_pane,omitempty"`
	MaxConsecutiveFailures int               `toml:"max_consecutive_failures,omitempty" json:"max_consecutive_failures,omitempty"`
	Task                   string            `toml:"task" json:"task"`
	TemplateArgs           map[string]string `toml:"template_args,omitempty" json:"template_args,omitempty"`
	Triggers               []Trigger         `toml:"trigger,omitempty" json:"triggers,omitempty"`
}

// ValidateID checks that id is a safe directory-friendly bot identifier.
func ValidateID(id string) error {
	if id == "" || len(id) > 64 {
		return errfmt.Errorf("bot id must be 1 to 64 characters")
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
		if !ok {
			return errfmt.Errorf("bot id %q may contain only lowercase letters, digits, '-' and '_'", id)
		}
		if i == 0 && (c == '-' || c == '_') {
			return errfmt.Errorf("bot id %q must start with a letter or digit", id)
		}
	}
	return nil
}

// NormalizeDefaults fills omitted optional fields with defaults.
func (m *BotManifest) NormalizeDefaults() {
	if m.Name == "" {
		m.Name = m.ID
	}
	if m.RuntimeMode == "" {
		m.RuntimeMode = RuntimeTUI
	}
	if m.Agent == "" && m.Preset == "" {
		m.Agent = DefaultAgent
	}
	if m.Isolation == "" {
		m.Isolation = IsolationShared
	}
	if m.Overlap == "" {
		m.Overlap = DefaultOverlap
	}
	if m.KeepPane == "" {
		m.KeepPane = DefaultKeepPane
	}
	if m.MaxConcurrent <= 0 {
		m.MaxConcurrent = DefaultMaxConcurrent
	}
	if m.MaxConsecutiveFailures <= 0 {
		m.MaxConsecutiveFailures = DefaultMaxConsecutiveFailures
	}
	if m.Timeout == "" {
		m.Timeout = DefaultTimeout
	}
	if len(m.Triggers) == 0 {
		m.Triggers = []Trigger{{Kind: TriggerManual}}
	}
}

// Validate checks every manifest field and trigger.
func (m *BotManifest) Validate() error {
	if err := ValidateID(m.ID); err != nil {
		return err
	}
	if !slices.Contains(RuntimeModes, m.RuntimeMode) {
		return errfmt.Errorf("invalid runtime_mode %q: want one of %s", m.RuntimeMode, strings.Join(RuntimeModes, ", "))
	}
	if strings.TrimSpace(m.Agent) == "" && strings.TrimSpace(m.Preset) == "" {
		return errfmt.Errorf("either agent or preset is required")
	}
	if !slices.Contains(IsolationModes, m.Isolation) {
		return errfmt.Errorf("invalid isolation %q: want shared or worktree", m.Isolation)
	}
	if !slices.Contains(OverlapPolicies, m.Overlap) {
		return errfmt.Errorf("invalid overlap %q: want skip, queue or allow", m.Overlap)
	}
	if !slices.Contains(KeepPanePolicies, m.KeepPane) {
		return errfmt.Errorf("invalid keep_pane %q: want on_error, always or never", m.KeepPane)
	}
	if m.Timeout != "" {
		d, err := time.ParseDuration(m.Timeout)
		if err != nil || d <= 0 {
			return errfmt.Errorf("invalid timeout %q", m.Timeout)
		}
	}
	if _, _, err := ParseQuietHours(m.QuietHours); err != nil {
		return err
	}
	for _, g := range m.Grants {
		if g == "respond" || g == "admin" {
			return errfmt.Errorf("bot grant %q is not allowed in bot manifests", g)
		}
	}
	for i, tr := range m.Triggers {
		if err := tr.Validate(); err != nil {
			return errfmt.Errorf("trigger[%d]: %w", i, err)
		}
	}
	return nil
}

// Validate checks a single trigger entry.
func (t Trigger) Validate() error {
	if !slices.Contains(TriggerKinds, t.Kind) {
		return errfmt.Errorf("unknown trigger kind %q", t.Kind)
	}
	switch t.Kind {
	case TriggerInterval:
		d, err := time.ParseDuration(t.Every)
		if err != nil || d < 10*time.Second {
			return errfmt.Errorf("interval trigger needs every >= 10s, got %q", t.Every)
		}
	case TriggerCron:
		if _, err := ParseCron(t.Expr); err != nil {
			return err
		}
		if t.TZ != "" {
			if _, err := time.LoadLocation(t.TZ); err != nil {
				return errfmt.Errorf("unknown timezone %q", t.TZ)
			}
		}
	case TriggerOnce:
		if _, err := ParseTimestamp(t.At); err != nil {
			return err
		}
	case TriggerEvent:
		if len(t.On) == 0 {
			return errfmt.Errorf("event trigger needs at least one event in on")
		}
	}
	return nil
}

// ParseManifest decodes and validates a bot.toml document.
func ParseManifest(data []byte) (*BotManifest, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	var m BotManifest
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, errfmt.Errorf("parse bot.toml: %w", err)
	}
	m.NormalizeDefaults()
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

// MarshalManifest encodes a bot manifest to TOML.
func MarshalManifest(m *BotManifest) ([]byte, error) {
	return toml.Marshal(m)
}

// TimeoutDuration returns the parsed run timeout or 30m.
func (m *BotManifest) TimeoutDuration() time.Duration {
	if m.Timeout == "" {
		return 30 * time.Minute
	}
	d, err := time.ParseDuration(m.Timeout)
	if err != nil || d <= 0 {
		return 30 * time.Minute
	}
	return d
}

// SetTask replaces the task text a run is given.
func (m *BotManifest) SetTask(task string) { m.Task = task }
