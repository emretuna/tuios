package bots

import (
	"bytes"
	"slices"
	"strings"
	"text/template"

	"github.com/Gaurav-Gosain/tuios/internal/errfmt"
	"github.com/pelletier/go-toml/v2"
)

const (
	ArgString   = "string"
	ArgEnum     = "enum"
	ArgPath     = "path"
	ArgBool     = "bool"
	ArgSchedule = "schedule"
)

// TemplateArg defines one configurable parameter exposed by a bot template.
type TemplateArg struct {
	Name        string   `toml:"name" json:"name"`
	Label       string   `toml:"label" json:"label"`
	Type        string   `toml:"type" json:"type"`
	Default     string   `toml:"default,omitempty" json:"default,omitempty"`
	Required    bool     `toml:"required,omitempty" json:"required,omitempty"`
	Description string   `toml:"description,omitempty" json:"description,omitempty"`
	Options     []string `toml:"options,omitempty" json:"options,omitempty"`
}

// Template describes a built-in starter bot template.
type Template struct {
	ID                 string        `toml:"id" json:"id"`
	Category           string        `toml:"category" json:"category"`
	Name               string        `toml:"name" json:"name"`
	Description        string        `toml:"description" json:"description"`
	DefaultRuntimeMode string        `toml:"default_runtime_mode" json:"default_runtime_mode"`
	DefaultAgent       string        `toml:"default_agent" json:"default_agent"`
	DefaultIsolation   string        `toml:"default_isolation" json:"default_isolation"`
	DefaultGrants      []string      `toml:"default_grants,omitempty" json:"default_grants,omitempty"`
	DefaultTrigger     string        `toml:"default_trigger,omitempty" json:"default_trigger,omitempty"`
	DefaultTask        string        `toml:"default_task" json:"default_task"`
	Args               []TemplateArg `toml:"arg,omitempty" json:"args,omitempty"`
	SoulTemplate       string        `toml:"-" json:"soul_template"`
	MemoryTemplate     string        `toml:"-" json:"memory_template"`
}

// InstantiationOptions holds user choices when creating a bot from a template.
type InstantiationOptions struct {
	ID          string
	Name        string
	Description string
	RuntimeMode string
	Agent       string
	Preset      string
	Model       string
	Effort      string
	Cwd         string
	Session     string
	Isolation   string
	BaseBranch  string
	Grants      []string
	Enabled     *bool
	Triggers    []Trigger
	Args        map[string]string
}

// ValidateArgs resolves defaults and validates user-supplied template arguments.
func (t *Template) ValidateArgs(provided map[string]string) (map[string]string, error) {
	resolved := make(map[string]string, len(t.Args))
	known := make(map[string]TemplateArg, len(t.Args))
	for _, a := range t.Args {
		known[a.Name] = a
		val := a.Default
		if v, ok := provided[a.Name]; ok {
			val = strings.TrimSpace(v)
		}
		if a.Required && val == "" {
			return nil, errfmt.Errorf("template %q requires argument %q", t.ID, a.Name)
		}
		if val != "" {
			switch a.Type {
			case ArgEnum:
				if len(a.Options) > 0 && !slices.Contains(a.Options, val) {
					return nil, errfmt.Errorf("argument %q=%q must be one of %s", a.Name, val, strings.Join(a.Options, ", "))
				}
			case ArgBool:
				low := strings.ToLower(val)
				if low != "true" && low != "false" {
					return nil, errfmt.Errorf("argument %q=%q must be true or false", a.Name, val)
				}
				val = low
			case ArgSchedule:
				if _, err := ParseScheduleSpec(val); err != nil {
					return nil, errfmt.Errorf("argument %q: %w", a.Name, err)
				}
			}
		}
		resolved[a.Name] = val
	}
	for k := range provided {
		if _, ok := known[k]; !ok {
			return nil, errfmt.Errorf("unknown template argument %q for template %q", k, t.ID)
		}
	}
	return resolved, nil
}

// Instantiate renders a BotManifest, SOUL.md, and MEMORY.md from the template.
func (t *Template) Instantiate(opts InstantiationOptions) (*BotManifest, string, string, error) {
	if err := ValidateID(opts.ID); err != nil {
		return nil, "", "", err
	}
	args, err := t.ValidateArgs(opts.Args)
	if err != nil {
		return nil, "", "", err
	}

	task, err := renderTemplateText("task", t.DefaultTask, args)
	if err != nil {
		return nil, "", "", err
	}
	soul, err := renderTemplateText("soul", t.SoulTemplate, args)
	if err != nil {
		return nil, "", "", err
	}
	memory, err := renderTemplateText("memory", t.MemoryTemplate, args)
	if err != nil {
		return nil, "", "", err
	}

	enabled := true
	if opts.Enabled != nil {
		enabled = *opts.Enabled
	}
	runtimeMode := opts.RuntimeMode
	if runtimeMode == "" {
		runtimeMode = t.DefaultRuntimeMode
	}
	agent := opts.Agent
	if agent == "" && opts.Preset == "" {
		agent = t.DefaultAgent
	}
	isolation := opts.Isolation
	if isolation == "" {
		isolation = t.DefaultIsolation
	}
	grants := slices.Clone(t.DefaultGrants)
	if len(opts.Grants) > 0 {
		grants = slices.Clone(opts.Grants)
	}
	triggers := slices.Clone(opts.Triggers)
	if len(triggers) == 0 {
		if schedSpec, ok := args["schedule"]; ok && schedSpec != "" {
			tr, err := ParseScheduleSpec(schedSpec)
			if err != nil {
				return nil, "", "", err
			}
			triggers = []Trigger{tr}
		} else if t.DefaultTrigger != "" {
			tr, err := ParseScheduleSpec(t.DefaultTrigger)
			if err != nil {
				return nil, "", "", err
			}
			triggers = []Trigger{tr}
		}
	}
	name := opts.Name
	if name == "" {
		name = t.Name
	}
	desc := opts.Description
	if desc == "" {
		desc = t.Description
	}
	baseBranch := opts.BaseBranch
	if baseBranch == "" {
		baseBranch = args["base_branch"]
	}

	m := &BotManifest{
		ID:           opts.ID,
		Name:         name,
		Description:  desc,
		Template:     t.ID,
		Enabled:      enabled,
		RuntimeMode:  runtimeMode,
		Agent:        agent,
		Preset:       opts.Preset,
		Model:        opts.Model,
		Effort:       opts.Effort,
		Grants:       grants,
		Cwd:          opts.Cwd,
		Session:      opts.Session,
		Isolation:    isolation,
		BaseBranch:   baseBranch,
		Task:         strings.TrimSpace(task),
		TemplateArgs: args,
		Triggers:     triggers,
	}
	m.NormalizeDefaults()
	if err := m.Validate(); err != nil {
		return nil, "", "", err
	}
	return m, soul, memory, nil
}

func renderTemplateText(name, src string, data map[string]string) (string, error) {
	tmpl, err := template.New(name).Option("missingkey=error").Parse(src)
	if err != nil {
		return "", errfmt.Errorf("parse %s template: %w", name, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", errfmt.Errorf("render %s template: %w", name, err)
	}
	return buf.String(), nil
}

func parseTemplateTOML(data []byte) (*Template, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	var t Template
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return nil, errfmt.Errorf("parse template.toml: %w", err)
	}
	if t.ID == "" {
		return nil, errfmt.Errorf("template.toml missing id")
	}
	if t.DefaultRuntimeMode == "" {
		t.DefaultRuntimeMode = RuntimeTUI
	}
	if t.DefaultAgent == "" {
		t.DefaultAgent = DefaultAgent
	}
	if t.DefaultIsolation == "" {
		t.DefaultIsolation = IsolationShared
	}
	for _, a := range t.Args {
		if a.Name == "" {
			return nil, errfmt.Errorf("template %q has arg with empty name", t.ID)
		}
		if a.Type == "" {
			return nil, errfmt.Errorf("template %q arg %q missing type", t.ID, a.Name)
		}
	}
	return &t, nil
}
