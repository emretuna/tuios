package main

import (
	"strings"
	"testing"
	"time"

	"github.com/Gaurav-Gosain/mygo/ui"

	"github.com/Gaurav-Gosain/tuios/internal/bots"
	"github.com/Gaurav-Gosain/tuios/internal/daemonclient"
	"github.com/Gaurav-Gosain/tuios/internal/guios/client"
)

func TestBotGroupOfPrecedence(t *testing.T) {
	mk := func(mut func(*botListRow)) botListRow {
		r := botListRow{}
		r.Manifest.Enabled = true
		mut(&r)
		return r
	}
	cases := []struct {
		name string
		row  botListRow
		want string
	}{
		{"paused beats disabled and running", mk(func(r *botListRow) {
			r.State.AutoPaused, r.Manifest.Enabled, r.Running = true, false, 2
		}), "Paused"},
		{"disabled beats running", mk(func(r *botListRow) {
			r.Manifest.Enabled, r.Running = false, 1
		}), "Disabled"},
		{"running", mk(func(r *botListRow) { r.Running = 1 }), "Running"},
		{"idle", mk(func(r *botListRow) {}), "Idle"},
		{"paused", mk(func(r *botListRow) { r.State.AutoPaused = true }), "Paused"},
	}
	for _, c := range cases {
		if got := botGroupOf(c.row); got != c.want {
			t.Errorf("%s: botGroupOf = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestBotSchedInitAndResult(t *testing.T) {
	now := time.Date(2026, 1, 2, 15, 4, 0, 0, time.Local)
	s := &botSheet{}
	botSchedInit(s, []bots.Trigger{{Kind: bots.TriggerInterval, Every: "30m"}}, now)
	if s.schedMode != botSchedInterval || botEveryChips[s.everyIx] != "30m" || s.customEvery != "" {
		t.Errorf("interval chip init: mode=%d ix=%d custom=%q", s.schedMode, s.everyIx, s.customEvery)
	}
	botSchedInit(s, []bots.Trigger{{Kind: bots.TriggerInterval, Every: "45m"}}, now)
	if s.customEvery != "45m" {
		t.Errorf("interval custom init: custom=%q, want 45m", s.customEvery)
	}
	botSchedInit(s, []bots.Trigger{{Kind: bots.TriggerCron, Expr: "30 9 * * 1,3,5"}}, now)
	if s.schedMode != botSchedCron || s.rawCustom || s.schedTime != "09:30" {
		t.Errorf("cron init: mode=%d raw=%v time=%q", s.schedMode, s.rawCustom, s.schedTime)
	}
	if !s.weekdays[0] || !s.weekdays[2] || !s.weekdays[4] || s.weekdays[1] {
		t.Errorf("cron init weekdays = %v, want Mon Wed Fri", s.weekdays)
	}
	tr, err := s.botSchedResult()
	if err != nil || tr.Expr != "30 9 * * 1,3,5" {
		t.Errorf("cron result = %+v, %v; want expr 30 9 * * 1,3,5", tr, err)
	}
	botSchedInit(s, []bots.Trigger{{Kind: bots.TriggerCron, Expr: "15 8 * * 0"}}, now)
	if !s.weekdays[6] || s.weekdays[0] || s.schedTime != "08:15" {
		t.Errorf("sunday cron init: weekdays=%v time=%q, want Sun only 08:15", s.weekdays, s.schedTime)
	}
	tr, err = s.botSchedResult()
	if err != nil || tr.Expr != "15 8 * * 0" {
		t.Errorf("sunday cron result = %+v, %v; want expr 15 8 * * 0", tr, err)
	}
	botSchedInit(s, []bots.Trigger{{Kind: bots.TriggerCron, Expr: "*/15 9-17 * * *"}}, now)
	if !s.rawCustom || s.rawCron != "*/15 9-17 * * *" {
		t.Errorf("raw cron init: raw=%v rawCron=%q", s.rawCustom, s.rawCron)
	}
	botSchedInit(s, []bots.Trigger{{Kind: bots.TriggerOnce, At: "2026-03-04T05:06:00+01:00"}}, now)
	tr, err = s.botSchedResult()
	if err != nil || tr.At != time.Date(2026, 3, 4, 5, 6, 0, 0, time.Local).Format(time.RFC3339) {
		t.Errorf("once result = %+v, %v", tr, err)
	}
	s.schedTime = "bogus"
	if _, err := s.botSchedResult(); err == nil {
		t.Errorf("once with bad time: want error")
	}
	s.schedMode = botSchedCron
	s.weekdays = [7]bool{}
	s.schedTime = "09:00"
	s.rawCustom = false
	if _, err := s.botSchedResult(); err == nil {
		t.Errorf("cron with no weekdays: want error")
	}
}

func TestBotBadgeInCkLine2(t *testing.T) {
	it := &daemonclient.AttentionItem{Kind: daemonclient.AttentionQuestion, Summary: "which folder?", BotID: "smoke"}
	verb, rest := ckLine2(client.Agent{}, it)
	if !strings.Contains(verb+" "+rest, "[bot:smoke]") {
		t.Errorf("ckLine2 = %q %q, want [bot:smoke] badge", verb, rest)
	}
	plain := &daemonclient.AttentionItem{Kind: daemonclient.AttentionQuestion, Summary: "which folder?"}
	verb, rest = ckLine2(client.Agent{}, plain)
	if strings.Contains(verb+" "+rest, "[bot:") {
		t.Errorf("ckLine2 without BotID = %q %q, want no badge", verb, rest)
	}
	if got := botBadge(daemonclient.AttentionItem{BotID: "smoke"}); got != "[bot:smoke] " {
		t.Errorf("botBadge = %q, want %q", got, "[bot:smoke] ")
	}
}

func TestBotsViewRendersGroupsDetailAndRun(t *testing.T) {
	a := &App{hosts: []*host{{conn: connConnecting}}}
	now := time.Now()
	a.ck.view = viewBots
	a.ck.open = true
	a.ck.bots = ckBots{
		rows: []botListRow{
			{
				BotRecord: bots.BotRecord{Manifest: bots.BotManifest{
					ID: "smoke", Name: "Smoke", Enabled: true, RuntimeMode: "tui", Agent: "claude",
					Isolation: "shared", Overlap: "skip", Timeout: "30m", Task: "say hi",
					Triggers: []bots.Trigger{{Kind: bots.TriggerInterval, Every: "30m"}},
				}},
				Running:   1,
				NextRunAt: now.Add(time.Hour).UnixNano(),
			},
			{
				BotRecord: bots.BotRecord{Manifest: bots.BotManifest{
					ID: "nightly", Name: "Nightly", Enabled: true, RuntimeMode: "tui", Agent: "claude",
					Triggers: []bots.Trigger{{Kind: bots.TriggerManual}},
				}, State: bots.BotState{AutoPaused: true, AutoPauseReason: "three failures in a row"}},
			},
		},
		sel:     "smoke",
		runsFor: "smoke",
		runs: []bots.RunRecord{{
			RunID: "run-1", BotID: "smoke", Status: "running", Trigger: "manual",
			StartedAt: now.Add(-5 * time.Minute).UnixNano(), Session: "s1", WindowID: "w1",
		}},
		selRun: "run-1",
	}
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			a.botsView(c, paletteFor(c), 1)
		})
	}, 1200, 900)
	for range 6 {
		tester.Frame()
	}
	for _, want := range []string{"Running", "Paused", "Smoke", "Nightly", "Every 30m", "running"} {
		if !tester.HasText(want) {
			t.Errorf("ASSERTION: bots view has no %q; texts: %v", want, tester.Texts())
		}
	}
}

func TestBotSheetParamsCreateWithTemplate(t *testing.T) {
	s := &botSheet{
		templates: []bots.Template{{
			ID: "daily",
			Args: []bots.TemplateArg{
				{Name: "when", Type: bots.ArgString, Default: "09:00"},
				{Name: "opt", Type: bots.ArgString},
			},
		}},
		templateIx: 1,
		argVals:    map[string]string{"when": "10:00", "opt": ""},
		id:         "my-bot",
	}
	botSchedInit(s, []bots.Trigger{{Kind: bots.TriggerInterval, Every: "30m"}}, time.Now())
	verb, params, err := s.botParams()
	if err != nil {
		t.Fatal(err)
	}
	if verb != "create-bot" {
		t.Fatalf("verb = %q, want create-bot", verb)
	}
	if params["template"] != "daily" {
		t.Errorf("template = %v, want daily", params["template"])
	}
	args, _ := params["args"].(map[string]any)
	if args["when"] != "10:00" {
		t.Errorf("args = %v, want when=10:00", args)
	}
	if _, bad := args["opt"]; bad {
		t.Errorf("args = %v, want empty opt omitted", args)
	}
	trs, _ := params["triggers"].([]bots.Trigger)
	if len(trs) != 1 || trs[0].Kind != bots.TriggerInterval || trs[0].Every != "30m" {
		t.Errorf("triggers = %v, want one 30m interval", params["triggers"])
	}
	if _, has := params["task"]; has {
		t.Errorf("params = %v, want no task for a template bot", params)
	}
}

func TestBotSheetParamsEditOmitsUnchanged(t *testing.T) {
	s := &botSheet{
		editingID:     "smoke",
		origAgent:     "claude",
		agent:         "claude",
		task:          "do the thing",
		schedEditable: false,
	}
	verb, params, err := s.botParams()
	if err != nil {
		t.Fatal(err)
	}
	if verb != "update-bot" {
		t.Fatalf("verb = %q, want update-bot", verb)
	}
	if params["task"] != "do the thing" {
		t.Errorf("task = %v, want sent even on edit", params["task"])
	}
	if _, has := params["agent"]; has {
		t.Errorf("params = %v, want unchanged agent omitted", params)
	}
	if _, has := params["triggers"]; has {
		t.Errorf("params = %v, want triggers omitted when not editable", params)
	}

	s.agent = "codex"
	s.schedEditable = true
	s.schedMode = botSchedCron
	s.schedTime = "09:00"
	for i := range 5 {
		s.weekdays[i] = true
	}
	_, params, err = s.botParams()
	if err != nil {
		t.Fatal(err)
	}
	if params["agent"] != "codex" {
		t.Errorf("agent = %v, want codex when changed", params["agent"])
	}
	trs, _ := params["triggers"].([]bots.Trigger)
	if len(trs) != 1 || trs[0].Kind != bots.TriggerCron || trs[0].Expr != "0 9 * * 1,2,3,4,5" {
		t.Errorf("triggers = %v, want parsed cron", params["triggers"])
	}
}

func TestBotSheetParamsRejectsBadInput(t *testing.T) {
	s := &botSheet{id: "ok-bot", schedEditable: true}
	botSchedInit(s, []bots.Trigger{{Kind: bots.TriggerInterval, Every: "bogus!!"}}, time.Now())
	if verb, _, err := s.botParams(); err == nil || verb != "" {
		t.Errorf("bad schedule: verb=%q err=%v, want error and no verb", verb, err)
	}
	botSchedInit(s, nil, time.Now())
	s.id = "Bad ID"
	if verb, _, err := s.botParams(); err == nil || verb != "" {
		t.Errorf("bad id: verb=%q err=%v, want error and no verb", verb, err)
	}
}

func TestBotsRailRowRenders(t *testing.T) {
	a := &App{hosts: []*host{{conn: connConnecting}}}
	a.ck.bots.rows = []botListRow{{Running: 2}}
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			a.botsRow(c, paletteFor(c))
		})
	}, 400, 200)
	for range 3 {
		tester.Frame()
	}
	if !tester.HasText("Bots") {
		t.Errorf("ASSERTION: rail has no Bots row; texts: %v", tester.Texts())
	}
}
