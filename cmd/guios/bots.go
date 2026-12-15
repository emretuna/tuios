package main

import (
	"github.com/Gaurav-Gosain/mygo/ui"
	"github.com/Gaurav-Gosain/tuios/cmd/guios/locales"
	"github.com/Gaurav-Gosain/tuios/internal/bots"
	"github.com/Gaurav-Gosain/tuios/internal/guios/proto"
)

type botListRow struct {
	bots.BotRecord
	Running   int   `json:"running"`
	NextRunAt int64 `json:"next_run_at"`
}

type botList struct {
	Bots  []botListRow `json:"bots"`
	Total int          `json:"total"`
}

type botRuns struct {
	Runs  []bots.RunRecord `json:"runs"`
	Total int              `json:"total"`
}

type botTemplates struct {
	Templates []bots.Template `json:"templates"`
	Total     int             `json:"total"`
}

type botOne struct {
	Bot    botListRow `json:"bot"`
	Soul   string     `json:"soul"`
	Memory string     `json:"memory"`
}

func botGroupOf(row botListRow) string {
	switch {
	case row.State.AutoPaused:
		return "Paused"
	case !row.Manifest.Enabled:
		return "Disabled"
	case row.Running > 0:
		return "Running"
	default:
		return "Idle"
	}
}

var botGroupOrder = []string{"Running", "Paused", "Disabled", "Idle"}

func botGrouped(rows []botListRow) [][]botListRow {
	groups := make([][]botListRow, len(botGroupOrder))
	for _, row := range rows {
		for i, name := range botGroupOrder {
			if botGroupOf(row) == name {
				groups[i] = append(groups[i], row)
				break
			}
		}
	}
	return groups
}

func botGroupCounts(rows []botListRow) [4]int {
	var counts [4]int
	for _, row := range rows {
		for i, name := range botGroupOrder {
			if botGroupOf(row) == name {
				counts[i]++
				break
			}
		}
	}
	return counts
}

func botRunningCount(rows []botListRow) int {
	n := 0
	for _, row := range rows {
		if row.Running > 0 {
			n++
		}
	}
	return n
}

type ckBots struct {
	focus       ui.Handle
	loading     bool
	err         string
	rows        []botListRow
	sel         string
	runs        []bots.RunRecord
	runsFor     string
	runsLoading bool
	sheet       *botSheet
	fetching    bool
	again       bool
	selRun      string
	sheetGen    uint64
	newHover    bool
}

func (b *ckBots) row(id string) (botListRow, bool) {
	for _, r := range b.rows {
		if r.Manifest.ID == id {
			return r, true
		}
	}
	return botListRow{}, false
}

func (b *ckBots) selected() (botListRow, bool) {
	return b.row(b.sel)
}

func (b *ckBots) hasRunningRun() bool {
	for _, r := range b.runs {
		if r.Status == bots.RunStatusRunning {
			return true
		}
	}
	return false
}

func (a *App) fetchBots() {
	cl := a.cockpitClient()
	if cl == nil {
		return
	}
	b := &a.ck.bots
	if b.fetching {
		b.again = true
		return
	}
	b.fetching = true
	if len(b.rows) == 0 {
		b.loading = true
	}
	go func() {
		var out botList
		err := cl.VerbInto("list-bots", nil, false, &out)
		a.update(func() {
			b.fetching = false
			b.loading = false
			if err != nil {
				b.err = err.Error()
			} else {
				b.err, b.rows = "", out.Bots
				if _, ok := b.row(b.sel); !ok {
					b.sel = ""
					for _, g := range botGrouped(b.rows) {
						if len(g) > 0 {
							b.sel = g[0].Manifest.ID
							break
						}
					}
				}
				if b.sel != "" && b.runsFor != b.sel {
					a.fetchRuns(b.sel)
				}
			}
			if b.again {
				b.again = false
				a.fetchBots()
			}
		})
	}()
}

func (a *App) fetchRuns(id string) {
	cl := a.cockpitClient()
	if cl == nil || id == "" {
		return
	}
	b := &a.ck.bots
	if b.runsLoading || b.runsFor == id {
		return
	}
	b.runsLoading = true
	go func() {
		var out botRuns
		err := cl.VerbInto("list-bot-runs", map[string]any{"id": id, "limit": 50}, false, &out)
		a.update(func() {
			b.runsLoading = false
			if err != nil {
				return
			}
			if b.sel != id && b.runsFor != "" && b.runsFor != id {
				a.fetchRuns(b.sel)
				return
			}
			b.runs, b.runsFor = out.Runs, id
			if _, ok := b.run(b.selRun); !ok {
				b.selRun = ""
				if len(b.runs) > 0 {
					b.selRun = b.runs[0].RunID
				}
			}
		})
	}()
}

func (b *ckBots) run(id string) (bots.RunRecord, bool) {
	for _, r := range b.runs {
		if r.RunID == id {
			return r, true
		}
	}
	return bots.RunRecord{}, false
}

func (a *App) botVerb(name string, params map[string]any, after func()) {
	cl := a.cockpitClient()
	if cl == nil {
		a.toast(locales.SpawnNoDaemon())
		return
	}
	go func() {
		_, err := cl.Verb(name, params, true)
		a.update(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			if after != nil {
				after()
			}
		})
	}()
}

func (a *App) botRefresh() {
	a.fetchBots()
	if sel := a.ck.bots.sel; sel != "" {
		a.ck.bots.runsFor = ""
		a.fetchRuns(sel)
	}
}

func (a *App) runBot(id string) {
	cl := a.cockpitClient()
	if cl == nil {
		a.toast(locales.SpawnNoDaemon())
		return
	}
	go func() {
		var out struct {
			Status string `json:"status"`
		}
		err := cl.VerbInto("run-bot", map[string]any{"id": id}, true, &out)
		a.update(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			switch out.Status {
			case "skipped":
				a.toast(locales.BotRunSkipped())
			case "queued":
				a.toast(locales.BotRunQueued())
			}
			a.botRefresh()
		})
	}()
}

func (a *App) stopBotRun(id string) {
	a.botVerb("stop-bot-run", map[string]any{"id": id}, a.botRefresh)
}

func (a *App) toggleBotEnabled(row botListRow) {
	verb := "enable-bot"
	if row.Manifest.Enabled {
		verb = "disable-bot"
	}
	a.botVerb(verb, map[string]any{"id": row.Manifest.ID}, a.botRefresh)
}

func (a *App) askDeleteBot(row botListRow) {
	id := row.Manifest.ID
	name := row.Manifest.Name
	if name == "" {
		name = id
	}
	a.confirm = &confirmation{
		open:    true,
		title:   locales.BotDeleteTitle(name),
		action:  locales.BotDelete(),
		destroy: true,
		run:     func() { a.botVerb("delete-bot", map[string]any{"id": id}, a.botRefresh) },
	}
}

func (a *App) editBotFile(path string) {
	if path == "" {
		return
	}
	h := a.local()
	if h == nil {
		return
	}
	s := a.session(a.selected)
	if s == nil {
		if ag, ok := a.ckSelectedAgent(); ok {
			s = a.session(ag.Session)
		}
	}
	if s == nil {
		for i := range a.st.Sessions {
			if !a.hostOf(a.st.Sessions[i].ID).remote() {
				s = &a.st.Sessions[i]
				break
			}
		}
	}
	if s == nil {
		a.toast(locales.CockpitNoPane())
		return
	}
	a.closeCockpit()
	a.split(s, proto.CreateParams{Split: a.focusOf(s), Direction: "down", Command: editorCommand(h, path)})
}

func (a *App) ckBotsChanged(ev *proto.DaemonEvent) {
	if a.ck.view != viewBots {
		return
	}
	a.fetchBots()
	if ev != nil && ev.BotID != "" && ev.BotID == a.ck.bots.sel {
		a.ck.bots.runsFor = ""
		a.fetchRuns(ev.BotID)
	}
}
