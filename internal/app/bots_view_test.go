package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Gaurav-Gosain/tuios/internal/bots"
	"github.com/Gaurav-Gosain/tuios/internal/config"
	"github.com/Gaurav-Gosain/tuios/internal/overlay"
	"github.com/charmbracelet/x/ansi"
)

const botsViewAlphaRow = `{"manifest":{"id":"alpha-bot","name":"Alpha Bot","enabled":true,"runtime_mode":"tui","agent":"claude","model":"opus","isolation":"worktree","cwd":"/tmp/bots/alpha-bot","task":"Alpha task text","triggers":[{"kind":"interval","every":"30m"}]},"dir":"/tmp/bots/alpha-bot","soul_path":"/tmp/bots/alpha-bot/SOUL.md","memory_path":"/tmp/bots/alpha-bot/MEMORY.md","state":{},"running":1,"next_run_at":1767225600000000000}`

const botsViewBetaRow = `{"manifest":{"id":"beta-bot","name":"Beta Bot","enabled":true,"runtime_mode":"tui","agent":"claude","task":"Beta task","triggers":[{"kind":"manual"}]},"dir":"/tmp/bots/beta-bot","soul_path":"/tmp/bots/beta-bot/SOUL.md","memory_path":"/tmp/bots/beta-bot/MEMORY.md","state":{"auto_paused":true,"auto_pause_reason":"3 failures","consecutive_failures":3,"last_run_at":1767139200000000000,"last_status":"errored"},"running":0,"next_run_at":0}`

const botsViewRuns = `{"runs":[{"run_id":"r2","bot_id":"alpha-bot","trigger":"interval","status":"done","started_at":1767139200000000000,"session":"s1","window_id":"win-1","summary":"finished ok"},{"run_id":"r1","bot_id":"alpha-bot","trigger":"manual","status":"errored","started_at":1767052800000000000,"session":"s1","window_id":"win-2","error":"boom"}]}`

type botsViewFake struct {
	rows       []string
	listHits   int
	verbs      []string
	lastVerb   string
	lastParams map[string]any
	verbParams map[string]map[string]any
}

func (f *botsViewFake) call(verb string, params map[string]any, _ time.Duration) (json.RawMessage, error) {
	f.verbs = append(f.verbs, verb)
	f.lastVerb = verb
	f.lastParams = params
	if f.verbParams == nil {
		f.verbParams = map[string]map[string]any{}
	}
	f.verbParams[verb] = params
	switch verb {
	case "list-bots":
		f.listHits++
		return json.RawMessage(`{"bots":[` + strings.Join(f.rows, ",") + `],"total":2}`), nil
	case "list-bot-runs":
		return json.RawMessage(botsViewRuns), nil
	case "list-bot-templates":
		return json.RawMessage(`{"templates":[],"total":0}`), nil
	}
	return json.RawMessage(`{}`), nil
}

func newBotsViewOS(t *testing.T, w, h int, fake *botsViewFake) *OS {
	t.Helper()
	cfg := config.DefaultConfig()
	m := NewOS(OSOptions{UserConfig: cfg, KeybindRegistry: config.NewKeybindRegistry(cfg)})
	m.Width, m.Height = w, h
	m.SetInboxVerbCaller(fake.call, func() string { return "nonce" })
	if fake.rows == nil {
		fake.rows = []string{botsViewAlphaRow, botsViewBetaRow}
	}
	m.OpenBots()
	return m
}

func botsViewText(m *OS) string {
	s, _, _, _ := m.renderBotsView()
	return ansi.Strip(s)
}

func botsViewFieldIndex(m *OS, key string) int {
	for i, field := range m.bots.form.fields {
		if field.key == key {
			return i
		}
	}
	return -1
}

func TestBotsViewTwoPane(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	text := botsViewText(m)
	for _, want := range []string{"Bots", "Running", "Paused", "+ New bot", "Alpha Bot", "Recent runs", "Every 30m", "Alpha task text", "finished ok"} {
		if !strings.Contains(text, want) {
			t.Fatalf("two-pane view missing %q:\n%s", want, text)
		}
	}
}

func TestBotsViewNarrow(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 70, 24, fake)
	text := botsViewText(m)
	if !strings.Contains(text, "Alpha Bot") {
		t.Fatalf("narrow list missing Alpha Bot:\n%s", text)
	}
	if strings.Contains(text, "Alpha task text") {
		t.Fatalf("narrow list should not show detail:\n%s", text)
	}
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'l', Text: "l"})
	text = botsViewText(m)
	if !strings.Contains(text, "← back") || !strings.Contains(text, "Alpha task text") {
		t.Fatalf("narrow detail missing back row or task:\n%s", text)
	}
	m.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	text = botsViewText(m)
	if strings.Contains(text, "← back") || !strings.Contains(text, "Alpha Bot") {
		t.Fatalf("narrow esc should return to list:\n%s", text)
	}
}

func TestBotsViewDetailKeys(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.bots.region != botRegionDetail {
		t.Fatalf("tab should enter detail region, region=%v", m.bots.region)
	}
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'j', Text: "j"})
	if m.bots.logsCursor != 1 {
		t.Fatalf("j should move run cursor to 1, got %d", m.bots.logsCursor)
	}
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'k', Text: "k"})
	m.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.ShowBots {
		t.Fatal("enter on a run with a window should close Bots and jump to its pane")
	}
}

func TestBotsViewClickSelects(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	_, top, w, h := m.renderBotsView()
	m.OverlayHits = []overlayPanelHit{{Kind: "bots", OriginY: top, Geo: overlay.Geometry{Width: w, Height: h}}}
	g := botViewGeometry(w, h)
	disp := botDisplayRows(m.bots.rows, m.botFleetTwoLine(g))
	y := g.listTop
	rowY := -1
	for _, r := range disp {
		if r.botIndex == 1 {
			rowY = y
			break
		}
		y += r.lines
	}
	if rowY < 0 {
		t.Fatal("second bot display row not found")
	}
	if _, handled := m.BotsClick(5, top+rowY); !handled {
		t.Fatal("fleet click not handled")
	}
	if m.bots.cursor != 1 {
		t.Fatalf("fleet click should select bot 1, cursor=%d", m.bots.cursor)
	}
	m.renderBotsView()
	if m.bots.runsTop < 0 {
		t.Fatal("draw should record the runs start row")
	}
	if _, handled := m.BotsClick(g.focusX+3, top+m.bots.runsTop); !handled {
		t.Fatal("run click not handled")
	}
	if m.bots.logsCursor != 0 || m.bots.region != botRegionDetail {
		t.Fatalf("run click should select run 0 in detail region, cursor=%d region=%v", m.bots.logsCursor, m.bots.region)
	}
	pillW := ckWidth(ckSeg{t: " + New bot "})
	pillX := g.w - 2 - pillW
	if _, handled := m.BotsClick(pillX+1, top+g.hdrY); !handled {
		t.Fatal("pill click not handled")
	}
	if m.bots.mode != botModeForm {
		t.Fatalf("pill click should open the new-bot form, mode=%v", m.bots.mode)
	}
}

func TestBotsRefreshMsg(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.bots.cursor = 1
	before := fake.listHits
	m.refreshBotsLive()
	if fake.listHits != before+1 {
		t.Fatalf("refresh should call list-bots once more: hits %d -> %d", before, fake.listHits)
	}
	if row, ok := m.selectedBot(); !ok || row.manifest.ID != "beta-bot" {
		t.Fatalf("cursor should stay on beta-bot, got %+v", row.manifest)
	}
	fake.rows = []string{botsViewBetaRow, botsViewAlphaRow}
	m.refreshBotsLive()
	if row, ok := m.selectedBot(); !ok || row.manifest.ID != "beta-bot" {
		t.Fatalf("selection should follow beta-bot after reorder, got %+v cursor=%d", row.manifest, m.bots.cursor)
	}
	m.CloseBots()
	hits := fake.listHits
	m.refreshBotsLive()
	if fake.listHits != hits {
		t.Fatal("refresh while Bots is closed should be a no-op")
	}
}

func TestBotsViewWidthSafety(t *testing.T) {
	for _, w := range []int{40, 79, 80, 120, 170} {
		fake := &botsViewFake{}
		m := newBotsViewOS(t, w, 40, fake)
		if w < botOneColumn {
			m.bots.detailOpen = true
		}
		s, _, _, _ := m.renderBotsView()
		for i, line := range strings.Split(s, "\n") {
			if got := ansi.StringWidth(ansi.Strip(line)); got > w {
				t.Fatalf("width %d line %d is %d cells:\n%s", w, i, got, ansi.Strip(line))
			}
		}
	}
}

func TestBotsFormSheet(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if m.bots.mode != botModeForm {
		t.Fatalf("n should open form, mode=%v", m.bots.mode)
	}
	text := botsViewText(m)
	for _, want := range []string{"New bot", "Template", "Runtime", "tui", "Schedule", "Save bot", "esc"} {
		if !strings.Contains(text, want) {
			t.Fatalf("form sheet missing %q:\n%s", want, text)
		}
	}
	agentIx := botsViewFieldIndex(m, "agent")
	if agentIx < 0 {
		t.Fatalf("form sheet missing agent field, fields=%v", m.bots.form.fields)
	}
	agentField := m.bots.form.fields[agentIx]
	if len(agentField.options) == 0 || agentField.choice < 0 || agentField.choice >= len(agentField.options) {
		t.Fatalf("agent field has no current option, options=%v choice=%d", agentField.options, agentField.choice)
	}
	if got := agentField.options[agentField.choice]; got == "" || !strings.Contains(text, got) {
		t.Fatalf("form sheet missing current agent %q:\n%s", got, text)
	}
	row, _ := m.selectedBot()
	m.openBotEditForm(row)
	text = botsViewText(m)
	if !strings.Contains(text, "Edit bot alpha-bot") {
		t.Fatalf("edit sheet missing title:\n%s", text)
	}
	fake2 := &botsViewFake{}
	narrow := newBotsViewOS(t, 70, 24, fake2)
	narrow.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	s, _, _, _ := narrow.renderBotsView()
	text = ansi.Strip(s)
	ti, ri := strings.Index(text, "Template"), strings.Index(text, "Runtime")
	if ti < 0 || ri < 0 || ti > ri {
		t.Fatalf("narrow sheet order Template(%d) before Runtime(%d):\n%s", ti, ri, text)
	}
	for i, field := range narrow.bots.form.fields {
		if field.key == "schedule" {
			narrow.bots.form.cursor = i
		}
	}
	text = botsViewText(narrow)
	ri, si := strings.Index(text, "Runtime"), strings.Index(text, "Schedule")
	if ri < 0 || si < 0 || ri > si {
		t.Fatalf("narrow sheet order Runtime(%d) before Schedule(%d) after scroll:\n%s", ri, si, text)
	}
	for i, line := range strings.Split(s, "\n") {
		if got := ansi.StringWidth(ansi.Strip(line)); got > 70 {
			t.Fatalf("narrow width line %d is %d cells:\n%s", i, got, ansi.Strip(line))
		}
	}
}

func TestBotsFormSheetClicks(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	_, top, w, h := m.renderBotsView()
	m.OverlayHits = []overlayPanelHit{{Kind: "bots", OriginY: top, Geo: overlay.Geometry{Width: w, Height: h}}}
	findHit := func(action string) botSheetHit {
		for i := len(m.bots.sheetHits) - 1; i >= 0; i-- {
			if m.bots.sheetHits[i].action == action {
				return m.bots.sheetHits[i]
			}
		}
		t.Fatalf("no sheet hit %q in %v", action, m.bots.sheetHits)
		return botSheetHit{}
	}
	sh := findHit("chip:runtime:acp")
	if _, handled := m.BotsClick(sh.x0, top+sh.y0); !handled {
		t.Fatal("runtime chip click not handled")
	}
	for _, field := range m.bots.form.fields {
		if field.key == "runtime" && field.options[field.choice] != "acp" {
			t.Fatalf("chip click should choose acp, choice=%d", field.choice)
		}
	}
	m.bots.form.idLine.Set("click-bot")
	sh = findHit("save")
	if _, handled := m.BotsClick(sh.x0, top+sh.y0); !handled {
		t.Fatal("save click not handled")
	}
	found := false
	for _, v := range fake.verbs {
		if v == "create-bot" {
			found = true
		}
	}
	if !found {
		t.Fatalf("save click should call create-bot, verbs=%v", fake.verbs)
	}
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	m.renderBotsView()
	sh = findHit("cancel")
	if _, handled := m.BotsClick(sh.x0, top+sh.y0); !handled {
		t.Fatal("cancel click not handled")
	}
	if m.bots.mode != botModeList {
		t.Fatalf("cancel click should return to list, mode=%v", m.bots.mode)
	}
}

func TestBotsPickerSheet(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	for _, tc := range []struct {
		mode            string
		present, absent []string
	}{
		{"Interval", []string{"schedEvery", "schedCustom"}, []string{"schedDays", "schedTime", "schedRaw", "schedDate"}},
		{"Cron", []string{"schedDays", "schedTime"}, []string{"schedEvery", "schedCustom", "schedDate", "schedRaw"}},
		{"Date & Time", []string{"schedDate", "schedTime"}, []string{"schedEvery", "schedCustom", "schedDays", "schedRaw"}},
	} {
		botsViewRightOnSchedule(t, m)
		botsViewRequireFields(t, m, tc.present, tc.absent)
		text := botsViewText(m)
		if !strings.Contains(text, "Schedule") || !strings.Contains(text, tc.mode) {
			t.Fatalf("%s schedule sheet missing mode:\n%s", tc.mode, text)
		}
	}
	m.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.bots.mode != botModeList {
		t.Fatalf("esc from form should return to list, mode=%v", m.bots.mode)
	}
}

func TestBotsSheetWidthSafety(t *testing.T) {
	for _, w := range []int{40, 79, 80, 120, 170} {
		fake := &botsViewFake{}
		m := newBotsViewOS(t, w, 40, fake)
		m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
		s, _, _, _ := m.renderBotsView()
		for i, line := range strings.Split(s, "\n") {
			if got := ansi.StringWidth(ansi.Strip(line)); got > w {
				t.Fatalf("form width %d line %d is %d cells:\n%s", w, i, got, ansi.Strip(line))
			}
		}
		for mode := range 4 {
			ix := botsViewFieldIndex(m, "schedule")
			if ix < 0 {
				t.Fatalf("width %d missing schedule field", w)
			}
			m.bots.form.cursor = ix
			m.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyRight})
			s, _, _, _ = m.renderBotsView()
			for i, line := range strings.Split(s, "\n") {
				if got := ansi.StringWidth(ansi.Strip(line)); got > w {
					t.Fatalf("width %d schedule mode %d line %d is %d cells:\n%s", w, mode, i, got, ansi.Strip(line))
				}
			}
		}
	}
}

func TestBotsSheetButtonsWithScheduleFields(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	openForm := func() {
		m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
		botsViewRightOnSchedule(t, m)
		if m.bots.form.picker == nil {
			t.Fatal("form should have a schedule picker")
		}
		_, top, w, h := m.renderBotsView()
		m.OverlayHits = []overlayPanelHit{{Kind: "bots", OriginY: top, Geo: overlay.Geometry{Width: w, Height: h}}}
	}
	clickHit := func(action string) {
		t.Helper()
		for i := len(m.bots.sheetHits) - 1; i >= 0; i-- {
			sh := m.bots.sheetHits[i]
			if sh.action == action {
				top := m.OverlayHits[0].OriginY
				if _, handled := m.BotsClick(sh.x0, top+sh.y0); !handled {
					t.Fatalf("%s click not handled", action)
				}
				return
			}
		}
		t.Fatalf("no sheet hit %q", action)
	}
	openForm()
	clickHit("cancel")
	if m.bots.mode != botModeList {
		t.Fatalf("cancel with schedule fields should return to list, mode=%v", m.bots.mode)
	}
	openForm()
	m.bots.form.idLine.Set("click-bot")
	clickHit("save")
	found := false
	for _, v := range fake.verbs {
		if v == "create-bot" {
			found = true
		}
	}
	if !found {
		t.Fatalf("save with schedule fields should submit, verbs=%v", fake.verbs)
	}
}

func TestBotsBlankTemplateTaskField(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if m.bots.mode != botModeForm {
		t.Fatalf("n should open form, mode=%v", m.bots.mode)
	}
	tplIx := botsViewFieldIndex(m, "template")
	if tplIx < 0 {
		t.Fatalf("new form missing template field, fields=%v", m.bots.form.fields)
	}
	tplField := m.bots.form.fields[tplIx]
	if len(tplField.options) == 0 || tplField.choice < 0 || tplField.choice >= len(tplField.options) {
		t.Fatalf("template field has no current option, options=%v choice=%d", tplField.options, tplField.choice)
	}
	if got := tplField.options[tplField.choice]; got != "Blank" {
		t.Fatalf("new form template should default to Blank, got %q", got)
	}
	taskIx := botsViewFieldIndex(m, "task")
	if taskIx < 0 {
		t.Fatalf("blank template form missing task field, fields=%v", m.bots.form.fields)
	}
	if m.bots.form.fields[taskIx].kind != botFieldText {
		t.Fatalf("task field should be text, kind=%v", m.bots.form.fields[taskIx].kind)
	}
	m.bots.form.cursor = taskIx
	m.bots.form.taskLine.Set("Summarize the inbox")
	m.bots.form.idLine.Set("task-bot")
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	params := fake.verbParams["create-bot"]
	if params == nil {
		t.Fatalf("no create-bot call, verbs=%v", fake.verbs)
	}
	if params["task"] != "Summarize the inbox" {
		t.Fatalf("create-bot task = %v, want Summarize the inbox; params=%v", params["task"], params)
	}
	if params["id"] != "task-bot" {
		t.Fatalf("create-bot id = %v, want task-bot; params=%v", params["id"], params)
	}
	if agent, _ := params["agent"].(string); agent == "" {
		t.Fatalf("create-bot agent should be a non-empty selection, params=%v", params)
	}
}

func TestBotsTaskFieldHiddenWithTemplate(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.bots.templates = []bots.Template{{ID: "pr-review", Args: []bots.TemplateArg{{Name: "base_branch", Default: "main"}}}}
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if botsViewFieldIndex(m, "task") < 0 {
		t.Fatalf("blank template form missing task field, fields=%v", m.bots.form.fields)
	}
	tplIx := botsViewFieldIndex(m, "template")
	if tplIx < 0 {
		t.Fatalf("new form missing template field, fields=%v", m.bots.form.fields)
	}
	m.bots.form.fields[tplIx].choice = 1
	m.botFormEnumChanged(&m.bots.form.fields[tplIx])
	if m.bots.form.templateIx != 1 {
		t.Fatalf("templateIx should be 1 after selecting pr-review, got %d", m.bots.form.templateIx)
	}
	if ix := botsViewFieldIndex(m, "task"); ix >= 0 {
		t.Fatalf("templated form should hide task field, found at %d fields=%v", ix, m.bots.form.fields)
	}
	row, ok := m.selectedBot()
	if !ok {
		t.Fatal("no selected bot for edit form")
	}
	m.openBotEditForm(row)
	taskIx := botsViewFieldIndex(m, "task")
	if taskIx < 0 {
		t.Fatalf("edit form missing task field, fields=%v", m.bots.form.fields)
	}
	field := m.bots.form.fields[taskIx]
	if field.kind != botFieldText || field.line == nil {
		t.Fatalf("edit task field should be a text field with a line, kind=%v line=%v", field.kind, field.line)
	}
	if got := field.line.String(); got != row.manifest.Task {
		t.Fatalf("edit task = %q, want %q", got, row.manifest.Task)
	}
}

func TestBotsAgentFieldIsSelection(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	agentIx := botsViewFieldIndex(m, "agent")
	if agentIx < 0 {
		t.Fatalf("new form missing agent field, fields=%v", m.bots.form.fields)
	}
	field := m.bots.form.fields[agentIx]
	if field.kind != botFieldEnum {
		t.Fatalf("agent field should be an enum selection, kind=%v", field.kind)
	}
	if len(field.options) == 0 {
		t.Fatal("agent field should have at least one option")
	}
	if field.choice < 0 || field.choice >= len(field.options) {
		t.Fatalf("agent choice %d out of range for options %v", field.choice, field.options)
	}
	if field.options[field.choice] == "" {
		t.Fatalf("agent current option should be non-empty, options=%v choice=%d", field.options, field.choice)
	}
	before := field.choice
	count := len(field.options)
	m.bots.form.cursor = agentIx
	m.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyRight})
	agentIx = botsViewFieldIndex(m, "agent")
	if agentIx < 0 {
		t.Fatalf("agent field missing after right-arrow, fields=%v", m.bots.form.fields)
	}
	field = m.bots.form.fields[agentIx]
	if want := (before + 1) % count; field.choice != want {
		t.Fatalf("right on agent should advance choice %d -> %d, got %d (options=%v)", before, want, field.choice, field.options)
	}
	row, ok := m.selectedBot()
	if !ok {
		t.Fatal("no selected bot for edit form")
	}
	row.manifest.Agent = "sentinel-agent"
	m.openBotEditForm(row)
	agentIx = botsViewFieldIndex(m, "agent")
	if agentIx < 0 {
		t.Fatalf("edit form missing agent field, fields=%v", m.bots.form.fields)
	}
	field = m.bots.form.fields[agentIx]
	found := false
	for _, opt := range field.options {
		if opt == "sentinel-agent" {
			found = true
		}
	}
	if !found {
		t.Fatalf("edit form agent options should contain sentinel-agent, options=%v", field.options)
	}
	if field.choice < 0 || field.choice >= len(field.options) || field.options[field.choice] != "sentinel-agent" {
		t.Fatalf("edit form should preselect sentinel-agent, options=%v choice=%d", field.options, field.choice)
	}
}

func TestBotsScheduleEditEventBotPersists(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	row := botRow{manifest: bots.BotManifest{
		ID:       "event-bot",
		Triggers: []bots.Trigger{{Kind: bots.TriggerEvent, On: []string{"session_end"}}},
	}}
	m.openBotEditForm(row)
	if m.bots.form.pickerOK {
		t.Fatal("edit form for event bot should start with pickerOK false")
	}
	schedIx := botsViewFieldIndex(m, "schedule")
	if schedIx < 0 {
		t.Fatalf("edit form missing schedule field, fields=%v", m.bots.form.fields)
	}
	if got := botFieldValue(m.bots.form.fields[schedIx], &m.bots.form); got != "On session_end" {
		t.Fatalf("schedule value = %q, want the real triggers until changed", got)
	}
	botsViewRightOnSchedule(t, m)
	if !m.bots.form.pickerOK {
		t.Fatal("changing the schedule mode should mark the schedule for saving")
	}
	if got := botFieldValue(m.bots.form.fields[schedIx], &m.bots.form); got != "Interval" {
		t.Fatalf("schedule value after mode change = %q, want Interval", got)
	}
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m.bots.err != "" {
		t.Fatalf("submit should succeed, err=%q", m.bots.err)
	}
	params := fake.verbParams["update-bot"]
	if params == nil {
		t.Fatalf("no update-bot call, verbs=%v", fake.verbs)
	}
	triggers, ok := params["triggers"].([]bots.Trigger)
	if !ok || len(triggers) != 1 {
		t.Fatalf("update-bot triggers = %v, want one trigger; params=%v", params["triggers"], params)
	}
	if triggers[0].Kind != bots.TriggerInterval {
		t.Fatalf("trigger kind = %q, want interval", triggers[0].Kind)
	}
}

func TestBotsEditTaskClear(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.openBotEditForm(botRow{manifest: bots.BotManifest{ID: "task-bot", Task: "old task"}})
	if got := m.bots.form.taskLine.String(); got != "old task" {
		t.Fatalf("edit form task = %q, want seeded old task", got)
	}
	m.bots.form.taskLine.Set("")
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m.bots.err != "" {
		t.Fatalf("submit should succeed, err=%q", m.bots.err)
	}
	params := fake.verbParams["update-bot"]
	if params == nil {
		t.Fatalf("no update-bot call, verbs=%v", fake.verbs)
	}
	if v, ok := params["task"].(string); !ok || v != "" {
		t.Fatalf("update-bot task = %v, want empty string to clear; params=%v", params["task"], params)
	}
}

func TestBotsEditAgentOnlyWhenTouched(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.openBotEditForm(botRow{manifest: bots.BotManifest{ID: "agent-bot", Agent: "claude"}})
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m.bots.err != "" {
		t.Fatalf("untouched submit should succeed, err=%q", m.bots.err)
	}
	if params := fake.verbParams["update-bot"]; params != nil {
		if _, ok := params["agent"]; ok {
			t.Fatalf("untouched agent should not be sent, params=%v", params)
		}
	}

	fake2 := &botsViewFake{}
	m2 := newBotsViewOS(t, 140, 40, fake2)
	m2.openBotEditForm(botRow{manifest: bots.BotManifest{ID: "agent-bot", Agent: "claude"}})
	agentIx := botsViewFieldIndex(m2, "agent")
	if agentIx < 0 {
		t.Fatalf("edit form missing agent field, fields=%v", m2.bots.form.fields)
	}
	m2.bots.form.cursor = agentIx
	m2.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyRight})
	agentIx = botsViewFieldIndex(m2, "agent")
	touched := m2.bots.form.fields[agentIx].options[m2.bots.form.fields[agentIx].choice]
	if !m2.bots.form.agentTouched {
		t.Fatal("cycling the agent should mark it touched")
	}
	botsViewRightOnSchedule(t, m2)
	afterIx := botsViewFieldIndex(m2, "agent")
	if got := m2.bots.form.fields[afterIx].options[m2.bots.form.fields[afterIx].choice]; got != touched {
		t.Fatalf("schedule rebuild reset agent choice to %q, want %q", got, touched)
	}
	m2.BotsOverlayKey(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m2.bots.err != "" {
		t.Fatalf("submit should succeed, err=%q", m2.bots.err)
	}
	params := fake2.verbParams["update-bot"]
	if params == nil {
		t.Fatalf("no update-bot call, verbs=%v", fake2.verbs)
	}
	if v, _ := params["agent"].(string); v != touched {
		t.Fatalf("update-bot agent = %v, want touched choice %q; params=%v", params["agent"], touched, params)
	}

	fake3 := &botsViewFake{}
	m3 := newBotsViewOS(t, 140, 40, fake3)
	m3.openBotEditForm(botRow{manifest: bots.BotManifest{ID: "preset-bot", Preset: "reviewer"}})
	m3.BotsOverlayKey(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m3.bots.err != "" {
		t.Fatalf("preset submit should succeed, err=%q", m3.bots.err)
	}
	if params := fake3.verbParams["update-bot"]; params != nil {
		if _, ok := params["agent"]; ok {
			t.Fatalf("untouched preset bot should not send agent, params=%v", params)
		}
	}
}

func botsViewRightOnSchedule(t *testing.T, m *OS) {
	t.Helper()
	ix := botsViewFieldIndex(m, "schedule")
	if ix < 0 {
		t.Fatalf("form missing schedule field, fields=%v", m.bots.form.fields)
	}
	m.bots.form.cursor = ix
	m.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyRight})
}

func botsViewRequireFields(t *testing.T, m *OS, present, absent []string) {
	t.Helper()
	for _, key := range present {
		if botsViewFieldIndex(m, key) < 0 {
			t.Fatalf("form missing field %q, fields=%v", key, m.bots.form.fields)
		}
	}
	for _, key := range absent {
		if ix := botsViewFieldIndex(m, key); ix >= 0 {
			t.Fatalf("form should not have field %q, fields=%v", key, m.bots.form.fields)
		}
	}
}

func botsViewCreateTriggers(t *testing.T, fake *botsViewFake) []bots.Trigger {
	t.Helper()
	params := fake.verbParams["create-bot"]
	if params == nil {
		t.Fatalf("no create-bot call, verbs=%v", fake.verbs)
	}
	triggers, ok := params["triggers"].([]bots.Trigger)
	if !ok || len(triggers) != 1 {
		t.Fatalf("create-bot triggers = %v, want one trigger; params=%v", params["triggers"], params)
	}
	return triggers
}

func TestBotsScheduleInlineFields(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	ix := botsViewFieldIndex(m, "schedule")
	if ix < 0 {
		t.Fatalf("new form missing schedule field, fields=%v", m.bots.form.fields)
	}
	field := m.bots.form.fields[ix]
	if field.kind != botFieldEnum {
		t.Fatalf("schedule field should be enum, kind=%v", field.kind)
	}
	wantModes := []string{"Manual", "Interval", "Cron", "Date & Time"}
	if len(field.options) != len(wantModes) {
		t.Fatalf("schedule options = %v, want %v", field.options, wantModes)
	}
	for i, want := range wantModes {
		if field.options[i] != want {
			t.Fatalf("schedule options = %v, want %v", field.options, wantModes)
		}
	}
	if field.choice != 0 {
		t.Fatalf("schedule should default to Manual choice 0, got %d", field.choice)
	}
	if m.bots.form.picker == nil {
		t.Fatal("new form should have a schedule picker")
	}
	botsViewRequireFields(t, m, nil, []string{"schedEvery", "schedCustom", "schedDays", "schedTime", "schedRaw", "schedDate"})

	botsViewRightOnSchedule(t, m)
	botsViewRequireFields(t, m, []string{"schedEvery", "schedCustom"}, []string{"schedDays", "schedTime", "schedRaw", "schedDate"})

	botsViewRightOnSchedule(t, m)
	botsViewRequireFields(t, m, []string{"schedDays", "schedTime"}, []string{"schedEvery", "schedCustom", "schedDate", "schedRaw"})

	botsViewRightOnSchedule(t, m)
	botsViewRequireFields(t, m, []string{"schedDate"}, []string{"schedEvery", "schedCustom", "schedDays", "schedRaw"})

	botsViewRightOnSchedule(t, m)
	botsViewRequireFields(t, m, nil, []string{"schedEvery", "schedCustom", "schedDays", "schedTime", "schedRaw", "schedDate"})

	botsViewRightOnSchedule(t, m)
	botsViewRequireFields(t, m, []string{"schedEvery", "schedCustom"}, []string{"schedDays", "schedTime", "schedRaw", "schedDate"})

	ix = botsViewFieldIndex(m, "schedEvery")
	if ix < 0 {
		t.Fatalf("interval form missing schedEvery field, fields=%v", m.bots.form.fields)
	}
	everyField := &m.bots.form.fields[ix]
	everyField.choice = indexOf(everyField.options, "1h")
	m.botFormEnumChanged(everyField)
	m.bots.form.idLine.Set("sched-bot")
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m.bots.err != "" {
		t.Fatalf("submit with 1h interval should succeed, err=%q", m.bots.err)
	}
	tr := botsViewCreateTriggers(t, fake)[0]
	if tr.Kind != bots.TriggerInterval {
		t.Fatalf("trigger kind = %q, want interval", tr.Kind)
	}
	if tr.Every != "1h" {
		t.Fatalf("trigger every = %q, want 1h", tr.Every)
	}
}

func TestBotsScheduleCronAndOnce(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	botsViewRightOnSchedule(t, m)
	botsViewRightOnSchedule(t, m)
	picker := m.bots.form.picker
	if picker == nil {
		t.Fatal("cron form should have a schedule picker")
	}
	picker.wdToggle()
	if !picker.weekdays[0] {
		t.Fatal("wdToggle at cursor 0 should select Monday")
	}
	picker.hour, picker.minute = 9, 30
	m.bots.form.idLine.Set("cron-bot")
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m.bots.err != "" {
		t.Fatalf("cron submit should succeed, err=%q", m.bots.err)
	}
	tr := botsViewCreateTriggers(t, fake)[0]
	if tr.Kind != bots.TriggerCron {
		t.Fatalf("trigger kind = %q, want cron", tr.Kind)
	}
	if tr.Expr != "30 9 * * 1" {
		t.Fatalf("trigger expr = %q, want %q", tr.Expr, "30 9 * * 1")
	}

	fake2 := &botsViewFake{}
	m2 := newBotsViewOS(t, 140, 40, fake2)
	m2.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	botsViewRightOnSchedule(t, m2)
	botsViewRightOnSchedule(t, m2)
	botsViewRightOnSchedule(t, m2)
	picker2 := m2.bots.form.picker
	if picker2 == nil {
		t.Fatal("once form should have a schedule picker")
	}
	picker2.year, picker2.month, picker2.day = 2026, 3, 31
	picker2.hour, picker2.minute = 10, 15
	m2.bots.form.idLine.Set("once-bot")
	m2.BotsOverlayKey(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m2.bots.err != "" {
		t.Fatalf("once submit should succeed, err=%q", m2.bots.err)
	}
	tr2 := botsViewCreateTriggers(t, fake2)[0]
	if tr2.Kind != bots.TriggerOnce {
		t.Fatalf("trigger kind = %q, want once", tr2.Kind)
	}
	if !strings.HasPrefix(tr2.At, "2026-03-31T10:15") {
		t.Fatalf("trigger at = %q, want prefix 2026-03-31T10:15", tr2.At)
	}
}

func TestBotsScheduleCronRawCustomEdit(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	botsViewRightOnSchedule(t, m)
	botsViewRightOnSchedule(t, m)
	botsViewRequireFields(t, m, []string{"schedDays", "schedTime"}, []string{"schedRaw"})
	row := botRow{manifest: bots.BotManifest{
		ID:       "raw-cron-bot",
		Triggers: []bots.Trigger{{Kind: bots.TriggerCron, Expr: "0 9 1 * *"}},
	}}
	m.openBotEditForm(row)
	ix := botsViewFieldIndex(m, "schedule")
	if ix < 0 || m.bots.form.fields[ix].choice != scheduleCron {
		t.Fatalf("edit form schedule choice = %v, want Cron", m.bots.form.fields)
	}
	botsViewRequireFields(t, m, []string{"schedDays", "schedTime", "schedRaw"}, nil)
	picker := m.bots.form.picker
	if picker == nil || !picker.rawCustom {
		t.Fatalf("edit picker rawCustom = %v, want true", picker)
	}
	daysIx := botsViewFieldIndex(m, "schedDays")
	m.bots.form.cursor = daysIx
	m.BotsOverlayKey(tea.KeyPressMsg{Code: ' ', Text: " "})
	if picker.rawCustom {
		t.Fatal("weekday toggle should clear rawCustom")
	}
	botsViewRequireFields(t, m, []string{"schedDays", "schedTime"}, []string{"schedRaw"})
	tr, err := picker.Result()
	if err != nil || tr.Expr != "0 9 * * 0,2,3,4,5,6" {
		t.Fatalf("after toggle Result = %+v err=%v, want builder expr", tr, err)
	}
}

func TestBotsScheduleCalendarAndTimeForm(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	botsViewRightOnSchedule(t, m)
	botsViewRightOnSchedule(t, m)
	botsViewRightOnSchedule(t, m)
	picker := m.bots.form.picker
	if picker == nil {
		t.Fatal("once form should have a schedule picker")
	}
	picker.year, picker.month, picker.day = 2026, 3, 15
	picker.hour, picker.minute = 9, 0
	picker.timePart = 0
	picker.pendingDigit = -1
	dateIx := botsViewFieldIndex(m, "schedDate")
	if dateIx < 0 {
		t.Fatalf("once form missing schedDate field, fields=%v", m.bots.form.fields)
	}
	if got := m.bots.form.fields[dateIx].kind; got != botFieldCalendar {
		t.Fatalf("schedDate kind = %v, want calendar", got)
	}
	m.bots.form.cursor = dateIx
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if picker.day != 16 {
		t.Fatalf("l on calendar day = %d, want 16", picker.day)
	}
	m.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyRight})
	if picker.month != 4 || picker.day != 16 {
		t.Fatalf("KeyRight on calendar = %04d-%02d-%02d, want 2026-04-16", picker.year, picker.month, picker.day)
	}
	m.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyLeft})
	if picker.month != 3 || picker.day != 16 {
		t.Fatalf("KeyLeft on calendar = %04d-%02d-%02d, want 2026-03-16", picker.year, picker.month, picker.day)
	}
	text := botsViewText(m)
	if !strings.Contains(text, "< March 2026 >") || !strings.Contains(text, "[16]") {
		t.Fatalf("once sheet should render calendar header with bracketed day 16:\n%s", text)
	}
	foundPrev, foundNext := false, false
	for _, hit := range m.bots.sheetHits {
		foundPrev = foundPrev || hit.action == "calprev"
		foundNext = foundNext || hit.action == "calnext"
	}
	if !foundPrev || !foundNext {
		t.Fatalf("once sheet should register calendar arrow hits, got %v", m.bots.sheetHits)
	}
	m.botSheetAction("calnext")
	if picker.month != 4 || m.bots.form.fields[m.bots.form.cursor].key != "schedDate" {
		t.Fatalf("calnext month=%d cursor field=%q, want April on schedDate", picker.month, m.bots.form.fields[m.bots.form.cursor].key)
	}
	m.botSheetAction("calprev")
	if picker.month != 3 {
		t.Fatalf("calprev month=%d, want 3", picker.month)
	}
	timeIx := botsViewFieldIndex(m, "schedTime")
	if timeIx < 0 {
		t.Fatalf("once form missing schedTime field, fields=%v", m.bots.form.fields)
	}
	m.bots.form.cursor = timeIx
	m.BotsOverlayKey(tea.KeyPressMsg{Code: '1', Text: "1"})
	m.BotsOverlayKey(tea.KeyPressMsg{Code: '0', Text: "0"})
	if picker.hour != 10 {
		t.Fatalf("typing 10 hour = %d, want 10", picker.hour)
	}
	m.bots.form.idLine.Set("cal-bot")
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m.bots.err != "" {
		t.Fatalf("once submit should succeed, err=%q", m.bots.err)
	}
	tr := botsViewCreateTriggers(t, fake)[0]
	if tr.Kind != bots.TriggerOnce || !strings.HasPrefix(tr.At, "2026-03-16T10:") {
		t.Fatalf("trigger = %+v, want once At prefix 2026-03-16T10:", tr)
	}
}

func TestBotsSheetOnceAtHeight24(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 24, fake)
	m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	botsViewRightOnSchedule(t, m)
	botsViewRightOnSchedule(t, m)
	botsViewRightOnSchedule(t, m)
	s, _, _, _ := m.renderBotsView()
	lines := strings.Split(s, "\n")
	if len(lines) > 24 {
		t.Fatalf("once sheet at height 24 rendered %d lines", len(lines))
	}
	for i, line := range lines {
		if got := ansi.StringWidth(ansi.Strip(line)); got > 140 {
			t.Fatalf("once sheet line %d is %d cells:\n%s", i, got, ansi.Strip(line))
		}
	}
}

func TestBotsScheduleEditPreselect(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	row := botRow{manifest: bots.BotManifest{
		ID:       "sched-edit-bot",
		Triggers: []bots.Trigger{{Kind: bots.TriggerInterval, Every: "6h"}},
	}}
	m.openBotEditForm(row)
	if !m.bots.form.pickerOK {
		t.Fatal("edit form for interval bot should set pickerOK")
	}
	picker := m.bots.form.picker
	if picker == nil {
		t.Fatal("edit form should have a schedule picker")
	}
	ix := botsViewFieldIndex(m, "schedule")
	if ix < 0 {
		t.Fatalf("edit form missing schedule field, fields=%v", m.bots.form.fields)
	}
	if got := m.bots.form.fields[ix].choice; got != 1 {
		t.Fatalf("schedule choice = %d, want 1 (Interval); options=%v", got, m.bots.form.fields[ix].options)
	}
	everyIx := botsViewFieldIndex(m, "schedEvery")
	if everyIx < 0 {
		t.Fatalf("edit form missing schedEvery field, fields=%v", m.bots.form.fields)
	}
	everyField := m.bots.form.fields[everyIx]
	if want := indexOf(picker.chips, "6h"); everyField.choice != want {
		t.Fatalf("schedEvery choice = %d, want %d for 6h; options=%v chips=%v", everyField.choice, want, everyField.options, picker.chips)
	}
	if got := everyField.options[everyField.choice]; got != "6h" {
		t.Fatalf("schedEvery current option = %q, want 6h", got)
	}
}
