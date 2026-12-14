package app_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/apptest"
	"github.com/Gaurav-Gosain/tuios/internal/session"
)

type botFake struct {
	calls []struct {
		verb   string
		params map[string]any
	}
}

const botFakeRow = `{"manifest":{"id":"pr-bot","name":"PR Bot","enabled":true,"runtime_mode":"tui","agent":"claude","isolation":"shared","overlap":"skip","keep_pane":"on_error","task":"review","triggers":[{"kind":"manual"}]},"dir":"/tmp/bots/pr-bot","soul_path":"/tmp/bots/pr-bot/SOUL.md","memory_path":"/tmp/bots/pr-bot/MEMORY.md","state":{},"running":0,"next_run_at":0}`

func (f *botFake) call(verb string, params map[string]any, _ time.Duration) (json.RawMessage, error) {
	f.calls = append(f.calls, struct {
		verb   string
		params map[string]any
	}{verb, params})
	switch verb {
	case "list-bots":
		return json.RawMessage(`{"bots":[` + botFakeRow + `],"total":1}`), nil
	case "list-bot-templates":
		return json.RawMessage(`{"templates":[{"id":"pr-review","category":"coding","name":"PR Reviewer","description":"d","default_runtime_mode":"tui","default_agent":"claude","default_isolation":"shared","default_trigger":"manual","default_task":"review","args":[{"name":"base_branch","label":"Base branch","type":"string","default":"main"}]}],"total":1}`), nil
	case "create-bot":
		return json.RawMessage(`{"bot":` + botFakeRow + `}`), nil
	case "delete-bot":
		return json.RawMessage(`{"id":"pr-bot","deleted":true}`), nil
	}
	return json.RawMessage(`{}`), nil
}

func (f *botFake) find(verb string) map[string]any {
	for _, c := range f.calls {
		if c.verb == verb {
			return c.params
		}
	}
	return nil
}

func TestBotsOverlayListCreateDelete(t *testing.T) {
	f := apptest.New(t, apptest.Panes(1), apptest.Size(110, 32))
	fake := &botFake{}
	f.M.SetInboxVerbCaller(fake.call, func() string { return "nonce" })

	f.Action("open_bots")
	text := f.Text()
	for _, want := range []string{"Bots", "PR Bot", "tui"} {
		if !strings.Contains(text, want) {
			t.Fatalf("list view missing %q:\n%s", want, text)
		}
	}

	f.Keys("n")
	f.Keys("l")
	f.Keys("tab")
	f.Keys("tab")
	f.Type("my-bot")
	f.Keys("ctrl+s")
	params := fake.find("create-bot")
	if params == nil {
		t.Fatalf("no create-bot call; calls=%v err text:\n%s", fake.calls, f.Text())
	}
	if params["id"] != "my-bot" || params["template"] != "pr-review" {
		t.Fatalf("create-bot params = %v", params)
	}
	args, _ := params["args"].(map[string]any)
	if args["base_branch"] != "main" {
		t.Fatalf("create-bot args = %v, want base_branch=main (template default)", args)
	}

	f.Keys("d")
	if !strings.Contains(f.Text(), "Delete pr-bot?") {
		t.Fatalf("delete confirm not shown:\n%s", f.Text())
	}
	f.Keys("y")
	if fake.find("delete-bot") == nil {
		t.Fatalf("no delete-bot call after y; calls=%v", fake.calls)
	}
}

func TestInboxBotBadgeAndFilter(t *testing.T) {
	f := apptest.New(t, apptest.Panes(1), apptest.Size(110, 32))
	f.M.Inbox.Items = []session.AttentionItem{
		{ID: "1", Kind: session.AttentionQuestion, Session: "bots", Window: "w1", Name: "bothelper", BotID: "pr-bot", BotRunID: "run-1"},
		{ID: "2", Kind: session.AttentionQuestion, Session: "work", Window: "w2", Name: "otherhelper"},
	}
	f.M.OpenInbox("bot:pr-bot")
	text := f.Text()
	if !strings.Contains(text, "[bot:pr-bot]") {
		t.Fatalf("inbox missing bot badge:\n%s", text)
	}
	if strings.Contains(text, "otherhelper") {
		t.Fatalf("bot filter admitted a non-bot item:\n%s", text)
	}
}
