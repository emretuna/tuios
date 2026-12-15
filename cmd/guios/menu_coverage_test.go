package main

import (
	"testing"
)

// TestSessionMenuListsSessionActions: the native Session menu is hand-listed
// in sessionMenuGroups, separately from menuActions (which drives the
// palette). An action added only to menuActions is missing from the macOS
// Session menu with no symptom until a person goes looking — bots.toggle
// shipped exactly that way. Every menuActions entry for the Session menu
// must appear in sessionMenuGroups by its guiAction id, except the
// pre-existing omissions in sessionMenuOmitted.
func TestSessionMenuListsSessionActions(t *testing.T) {
	a := paletteTestApp()
	present := map[string]bool{}
	for _, it := range a.items("Session", sessionMenuGroups...) {
		if it != nil && it.ID != "" {
			present[it.ID] = true
		}
	}
	for _, m := range menuActions {
		if m.menu != "Session" {
			continue
		}
		id := guiAction(m.id)
		if !present[id] && !sessionMenuOmitted[m.id] {
			t.Errorf("menuActions id %q (gui id %q) is missing from the Session menu", m.id, id)
		}
	}
	if present[guiAction("bots.toggle")] {
		t.Errorf("bots.toggle is in the Session menu; it lives in the palette and the rail only")
	}
}

var sessionMenuOmitted = map[string]bool{"machine.keepAwake": true, "machine.forwards": true, "bots.toggle": true}

// TestPaletteListsBotsOnce: the command palette must offer Bots exactly once.
func TestPaletteListsBotsOnce(t *testing.T) {
	a := paletteTestApp()
	found := 0
	for _, it := range a.commandItems() {
		if it.title == "Bots" {
			found++
			if it.run == nil {
				t.Errorf("palette Bots row has no run action")
			}
		}
	}
	if found != 1 {
		t.Errorf("palette Bots rows: %d, want 1", found)
	}
}
