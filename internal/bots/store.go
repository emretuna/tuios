package bots

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/atomicfile"
	"github.com/Gaurav-Gosain/tuios/internal/errfmt"
	"github.com/Gaurav-Gosain/tuios/internal/jsonx"
)

const maxRunsRetained = 200

const (
	RunStatusRunning = "running"
	RunStatusDone    = "done"
	RunStatusErrored = "errored"
	RunStatusStopped = "stopped"
	RunStatusTimeout = "timeout"
)

// RunRecord captures one execution of a bot.
type RunRecord struct {
	RunID       string `json:"run_id"`
	BotID       string `json:"bot_id"`
	Trigger     string `json:"trigger"`
	RuntimeMode string `json:"runtime_mode"`
	Status      string `json:"status"`
	StartedAt   int64  `json:"started_at"`
	EndedAt     int64  `json:"ended_at,omitempty"`
	Session     string `json:"session,omitempty"`
	WindowID    string `json:"window_id,omitempty"`
	Worktree    string `json:"worktree,omitempty"`
	Branch      string `json:"branch,omitempty"`
	Prompt      string `json:"prompt,omitempty"`
	Summary     string `json:"summary,omitempty"`
	Error       string `json:"error,omitempty"`
}

// BotState stores persisted scheduler and health metadata for a bot.
type BotState struct {
	LastRunAt           int64  `json:"last_run_at,omitempty"`
	LastSuccessAt       int64  `json:"last_success_at,omitempty"`
	NextRunAt           int64  `json:"next_run_at,omitempty"`
	ConsecutiveFailures int    `json:"consecutive_failures,omitempty"`
	AutoPaused          bool   `json:"auto_paused,omitempty"`
	AutoPauseReason     string `json:"auto_pause_reason,omitempty"`
	LastRunID           string `json:"last_run_id,omitempty"`
	LastStatus          string `json:"last_status,omitempty"`
}

// BotRecord bundles a bot manifest with its directory paths and runtime state.
type BotRecord struct {
	Manifest   BotManifest `json:"manifest"`
	Dir        string      `json:"dir"`
	SoulPath   string      `json:"soul_path"`
	MemoryPath string      `json:"memory_path"`
	State      BotState    `json:"state"`
}

// Store manages bot files under <configDir>/bots and state under <stateDir>/bots.
type Store struct {
	mu        sync.Mutex
	configDir string
	stateDir  string
}

// NewStore returns a Store rooted at configBotsDir and stateBotsDir.
func NewStore(configBotsDir, stateBotsDir string) *Store {
	return &Store{
		configDir: configBotsDir,
		stateDir:  stateBotsDir,
	}
}

// ConfigBotsDir resolves <activeConfigDir>/bots from the active config.toml path.
func ConfigBotsDir(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "bots")
}

// DefaultStateBotsDir returns the XDG state directory for bot run logs and state.
func DefaultStateBotsDir() string {
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "tuios", "bots")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "tuios", "bots")
}

// BotDir returns the directory of a bot inside the active config dir.
func (s *Store) BotDir(id string) string {
	return filepath.Join(s.configDir, id)
}

func (s *Store) botStateDir(id string) string {
	return filepath.Join(s.stateDir, id)
}

// List reads all valid bots in <configDir>/bots sorted by ID.
func (s *Store) List() ([]BotRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.configDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []BotRecord
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if err := ValidateID(e.Name()); err != nil {
			continue
		}
		rec, err := s.readBotLocked(e.Name())
		if err != nil {
			continue
		}
		out = append(out, *rec)
	}
	slices.SortFunc(out, func(a, b BotRecord) int {
		return strings.Compare(a.Manifest.ID, b.Manifest.ID)
	})
	return out, nil
}

// Get reads a single bot by ID.
func (s *Store) Get(id string) (*BotRecord, error) {
	if err := ValidateID(id); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readBotLocked(id)
}

func (s *Store) readBotLocked(id string) (*BotRecord, error) {
	dir := s.BotDir(id)
	raw, err := os.ReadFile(filepath.Join(dir, "bot.toml"))
	if err != nil {
		return nil, err
	}
	m, err := ParseManifest(raw)
	if err != nil {
		return nil, err
	}
	if m.ID != id {
		return nil, errfmt.Errorf("bot directory %q does not match manifest id %q", id, m.ID)
	}
	st, _ := s.readStateLocked(id)
	return &BotRecord{
		Manifest:   *m,
		Dir:        dir,
		SoulPath:   filepath.Join(dir, "SOUL.md"),
		MemoryPath: filepath.Join(dir, "MEMORY.md"),
		State:      st,
	}, nil
}

// Create writes a new bot directory with bot.toml, SOUL.md, and MEMORY.md.
func (s *Store) Create(m *BotManifest, soul, memory string) (*BotRecord, error) {
	m.NormalizeDefaults()
	if err := m.Validate(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.BotDir(m.ID)
	if _, err := os.Stat(filepath.Join(dir, "bot.toml")); err == nil {
		return nil, errfmt.Errorf("bot %q already exists", m.ID)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	raw, err := MarshalManifest(m)
	if err != nil {
		return nil, err
	}
	if err := atomicfile.Write(filepath.Join(dir, "bot.toml"), raw, 0o600, true); err != nil {
		return nil, err
	}
	if strings.TrimSpace(soul) == "" {
		soul = defaultSoulMarkdown(m)
	}
	if strings.TrimSpace(memory) == "" {
		memory = defaultMemoryMarkdown(m)
	}
	if err := atomicfile.Write(filepath.Join(dir, "SOUL.md"), []byte(soul), 0o600, true); err != nil {
		return nil, err
	}
	if err := atomicfile.Write(filepath.Join(dir, "MEMORY.md"), []byte(memory), 0o600, true); err != nil {
		return nil, err
	}
	return s.readBotLocked(m.ID)
}

// Save updates bot.toml (and optionally SOUL.md / MEMORY.md when non-nil).
func (s *Store) Save(m *BotManifest, soul, memory *string) (*BotRecord, error) {
	m.NormalizeDefaults()
	if err := m.Validate(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.BotDir(m.ID)
	if _, err := os.Stat(filepath.Join(dir, "bot.toml")); err != nil {
		return nil, errfmt.Errorf("bot %q does not exist", m.ID)
	}
	raw, err := MarshalManifest(m)
	if err != nil {
		return nil, err
	}
	if err := atomicfile.Write(filepath.Join(dir, "bot.toml"), raw, 0o600, true); err != nil {
		return nil, err
	}
	if soul != nil {
		if err := atomicfile.Write(filepath.Join(dir, "SOUL.md"), []byte(*soul), 0o600, true); err != nil {
			return nil, err
		}
	}
	if memory != nil {
		if err := atomicfile.Write(filepath.Join(dir, "MEMORY.md"), []byte(*memory), 0o600, true); err != nil {
			return nil, err
		}
	}
	return s.readBotLocked(m.ID)
}

// Delete removes the bot's config directory and runtime state directory.
func (s *Store) Delete(id string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.BotDir(id)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return errfmt.Errorf("bot %q does not exist", id)
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	_ = os.RemoveAll(s.botStateDir(id))
	return nil
}

// ReadFiles returns the current contents of SOUL.md and MEMORY.md.
func (s *Store) ReadFiles(id string) (soul string, memory string, err error) {
	if err := ValidateID(id); err != nil {
		return "", "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.BotDir(id)
	sb, _ := os.ReadFile(filepath.Join(dir, "SOUL.md"))
	mb, _ := os.ReadFile(filepath.Join(dir, "MEMORY.md"))
	return string(sb), string(mb), nil
}

// ReadState reads persisted BotState for id.
func (s *Store) ReadState(id string) (BotState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readStateLocked(id)
}

func (s *Store) readStateLocked(id string) (BotState, error) {
	var st BotState
	raw, err := os.ReadFile(filepath.Join(s.botStateDir(id), "state.json"))
	if err != nil {
		return st, err
	}
	if err := jsonx.Unmarshal(raw, &st); err != nil {
		return BotState{}, err
	}
	return st, nil
}

// WriteState persists BotState for id.
func (s *Store) WriteState(id string, st BotState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.botStateDir(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := jsonx.Marshal(st)
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(dir, "state.json"), raw, 0o600, false)
}

// RecordRun inserts or updates a run record in runs.jsonl, keeping at most maxRunsRetained entries.
func (s *Store) RecordRun(rec RunRecord) error {
	if err := ValidateID(rec.BotID); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.botStateDir(rec.BotID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	runs, _ := s.readRunsLocked(rec.BotID)
	replaced := false
	for i := range runs {
		if runs[i].RunID == rec.RunID {
			runs[i] = rec
			replaced = true
			break
		}
	}
	if !replaced {
		runs = append(runs, rec)
	}
	if len(runs) > maxRunsRetained {
		runs = runs[len(runs)-maxRunsRetained:]
	}
	var buf strings.Builder
	for _, r := range runs {
		line, err := jsonx.Marshal(r)
		if err != nil {
			return err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	return atomicfile.Write(filepath.Join(dir, "runs.jsonl"), []byte(buf.String()), 0o600, false)
}

// ListRuns returns run records for a bot ordered newest-first.
func (s *Store) ListRuns(id string, limit int) ([]RunRecord, error) {
	if err := ValidateID(id); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	runs, err := s.readRunsLocked(id)
	if err != nil {
		return nil, err
	}
	slices.Reverse(runs)
	if limit > 0 && len(runs) > limit {
		runs = runs[:limit]
	}
	return runs, nil
}

func (s *Store) readRunsLocked(id string) ([]RunRecord, error) {
	f, err := os.Open(filepath.Join(s.botStateDir(id), "runs.jsonl"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out []RunRecord
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r RunRecord
		if err := jsonx.Unmarshal([]byte(line), &r); err == nil && r.RunID != "" {
			out = append(out, r)
		}
	}
	return out, sc.Err()
}

// ComputeNextRun updates NextRunAt from triggers and current state.
func ComputeNextRun(m BotManifest, st BotState, now time.Time) int64 {
	if !m.Enabled || st.AutoPaused {
		return 0
	}
	var last time.Time
	if st.LastRunAt > 0 {
		last = time.Unix(0, st.LastRunAt)
	}
	next, ok := NextScheduledFire(m.Triggers, now, last)
	if !ok {
		return 0
	}
	return next.UnixNano()
}

func defaultSoulMarkdown(m *BotManifest) string {
	return "# " + m.Name + "\n\n" +
		"## Role\n" + m.Description + "\n\n" +
		"## Guidelines\n" +
		"- Read MEMORY.md before starting and update it with durable findings before finishing.\n" +
		"- Send concise updates or blockers to the user via `tuios send-agent-message -w human` or `tuios ask-human`.\n"
}

func defaultMemoryMarkdown(m *BotManifest) string {
	return "# " + m.Name + " Memory\n\n" +
		"## Context\n\n" +
		"## Learned Conventions\n\n" +
		"## Recent Runs\n"
}
