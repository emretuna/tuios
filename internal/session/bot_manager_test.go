package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/bots"
	"github.com/Gaurav-Gosain/tuios/internal/hooks"
)

type fakeLauncher struct {
	mu     sync.Mutex
	calls  []json.RawMessage
	n      int
	fail   bool
	window string
}

func (f *fakeLauncher) launch(d *Daemon, cs *connState, params json.RawMessage) (any, *verbError) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, params)
	f.n++
	if f.fail {
		return nil, newVerbError(ErrVerbInternal, "boom")
	}
	win := f.window
	if win == "" {
		win = fmt.Sprintf("w%d", f.n)
	}
	return map[string]any{"window_id": win, "session": "bots"}, nil
}

func (f *fakeLauncher) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

var botTestNow = time.Date(2026, 1, 15, 10, 0, 0, 0, time.Local)

func newBotTestManager(t *testing.T, cfg botManagerConfig) (*Daemon, *botManager, *bots.Store, *fakeLauncher) {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(t.TempDir(), "run"))
	d := NewDaemon(&DaemonConfig{Version: "test"})
	t.Cleanup(func() { _ = d.shutdown() })
	tmp := t.TempDir()
	store := bots.NewStore(filepath.Join(tmp, "cfg", "bots"), filepath.Join(tmp, "state", "bots"))
	if cfg.MaxConcurrent == 0 {
		cfg.MaxConcurrent = 3
	}
	cfg.Enabled = true
	m := newBotManager(d, store, cfg)
	m.now = func() time.Time { return botTestNow }
	fl := &fakeLauncher{}
	m.startAgent = fl.launch
	d.bots = m
	return d, m, store, fl
}

func makeBot(t *testing.T, store *bots.Store, mutate func(*bots.BotManifest)) bots.BotManifest {
	t.Helper()
	man := bots.BotManifest{
		ID: "test-bot", Name: "Test Bot", Enabled: true, RuntimeMode: bots.RuntimeTUI,
		Agent: "claude", Isolation: bots.IsolationShared, Overlap: bots.OverlapSkip,
		KeepPane: bots.KeepPaneAlways, Task: "do the thing",
		Triggers: []bots.Trigger{{Kind: bots.TriggerManual}},
	}
	if mutate != nil {
		mutate(&man)
	}
	man.NormalizeDefaults()
	if _, err := store.Create(&man, "soul text", "memory text"); err != nil {
		t.Fatal(err)
	}
	return man
}

func finishRunViaEvent(m *botManager, window, state string) {
	m.handleEvent(streamEvent{Type: EventAgentState, Session: "bots", Window: window, State: state})
}

func TestBotLaunchParamsDispatch(t *testing.T) {
	_, m, store, _ := newBotTestManager(t, botManagerConfig{})
	man := makeBot(t, store, func(man *bots.BotManifest) { man.RuntimeMode = bots.RuntimeACP })
	rec, err := store.Get(man.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := m.launchParams(*rec, botRunRequest{botID: man.ID, trigger: "manual"}, "run-abcd1234")
	if err != nil {
		t.Fatal(err)
	}
	var p map[string]any
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if p["protocol"] != "acp" {
		t.Fatalf("protocol = %v, want acp", p["protocol"])
	}
	env := p["env"].(map[string]any)
	if _, ok := env["TUIOS_BOT_ID"]; ok {
		t.Fatalf("bot identity must ride the connState, not caller env: %v", env)
	}
	cs := &connState{botEnv: map[string]string{"TUIOS_BOT_ID": man.ID, "TUIOS_BOT_RUN_ID": "run-abcd1234"}}
	envList, _, verr := callerEnv(cs, map[string]string{"FOO": "bar"})
	if verr != nil {
		t.Fatal(verr)
	}
	joined := strings.Join(envList, " ")
	if !strings.Contains(joined, "TUIOS_BOT_ID="+man.ID) || !strings.Contains(joined, "TUIOS_BOT_RUN_ID=run-abcd1234") {
		t.Fatalf("callerEnv bot vars missing: %v", envList)
	}
	prompt := p["prompt"].(string)
	for _, want := range []string{"soul text", "memory text", "do the thing", "Run context: bot test-bot run run-abcd1234 triggered by manual"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q: %q", want, prompt)
		}
	}
	if p["session"] != "bots" || p["no_wait"] != true {
		t.Fatalf("session/no_wait = %v %v", p["session"], p["no_wait"])
	}
}

func TestBotSchedulerFiresCronIntervalOnce(t *testing.T) {
	for _, tc := range []struct {
		name string
		tr   bots.Trigger
	}{
		{"cron", bots.Trigger{Kind: bots.TriggerCron, Expr: "* * * * *"}},
		{"interval", bots.Trigger{Kind: bots.TriggerInterval, Every: "1h"}},
		{"once", bots.Trigger{Kind: bots.TriggerOnce, At: botTestNow.Add(-time.Hour).Format(time.RFC3339)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, m, store, fl := newBotTestManager(t, botManagerConfig{})
			man := makeBot(t, store, func(man *bots.BotManifest) { man.Triggers = []bots.Trigger{tc.tr} })
			_ = store.WriteState(man.ID, bots.BotState{NextRunAt: 1})
			m.tick()
			if fl.count() != 1 {
				t.Fatalf("tick fired %d launches, want 1", fl.count())
			}
			finishRunViaEvent(m, "w1", "working")
			finishRunViaEvent(m, "w1", "idle")
			m.tick()
			if tc.name == "once" && fl.count() != 1 {
				t.Fatalf("once fired %d launches across two ticks, want 1", fl.count())
			}
		})
	}
}

func TestBotOverlapSkipAndQuietHours(t *testing.T) {
	_, m, store, fl := newBotTestManager(t, botManagerConfig{QuietHours: "09:00-17:00"})
	man := makeBot(t, store, func(man *bots.BotManifest) {
		man.Triggers = []bots.Trigger{{Kind: bots.TriggerInterval, Every: "1h"}}
	})
	_ = store.WriteState(man.ID, bots.BotState{NextRunAt: 1})
	m.tick()
	if fl.count() != 0 {
		t.Fatalf("quiet hours: scheduled fired %d, want 0", fl.count())
	}
	st1, verr := m.startRun(botRunRequest{botID: man.ID, trigger: "manual"})
	if verr != nil || st1.Status != "running" {
		t.Fatalf("manual in quiet hours: %+v verr=%v", st1, verr)
	}
	st2, verr := m.startRun(botRunRequest{botID: man.ID, trigger: "manual"})
	if verr != nil || st2.Status != "skipped" {
		t.Fatalf("overlap skip: %+v verr=%v, want skipped", st2, verr)
	}
	if fl.count() != 1 {
		t.Fatalf("launches = %d, want 1", fl.count())
	}
}

func TestBotAutoPauseAfterFailures(t *testing.T) {
	_, m, store, fl := newBotTestManager(t, botManagerConfig{})
	man := makeBot(t, store, func(man *bots.BotManifest) {
		man.Triggers = []bots.Trigger{{Kind: bots.TriggerInterval, Every: "1h"}}
	})
	for i := range 3 {
		st, verr := m.startRun(botRunRequest{botID: man.ID, trigger: "manual"})
		if verr != nil || st.Status != "running" {
			t.Fatalf("run %d: %+v %v", i, st, verr)
		}
		win := fmt.Sprintf("w%d", i+1)
		finishRunViaEvent(m, win, "errored")
	}
	bs, err := store.ReadState(man.ID)
	if err != nil || !bs.AutoPaused {
		t.Fatalf("state after 3 failures = %+v err=%v, want AutoPaused", bs, err)
	}
	_ = store.WriteState(man.ID, bots.BotState{AutoPaused: bs.AutoPaused, AutoPauseReason: bs.AutoPauseReason, NextRunAt: 1,
		LastRunAt: bs.LastRunAt, ConsecutiveFailures: bs.ConsecutiveFailures, LastRunID: bs.LastRunID, LastStatus: bs.LastStatus})
	before := fl.count()
	m.tick()
	if fl.count() != before {
		t.Fatal("paused bot fired on tick")
	}
	st, verr := m.startRun(botRunRequest{botID: man.ID, trigger: "manual"})
	if verr != nil || st.Status != "running" {
		t.Fatalf("manual after pause: %+v %v", st, verr)
	}
	bs, _ = store.ReadState(man.ID)
	if bs.AutoPaused {
		t.Fatal("manual run should clear AutoPaused")
	}
}

func TestBotAttentionIdentity(t *testing.T) {
	d, m, store, fl := newBotTestManager(t, botManagerConfig{})
	fl.window = "w1"
	man := makeBot(t, store, nil)
	st, verr := m.startRun(botRunRequest{botID: man.ID, trigger: "manual"})
	if verr != nil || st.Status != "running" {
		t.Fatalf("start: %+v %v", st, verr)
	}
	d.attention.mu.Lock()
	d.attention.upsertLocked(AttentionItem{Kind: "question", Session: "bots", Window: "w1", Name: "bot"})
	var got *AttentionItem
	for _, it := range d.attention.items {
		got = it
	}
	d.attention.mu.Unlock()
	if got == nil || got.BotID != man.ID || got.BotRunID != st.RunID {
		t.Fatalf("attention item = %+v, want bot %s run %s", got, man.ID, st.RunID)
	}
}

func TestBotHooksFire(t *testing.T) {
	d, m, store, fl := newBotTestManager(t, botManagerConfig{})
	out := filepath.Join(t.TempDir(), "hooks.log")
	hm := hooks.NewManager()
	script := fmt.Sprintf("printf '%%s|%%s|%%s\\n' \"$TUIOS_EVENT\" \"$TUIOS_BOT_ID\" \"$TUIOS_BOT_OUTCOME\" >> %s", out)
	for _, ev := range []hooks.Event{hooks.AfterBotRunStarted, hooks.AfterBotRunFinished, hooks.AfterBotRunFailed, hooks.AfterBotPaused} {
		hm.Register(ev, script)
	}
	d.hooks = hm
	man := makeBot(t, store, nil)
	if _, verr := m.startRun(botRunRequest{botID: man.ID, trigger: "manual"}); verr != nil {
		t.Fatal(verr)
	}
	_ = fl
	finishRunViaEvent(m, "w1", "working")
	finishRunViaEvent(m, "w1", "idle")
	deadline := time.Now().Add(3 * time.Second)
	var content string
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(out)
		if err == nil {
			content = string(b)
			if strings.Contains(content, "bot-run-finished") {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	for i := range 3 {
		win := fmt.Sprintf("w%d", i+2)
		fl.window = win
		if _, verr := m.startRun(botRunRequest{botID: man.ID, trigger: "manual"}); verr != nil {
			t.Fatal(verr)
		}
		finishRunViaEvent(m, win, "errored")
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(out)
		if err == nil {
			content = string(b)
			if strings.Contains(content, "bot-paused") {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, want := range []string{"bot-run-started|test-bot|running", "bot-run-finished|test-bot|done", "bot-run-failed|test-bot|errored", "bot-paused|test-bot|errored"} {
		if !strings.Contains(content, want) {
			t.Fatalf("hook log %q missing %q", content, want)
		}
	}
}

func TestBotScheduledOverlapDecidedAtDueTime(t *testing.T) {
	for _, tc := range []struct {
		name    string
		overlap string
		want    int
	}{
		{"allow", bots.OverlapAllow, 2},
		{"skip", bots.OverlapSkip, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, m, store, fl := newBotTestManager(t, botManagerConfig{})
			man := makeBot(t, store, func(man *bots.BotManifest) {
				man.Triggers = []bots.Trigger{{Kind: bots.TriggerInterval, Every: "1h"}}
				man.Overlap = tc.overlap
				man.KeepPane = bots.KeepPaneAlways
			})
			if _, verr := m.startRun(botRunRequest{botID: man.ID, trigger: "manual"}); verr != nil {
				t.Fatal(verr)
			}
			st, _ := store.ReadState(man.ID)
			st.NextRunAt = 1
			_ = store.WriteState(man.ID, st)
			m.tick()
			if fl.count() != tc.want {
				t.Fatalf("launches = %d, want %d (overlap %s)", fl.count(), tc.want, tc.overlap)
			}
		})
	}
}

func TestBotFailedLaunchesAutoPause(t *testing.T) {
	_, m, store, fl := newBotTestManager(t, botManagerConfig{})
	fl.fail = true
	man := makeBot(t, store, func(man *bots.BotManifest) {
		man.Triggers = []bots.Trigger{{Kind: bots.TriggerInterval, Every: "1h"}}
	})
	for i := range 3 {
		_ = store.WriteState(man.ID, bots.BotState{NextRunAt: 1, ConsecutiveFailures: i})
		m.tick()
		st, _ := store.ReadState(man.ID)
		if st.ConsecutiveFailures != i+1 {
			t.Fatalf("after failed launch %d: failures=%d", i, st.ConsecutiveFailures)
		}
		if st.NextRunAt == 1 {
			t.Fatalf("failed launch %d left NextRunAt in the past (retry loop)", i)
		}
		if i < 2 && st.AutoPaused {
			t.Fatalf("paused early at failure %d", i+1)
		}
	}
	st, _ := store.ReadState(man.ID)
	if !st.AutoPaused {
		t.Fatal("three failed launches should auto-pause")
	}
}

func latestRun(t *testing.T, store *bots.Store, botID string) bots.RunRecord {
	t.Helper()
	runs, err := store.ListRuns(botID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) == 0 {
		t.Fatal("no runs recorded")
	}
	return runs[0]
}

func TestBotRegistrationRaceWorkingThenExitBeforeLaunchReturns(t *testing.T) {
	_, m, store, _ := newBotTestManager(t, botManagerConfig{})
	man := makeBot(t, store, nil)
	m.startAgent = func(d *Daemon, cs *connState, params json.RawMessage) (any, *verbError) {
		m.handleEvent(streamEvent{Type: EventAgentState, Session: "bots", Window: "w1", State: "working"})
		m.handleEvent(streamEvent{Type: EventWindowExit, Session: "bots", Window: "w1"})
		return map[string]any{"window_id": "w1", "session": "bots"}, nil
	}
	if _, verr := m.startRun(botRunRequest{botID: man.ID, trigger: "manual"}); verr != nil {
		t.Fatal(verr)
	}
	if got := latestRun(t, store, man.ID); got.Status != bots.RunStatusDone {
		t.Fatalf("status = %q (error %q), want done", got.Status, got.Error)
	}
}

func TestBotRegistrationRaceExitOnlyBeforeLaunchReturns(t *testing.T) {
	_, m, store, _ := newBotTestManager(t, botManagerConfig{})
	man := makeBot(t, store, nil)
	m.startAgent = func(d *Daemon, cs *connState, params json.RawMessage) (any, *verbError) {
		m.handleEvent(streamEvent{Type: EventWindowExit, Session: "bots", Window: "w1"})
		return map[string]any{"window_id": "w1", "session": "bots"}, nil
	}
	if _, verr := m.startRun(botRunRequest{botID: man.ID, trigger: "manual"}); verr != nil {
		t.Fatal(verr)
	}
	got := latestRun(t, store, man.ID)
	if got.Status != bots.RunStatusErrored {
		t.Fatalf("status = %q, want errored", got.Status)
	}
	if !strings.Contains(got.Error, "pane closed before the agent started") {
		t.Fatalf("error = %q, want pane-closed message", got.Error)
	}
}

func TestBotNeedsInputCountsAsWorking(t *testing.T) {
	_, m, store, fl := newBotTestManager(t, botManagerConfig{})
	fl.window = "w1"
	man := makeBot(t, store, nil)
	if _, verr := m.startRun(botRunRequest{botID: man.ID, trigger: "manual"}); verr != nil {
		t.Fatal(verr)
	}
	finishRunViaEvent(m, "w1", "needs_input")
	finishRunViaEvent(m, "w1", "done")
	if got := latestRun(t, store, man.ID); got.Status != bots.RunStatusDone {
		t.Fatalf("status = %q, want done (needs_input must set sawWorking)", got.Status)
	}
}
