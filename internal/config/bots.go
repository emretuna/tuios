package config

// BotsConfig is the [bots] table: daemon-wide bot scheduler settings.
// Outside the option registry like [agents]; see file_keys.go.
type BotsConfig struct {
	Enabled       *bool  `toml:"enabled,omitempty"`
	MaxConcurrent int    `toml:"max_concurrent,omitempty"`
	QuietHours    string `toml:"quiet_hours,omitempty"`
}

// On reports whether bots are on. They are unless the file says enabled = false.
func (b BotsConfig) On() bool { return b.Enabled == nil || *b.Enabled }

// DefaultBotsMaxConcurrent is the global cap when max_concurrent is unset.
const DefaultBotsMaxConcurrent = 3

// ResolvedMaxConcurrent is max_concurrent, or the default when unset.
func (b BotsConfig) ResolvedMaxConcurrent() int {
	if b.MaxConcurrent <= 0 {
		return DefaultBotsMaxConcurrent
	}
	return b.MaxConcurrent
}
