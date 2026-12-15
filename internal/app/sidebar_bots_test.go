package app

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func sidebarBotsOS(t *testing.T, w, h int, fake *botsViewFake) *OS {
	t.Helper()
	m := sidebarTestOS(t, w, h, "left")
	m.Settings.SidebarSections = "sessions,bots"
	m.SetInboxVerbCaller(fake.call, func() string { return "nonce" })
	if fake.rows == nil {
		fake.rows = []string{botsViewAlphaRow, botsViewBetaRow}
	}
	return m
}

func sidebarBotsText(lines []string) string {
	return ansi.Strip(strings.Join(lines, "\n"))
}

func TestSidebarBotsSectionDrawsRows(t *testing.T) {
	fake := &botsViewFake{}
	m := sidebarBotsOS(t, 120, 40, fake)
	m.fetchBots()
	lines, _ := m.sidebarPanelLines()
	text := sidebarBotsText(lines)
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "bots") {
		t.Fatalf("panel has no bots header:\n%s", text)
	}
	for _, want := range []string{"Alpha Bot", "Beta Bot", "running", "paused"} {
		if !strings.Contains(text, want) {
			t.Errorf("panel missing %q:\n%s", want, text)
		}
	}
	found := map[string]bool{}
	for _, hit := range m.SidebarHits {
		if hit.Kind == sidebarRowBot {
			found[hit.WindowID] = true
		}
	}
	if !found["alpha-bot"] || !found["beta-bot"] {
		t.Errorf("bot hits = %v, want alpha-bot and beta-bot", found)
	}
}

func TestSidebarBotsSectionEmptyHeaderOnly(t *testing.T) {
	fake := &botsViewFake{rows: []string{}}
	m := sidebarBotsOS(t, 120, 40, fake)
	lines, _ := m.sidebarPanelLines()
	text := strings.ToLower(sidebarBotsText(lines))
	if !strings.Contains(text, "bots") {
		t.Errorf("empty bots section missing header:\n%s", text)
	}
	if strings.Contains(text, "no bots") {
		t.Errorf("empty bots section drew placeholder text:\n%s", text)
	}
	for _, hit := range m.SidebarHits {
		if hit.Kind == sidebarRowBot {
			t.Errorf("unexpected bot hit %q", hit.WindowID)
		}
	}
	for _, h := range []int{4, 8, 12, 24, 40} {
		fake := &botsViewFake{rows: []string{}}
		m := sidebarBotsOS(t, 120, h, fake)
		m.sidebarPanelLines()
		for _, hit := range m.SidebarHits {
			if hit.Kind == sidebarRowBot {
				t.Errorf("height %d: unexpected bot hit %q", h, hit.WindowID)
			}
		}
	}
}

func TestSidebarBotsCursorActivationOpensBot(t *testing.T) {
	fake := &botsViewFake{}
	m := sidebarBotsOS(t, 120, 40, fake)
	m.fetchBots()
	m.sidebarPanelLines()
	idx := -1
	for i, row := range m.SidebarNav {
		if row.Kind == sidebarRowBot && row.WindowID == "beta-bot" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("no beta-bot nav row")
	}
	m.SidebarCursor = idx
	m.SidebarActivateCursor()
	if !m.ShowBots {
		t.Fatal("activation did not open the bots overlay")
	}
	row, ok := m.selectedBot()
	if !ok || row.manifest.ID != "beta-bot" {
		t.Fatalf("selected = %+v ok=%v, want beta-bot", row.manifest, ok)
	}
}

func TestSidebarBotsClickOpensBot(t *testing.T) {
	fake := &botsViewFake{}
	m := sidebarBotsOS(t, 120, 40, fake)
	m.fetchBots()
	m.sidebarPanelLines()
	var hit sidebarRowHit
	for _, h := range m.SidebarHits {
		if h.Kind == sidebarRowBot && h.WindowID == "alpha-bot" {
			hit = h
			break
		}
	}
	if hit.WindowID == "" {
		t.Fatal("no alpha-bot hit")
	}
	if !m.SidebarClick(hit.X0+1, hit.Y0, false) {
		t.Fatal("click was not consumed")
	}
	if !m.ShowBots {
		t.Fatal("click did not open the bots overlay")
	}
	row, ok := m.selectedBot()
	if !ok || row.manifest.ID != "alpha-bot" {
		t.Fatalf("selected = %+v ok=%v, want alpha-bot", row.manifest, ok)
	}
}

func TestSidebarBotsSignatureChanges(t *testing.T) {
	fake := &botsViewFake{}
	m := sidebarBotsOS(t, 120, 40, fake)
	m.fetchBots()
	before := m.sidebarSignature()
	m.bots.rows[0].running++
	if got := m.sidebarSignature(); got == before {
		t.Error("signature did not change when a bot row changed")
	}
	m.bots.rows[0].state.LastStatus = "errored"
	changed := m.sidebarSignature()
	m.SidebarScroll[sidebarSectionBots]++
	if got := m.sidebarSignature(); got == changed {
		t.Error("signature did not change when bots scroll changed")
	}
}

func TestSidebarBotsRefreshPopulatesWithoutOverlay(t *testing.T) {
	fake := &botsViewFake{}
	m := sidebarBotsOS(t, 120, 40, fake)
	if len(m.bots.rows) != 0 || m.ShowBots {
		t.Fatal("precondition: rows populated or overlay open")
	}
	m.handleInboxWatch(inboxWatchMsg{msg: BotsRefreshMsg{}})
	if len(m.bots.rows) != 2 {
		t.Fatalf("rows = %d, want 2 after refresh", len(m.bots.rows))
	}
}

func TestSidebarBotsSnapshotPopulatesWithoutOverlay(t *testing.T) {
	fake := &botsViewFake{}
	m := sidebarBotsOS(t, 120, 40, fake)
	m.handleInboxWatch(inboxWatchMsg{msg: InboxSnapshotMsg{}})
	if len(m.bots.rows) != 2 {
		t.Fatalf("rows = %d, want 2 after snapshot", len(m.bots.rows))
	}
}
