package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func startBotTestDaemon(t *testing.T) (*Daemon, string, string) {
	t.Helper()
	cfgDir := t.TempDir()
	cfgPath := filepath.Join(cfgDir, "config.toml")
	d, sp := startTestDaemonWith(t, &DaemonConfig{
		ConfigPath: cfgPath, BotsEnabled: true, BotsMaxConcurrent: 3,
	})
	if d.bots == nil {
		t.Fatal("daemon has no bot manager")
	}
	fl := &fakeLauncher{}
	d.bots.startAgent = fl.launch
	return d, sp, cfgDir
}

func TestBotVerbsRoundTrip(t *testing.T) {
	d, sp, cfgDir := startBotTestDaemon(t)
	c := dialVerb(t, sp)

	res := result(t, callVerb(t, c, "create-bot", map[string]any{
		"id": "pr-bot", "template": "pr-review",
		"args": map[string]any{"base_branch": "main"}, "schedule": "manual",
	}))
	bot, ok := res["bot"].(map[string]any)
	if !ok {
		t.Fatalf("create-bot result %+v", res)
	}
	man := bot["manifest"].(map[string]any)
	task, _ := man["task"].(string)
	if !strings.Contains(task, "main") {
		t.Fatalf("task %q does not contain rendered base_branch main", task)
	}
	for _, name := range []string{"bot.toml", "SOUL.md", "MEMORY.md"} {
		p := filepath.Join(cfgDir, "bots", "pr-bot", name)
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if name == "bot.toml" && !strings.Contains(string(b), "main") {
			t.Fatalf("bot.toml does not contain main:\n%s", b)
		}
	}

	if resp := callVerb(t, c, "create-bot", map[string]any{"id": "pr-bot", "agent": "claude", "task": "x"}); errCode(t, resp) != ErrVerbInvalidParams {
		t.Fatalf("duplicate create: %v", resp)
	}

	list := result(t, callVerb(t, c, "list-bots", nil))
	if list["total"] != float64(1) {
		t.Fatalf("list-bots total = %v", list["total"])
	}
	got := result(t, callVerb(t, c, "get-bot", map[string]any{"id": "pr-bot"}))
	if got["soul"] == "" || got["memory"] == "" {
		t.Fatalf("get-bot soul/memory empty: %v", got)
	}

	run := result(t, callVerb(t, c, "run-bot", map[string]any{"id": "pr-bot"}))
	if run["status"] != "running" || run["window_id"] != "w1" || run["run_id"] == "" {
		t.Fatalf("run-bot = %v", run)
	}
	d.bots.handleEvent(streamEvent{Type: EventAgentState, Session: "bots", Window: "w1", State: "working"})
	d.bots.handleEvent(streamEvent{Type: EventAgentState, Session: "bots", Window: "w1", State: "idle"})
	runs := result(t, callVerb(t, c, "list-bot-runs", map[string]any{"id": "pr-bot"}))
	runRows := runs["runs"].([]any)
	if len(runRows) != 1 || runRows[0].(map[string]any)["status"] != "done" {
		t.Fatalf("list-bot-runs = %v", runs)
	}

	run2 := result(t, callVerb(t, c, "run-bot", map[string]any{"id": "pr-bot"}))
	if run2["window_id"] != "w2" {
		t.Fatalf("second run = %v", run2)
	}
	stopped := result(t, callVerb(t, c, "stop-bot-run", map[string]any{"id": "pr-bot"}))
	if stopped["stopped"] != true || stopped["run_id"] != run2["run_id"] {
		t.Fatalf("stop-bot-run = %v", stopped)
	}
	if resp := callVerb(t, c, "stop-bot-run", map[string]any{"id": "pr-bot"}); errCode(t, resp) == "" {
		t.Fatalf("stop with no active run should error: %v", resp)
	}

	dis := result(t, callVerb(t, c, "disable-bot", map[string]any{"id": "pr-bot"}))
	if dis["bot"].(map[string]any)["manifest"].(map[string]any)["enabled"] != false {
		t.Fatalf("disable-bot = %v", dis)
	}
	en := result(t, callVerb(t, c, "enable-bot", map[string]any{"id": "pr-bot"}))
	if en["bot"].(map[string]any)["manifest"].(map[string]any)["enabled"] != true {
		t.Fatalf("enable-bot = %v", en)
	}

	del := result(t, callVerb(t, c, "delete-bot", map[string]any{"id": "pr-bot"}))
	if del["deleted"] != true {
		t.Fatalf("delete-bot = %v", del)
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "bots", "pr-bot")); !os.IsNotExist(err) {
		t.Fatalf("bot dir survives delete: %v", err)
	}
	empty := result(t, callVerb(t, c, "list-bots", nil))
	if empty["total"] != float64(0) {
		t.Fatalf("list after delete = %v", empty)
	}
}

func TestBotVerbsWithoutConfigPathRefuse(t *testing.T) {
	d := NewDaemon(&DaemonConfig{Version: "test"})
	t.Cleanup(func() { _ = d.shutdown() })
	if d.bots != nil {
		t.Fatal("manager without ConfigPath should be nil")
	}
	if _, verr := d.verbListBots(nil, json.RawMessage(`{}`)); verr == nil || !strings.Contains(verr.Message, "not configured") {
		t.Fatalf("verbListBots without manager = %v", verr)
	}
}

func TestBotPluginGrants(t *testing.T) {
	d, _, _ := startBotTestDaemon(t)
	deny := func(msg string) *verbError { return newVerbError(ErrVerbForbidden, msg) }
	readOnly := &paneAuth{via: "plugin", plugin: "t.bot", grants: grantsFromNames([]string{"read"})}
	if _, verr := d.checkPluginGrants(nil, "list-bots", readOnly, json.RawMessage(`{}`), deny); verr != nil {
		t.Fatalf("read plugin list-bots refused: %v", verr)
	}
	if _, verr := d.checkPluginGrants(nil, "run-bot", readOnly, json.RawMessage(`{"id":"x"}`), deny); verr == nil || !strings.Contains(verr.Message, "fan grant") {
		t.Fatalf("read plugin run-bot = %v, want fan grant refusal", verr)
	}
	if _, verr := d.checkPluginGrants(nil, "create-bot", readOnly, json.RawMessage(`{"id":"x"}`), deny); verr == nil || !strings.Contains(verr.Message, "admin grant") {
		t.Fatalf("read plugin create-bot = %v, want admin grant refusal", verr)
	}
	admin := &paneAuth{via: "plugin", plugin: "t.bot", grants: grantsFromNames([]string{"admin"})}
	if _, verr := d.checkPluginGrants(nil, "create-bot", admin, json.RawMessage(`{"id":"x"}`), deny); verr != nil {
		t.Fatalf("admin plugin create-bot refused: %v", verr)
	}
}

// TestBotVerbsHumanNonce covers the guios cockpit client, which adds its
// attach nonce to human bot verbs: the daemon must accept the parameter,
// refuse a nonce no attached client holds, and proceed when none is sent
// (the CLI sends none).
func TestBotVerbsHumanNonce(t *testing.T) {
	d, sp, _ := startBotTestDaemon(t)
	c := dialVerb(t, sp)
	result(t, callVerb(t, c, "create-bot", map[string]any{
		"id": "pr-bot", "template": "pr-review",
		"args": map[string]any{"base_branch": "main"}, "schedule": "manual",
	}))

	resp := callVerb(t, c, "run-bot", map[string]any{"id": "pr-bot", "human_nonce": "bogus"})
	if errCode(t, resp) != ErrVerbNotHuman {
		t.Fatalf("run-bot with a bogus nonce: code = %v, want %q (%v)", errCode(t, resp), ErrVerbNotHuman, resp)
	}
	if msg := resp["error"].(map[string]any)["message"]; strings.Contains(msg.(string), "has no parameter") {
		t.Fatalf("run-bot with a bogus nonce was schema-rejected: %v", resp)
	}

	run := result(t, callVerb(t, c, "run-bot", map[string]any{"id": "pr-bot", "human_nonce": ""}))
	if run["status"] != "running" {
		t.Fatalf("run-bot with an empty nonce = %v", run)
	}
	d.bots.handleEvent(streamEvent{Type: EventAgentState, Session: "bots", Window: run["window_id"].(string), State: "working"})
	d.bots.handleEvent(streamEvent{Type: EventAgentState, Session: "bots", Window: run["window_id"].(string), State: "idle"})

	makeSessionWithWindow(t, d, "cockpit")
	nonce := attachTUI(t, sp, "cockpit").HumanNonce()
	if len(nonce) != 2*humanNonceBytes {
		t.Fatalf("attach carried nonce %q, want %d hex characters", nonce, 2*humanNonceBytes)
	}
	run2 := result(t, callVerb(t, c, "run-bot", map[string]any{"id": "pr-bot", "human_nonce": nonce}))
	if run2["status"] != "running" || run2["run_id"] == run["run_id"] {
		t.Fatalf("run-bot with the held nonce = %v", run2)
	}

	for verb, params := range map[string]map[string]any{
		"stop-bot-run": {"id": "pr-bot"},
		"enable-bot":   {"id": "pr-bot"},
		"disable-bot":  {"id": "pr-bot"},
		"update-bot":   {"id": "pr-bot", "name": "nope"},
		"delete-bot":   {"id": "pr-bot"},
		"create-bot":   {"id": "pr2", "agent": "claude"},
	} {
		params["human_nonce"] = "bogus"
		if resp := callVerb(t, c, verb, params); errCode(t, resp) != ErrVerbNotHuman {
			t.Fatalf("%s with a bogus nonce: code = %v, want %q (%v)", verb, errCode(t, resp), ErrVerbNotHuman, resp)
		}
	}

	dis := result(t, callVerb(t, c, "disable-bot", map[string]any{"id": "pr-bot", "human_nonce": nonce}))
	if dis["bot"].(map[string]any)["manifest"].(map[string]any)["enabled"] != false {
		t.Fatalf("disable-bot with the held nonce = %v", dis)
	}
	del := result(t, callVerb(t, c, "delete-bot", map[string]any{"id": "pr-bot", "human_nonce": nonce}))
	if del["deleted"] != true {
		t.Fatalf("delete-bot with the held nonce = %v", del)
	}
}
