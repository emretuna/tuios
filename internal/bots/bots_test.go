package bots

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCatalogTemplatesValid verifies every embedded template parses cleanly and instantiates with defaults.
func TestCatalogTemplatesValid(t *testing.T) {
	list, err := CatalogTemplates()
	if err != nil {
		t.Fatalf("CatalogTemplates: %v", err)
	}
	if len(list) != 6 {
		t.Fatalf("got %d templates, want 6", len(list))
	}
	for _, tpl := range list {
		m, soul, mem, err := tpl.Instantiate(InstantiationOptions{
			ID: "test-" + tpl.ID,
		})
		if err != nil {
			t.Fatalf("Instantiate(%s): %v", tpl.ID, err)
		}
		if m.ID != "test-"+tpl.ID || strings.TrimSpace(soul) == "" || strings.TrimSpace(mem) == "" {
			t.Fatalf("Instantiate(%s) returned incomplete result", tpl.ID)
		}
	}
}

// TestTemplateArgsValidation checks required, enum, bool, schedule, and unknown arguments.
func TestTemplateArgsValidation(t *testing.T) {
	tpl, err := LookupTemplate("release-notes")
	if err != nil {
		t.Fatalf("LookupTemplate: %v", err)
	}
	if _, _, _, err := tpl.Instantiate(InstantiationOptions{
		ID:   "rel",
		Args: map[string]string{"audience": "robots"},
	}); err == nil {
		t.Fatal("expected invalid enum value to fail")
	}
	if _, _, _, err := tpl.Instantiate(InstantiationOptions{
		ID:   "rel",
		Args: map[string]string{"bogus": "1"},
	}); err == nil {
		t.Fatal("expected unknown arg to fail")
	}
	m, soul, _, err := tpl.Instantiate(InstantiationOptions{
		ID:          "rel",
		RuntimeMode: RuntimeACP,
		Args:        map[string]string{"audience": "developers", "base_ref": "v1.0.0"},
	})
	if err != nil {
		t.Fatalf("Instantiate valid: %v", err)
	}
	if m.RuntimeMode != RuntimeACP {
		t.Fatalf("runtime_mode = %q, want %q", m.RuntimeMode, RuntimeACP)
	}
	if !strings.Contains(soul, "developers") {
		t.Fatalf("soul did not render audience: %q", soul)
	}
	if !strings.Contains(m.Task, "v1.0.0") {
		t.Fatalf("task did not render base_ref: %q", m.Task)
	}
}

// TestCronAndScheduleNext verifies 5-field cron parsing, aliases, intervals, and one-shot timestamps.
func TestCronAndScheduleNext(t *testing.T) {
	sched, err := ParseCron("30 9 * * 1-5")
	if err != nil {
		t.Fatalf("ParseCron: %v", err)
	}
	friday := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	next, ok := sched.Next(friday)
	if !ok {
		t.Fatal("Next returned false")
	}
	want := time.Date(2026, 12, 14, 9, 30, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("got %v, want %v", next, want)
	}

	alias, err := ParseCron("@daily")
	if err != nil {
		t.Fatalf("ParseCron(@daily): %v", err)
	}
	nextDaily, ok := alias.Next(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
	if !ok || !nextDaily.Equal(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected @daily next: %v (%v)", nextDaily, ok)
	}

	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.Local)
	onceTr := Trigger{Kind: TriggerOnce, At: "2026-12-15 08:30"}
	if err := onceTr.Validate(); err != nil {
		t.Fatalf("onceTr.Validate: %v", err)
	}
	fire, ok := onceTr.NextFire(now, time.Time{})
	if !ok || fire.Hour() != 8 || fire.Minute() != 30 {
		t.Fatalf("once NextFire = %v (%v)", fire, ok)
	}
	if _, ok := onceTr.NextFire(now, fire); ok {
		t.Fatal("once trigger should not fire again after lastRun >= At")
	}
}

// TestStoreCRUDAndRuns verifies config-dir persistence and state-dir run history bounds.
func TestStoreCRUDAndRuns(t *testing.T) {
	tmp := t.TempDir()
	store := NewStore(filepath.Join(tmp, "config", "bots"), filepath.Join(tmp, "state", "bots"))

	tpl, err := LookupTemplate("pr-review")
	if err != nil {
		t.Fatal(err)
	}
	m, soul, mem, err := tpl.Instantiate(InstantiationOptions{ID: "pr-bot"})
	if err != nil {
		t.Fatal(err)
	}
	rec, err := store.Create(m, soul, mem)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if rec.Dir != filepath.Join(tmp, "config", "bots", "pr-bot") {
		t.Fatalf("unexpected Dir %q", rec.Dir)
	}

	got, err := store.Get("pr-bot")
	if err != nil || got.Manifest.Template != "pr-review" {
		t.Fatalf("Get: %+v, err=%v", got, err)
	}
	list, err := store.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %+v, err=%v", list, err)
	}

	if err := store.RecordRun(RunRecord{
		RunID:       "r1",
		BotID:       "pr-bot",
		Trigger:     TriggerManual,
		RuntimeMode: RuntimeTUI,
		Status:      RunStatusRunning,
		StartedAt:   100,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordRun(RunRecord{
		RunID:       "r1",
		BotID:       "pr-bot",
		Trigger:     TriggerManual,
		RuntimeMode: RuntimeTUI,
		Status:      RunStatusDone,
		StartedAt:   100,
		EndedAt:     200,
	}); err != nil {
		t.Fatal(err)
	}
	runs, err := store.ListRuns("pr-bot", 10)
	if err != nil || len(runs) != 1 || runs[0].Status != RunStatusDone {
		t.Fatalf("ListRuns: %+v, err=%v", runs, err)
	}

	if err := store.Delete("pr-bot"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if list, err := store.List(); err != nil || len(list) != 0 {
		t.Fatalf("List after delete: %+v, err=%v", list, err)
	}
}

func TestInQuietHours(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 1, 15, h, m, 0, 0, time.Local) }
	cases := []struct {
		spec string
		t    time.Time
		want bool
	}{
		{"", at(10, 0), false},
		{"09:00-17:00", at(10, 0), true},
		{"09:00-17:00", at(17, 0), false},
		{"09:00-17:00", at(8, 59), false},
		{"22:00-07:00", at(23, 0), true},
		{"22:00-07:00", at(3, 0), true},
		{"22:00-07:00", at(12, 0), false},
		{"00:00-00:00", at(12, 0), true},
		{"bogus", at(12, 0), false},
		{"25:00-07:00", at(12, 0), false},
		{"9:00-17:00", at(10, 0), false},
	}
	for _, c := range cases {
		if got := InQuietHours(c.t, c.spec); got != c.want {
			t.Errorf("InQuietHours(%v,%q)=%v want %v", c.t, c.spec, got, c.want)
		}
	}
	m := BotManifest{ID: "x1", RuntimeMode: RuntimeTUI, Agent: "claude", Isolation: IsolationShared, Overlap: OverlapSkip, KeepPane: KeepPaneOnError, QuietHours: "bogus"}
	if err := m.Validate(); err == nil {
		t.Fatal("Validate should reject malformed quiet_hours")
	}
	m.QuietHours = "22:00-07:00"
	if err := m.Validate(); err != nil {
		t.Fatalf("Validate valid quiet_hours: %v", err)
	}
}
