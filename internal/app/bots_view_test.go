package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Gaurav-Gosain/tuios/internal/config"
	"github.com/Gaurav-Gosain/tuios/internal/overlay"
	"github.com/charmbracelet/x/ansi"
)

const botsViewAlphaRow = `{"manifest":{"id":"alpha-bot","name":"Alpha Bot","enabled":true,"runtime_mode":"tui","agent":"claude","model":"opus","isolation":"worktree","cwd":"/tmp/bots/alpha-bot","task":"Alpha task text","triggers":[{"kind":"interval","every":"30m"}]},"dir":"/tmp/bots/alpha-bot","soul_path":"/tmp/bots/alpha-bot/SOUL.md","memory_path":"/tmp/bots/alpha-bot/MEMORY.md","state":{},"running":1,"next_run_at":1767225600000000000}`

const botsViewBetaRow = `{"manifest":{"id":"beta-bot","name":"Beta Bot","enabled":true,"runtime_mode":"tui","agent":"claude","task":"Beta task","triggers":[{"kind":"manual"}]},"dir":"/tmp/bots/beta-bot","soul_path":"/tmp/bots/beta-bot/SOUL.md","memory_path":"/tmp/bots/beta-bot/MEMORY.md","state":{"auto_paused":true,"auto_pause_reason":"3 failures","consecutive_failures":3,"last_run_at":1767139200000000000,"last_status":"errored"},"running":0,"next_run_at":0}`

const botsViewRuns = `{"runs":[{"run_id":"r2","bot_id":"alpha-bot","trigger":"interval","status":"done","started_at":1767139200000000000,"session":"s1","window_id":"win-1","summary":"finished ok"},{"run_id":"r1","bot_id":"alpha-bot","trigger":"manual","status":"errored","started_at":1767052800000000000,"session":"s1","window_id":"win-2","error":"boom"}]}`

type botsViewFake struct {
	rows     []string
	listHits int
	verbs    []string
}

func (f *botsViewFake) call(verb string, _ map[string]any, _ time.Duration) (json.RawMessage, error) {
	f.verbs = append(f.verbs, verb)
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
	for i, field := range m.bots.form.fields {
		if field.key == "schedule" {
			m.bots.form.cursor = i
		}
	}
	m.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.bots.picker == nil {
		t.Fatal("enter on schedule should open picker")
	}
	text := botsViewText(m)
	for _, want := range []string{"Schedule", "Manual", "Interval"} {
		if !strings.Contains(text, want) {
			t.Fatalf("picker sheet missing %q:\n%s", want, text)
		}
	}
	m.bots.picker.mode = scheduleInterval
	if text = botsViewText(m); !strings.Contains(text, "Every") {
		t.Fatalf("interval picker missing Every:\n%s", text)
	}
	m.bots.picker.mode = scheduleCron
	if text = botsViewText(m); !strings.Contains(text, "Days") {
		t.Fatalf("cron picker missing Days:\n%s", text)
	}
	m.bots.picker.mode = scheduleOnce
	if text = botsViewText(m); !strings.Contains(text, "Date") {
		t.Fatalf("once picker missing calendar label:\n%s", text)
	}
	m.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.bots.picker != nil {
		t.Fatal("esc should close picker")
	}
	if m.bots.mode != botModeForm {
		t.Fatalf("esc from picker should stay in form, mode=%v", m.bots.mode)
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
		for i, field := range m.bots.form.fields {
			if field.key == "schedule" {
				m.bots.form.cursor = i
			}
		}
		m.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyEnter})
		if m.bots.picker == nil {
			t.Fatalf("width %d picker should open", w)
		}
		s, _, _, _ = m.renderBotsView()
		for i, line := range strings.Split(s, "\n") {
			if got := ansi.StringWidth(ansi.Strip(line)); got > w {
				t.Fatalf("picker width %d line %d is %d cells:\n%s", w, i, got, ansi.Strip(line))
			}
		}
	}
}

func TestBotsSheetButtonsClearPicker(t *testing.T) {
	fake := &botsViewFake{}
	m := newBotsViewOS(t, 140, 40, fake)
	openPicker := func() {
		m.BotsOverlayKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
		for i, field := range m.bots.form.fields {
			if field.key == "schedule" {
				m.bots.form.cursor = i
			}
		}
		m.BotsOverlayKey(tea.KeyPressMsg{Code: tea.KeyEnter})
		if m.bots.picker == nil {
			t.Fatal("picker should open")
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
	openPicker()
	clickHit("cancel")
	if m.bots.picker != nil {
		t.Fatal("cancel under picker should clear picker")
	}
	if m.bots.mode != botModeList {
		t.Fatalf("cancel under picker should return to list, mode=%v", m.bots.mode)
	}
	openPicker()
	m.bots.form.idLine.Set("click-bot")
	clickHit("save")
	if m.bots.picker != nil {
		t.Fatal("save under picker should clear picker")
	}
	found := false
	for _, v := range fake.verbs {
		if v == "create-bot" {
			found = true
		}
	}
	if !found {
		t.Fatalf("save under picker should submit, verbs=%v", fake.verbs)
	}
}
