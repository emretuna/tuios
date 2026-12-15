package main

import (
	"strings"
	"time"

	"github.com/Gaurav-Gosain/mygo/ui"

	"github.com/Gaurav-Gosain/tuios/cmd/guios/locales"
	"github.com/Gaurav-Gosain/tuios/internal/bots"
	"github.com/Gaurav-Gosain/tuios/internal/guios/client"
)

func botTime(v int64) string {
	if v <= 0 {
		return ""
	}
	return time.Unix(0, v).Local().Format("2006-01-02 15:04")
}

func botName(row botListRow) string {
	if row.Manifest.Name != "" {
		return row.Manifest.Name
	}
	return row.Manifest.ID
}

func botAgent(row botListRow) string {
	if row.Manifest.Agent != "" {
		return row.Manifest.Agent
	}
	return row.Manifest.Preset
}

func (a *App) botsRow(c *ui.Context, pal *palette) {
	running := botRunningCount(a.ck.bots.rows)
	on := a.ck.open && a.ck.view == viewBots
	row := ui.Row(c.Key("bots-row")).Height(rowH).Padding(0, 10, 0, rowInset).Gap(10).AlignItems(ui.Center).Radius(rRow).
		Label(locales.ActionBots()).Cursor(ui.CursorPointer)
	if pal.dark {
		row.Border(1, ui.Transparent)
	}
	switch {
	case on:
		chosen(row.Background(pal.rowSelected), pal)
	case row.Hovered():
		row.Background(pal.rowHover)
	}
	pointerTooltip(c, row, "bots-tip", a.tip(locales.CockpitShowBots(), "bots.toggle"))
	if row.Clicked() && !a.ck.bots.newHover {
		c.Invalidate()
		a.openBotsView()
	}
	row.Children(func() {
		ui.Icon(c, gearIcon).Size(16, 16).TextColor(pal.textMuted).Shrink(0)
		oneLine(c, locales.ActionBots(), fsBody, wMedium).TextColor(pal.text)
		ui.Spacer(c)
		if running > 0 {
			countBadge(c, running, pal.chip, pal.text)
		}
		nb := ui.ButtonBase(c.Key("bots-new")).Size(22, 22).Radius(rRow).Center().Shrink(0).
			Label(locales.BotNew()).Tooltip(a.tip(locales.BotNew(), "bots.toggle"))
		if !row.Hovered() && !nb.Hovered() {
			nb.Opacity(0)
		} else if nb.Hovered() {
			nb.Background(pal.rowHover)
		}
		a.ck.bots.newHover = nb.Hovered()
		nb.Children(func() { ui.Icon(c, plusIcon).Size(14, 14).TextColor(pal.textMuted) })
		if nb.Clicked() {
			c.Invalidate()
			a.openBotSheet()
		}
	})
}

func botCountsText(rows []botListRow) string {
	counts := botGroupCounts(rows)
	var parts []string
	for i, name := range botGroupOrder {
		if counts[i] > 0 {
			parts = append(parts, itoa(counts[i])+" "+strings.ToLower(name))
		}
	}
	return strings.Join(parts, " · ")
}

func botFlat(rows []botListRow) []botListRow {
	var out []botListRow
	for _, g := range botGrouped(rows) {
		out = append(out, g...)
	}
	return out
}

func (a *App) botsView(c *ui.Context, pal *palette, shown float32) {
	b := &a.ck.bots
	if b.err != "" && len(b.rows) == 0 {
		a.ckMessage(c, pal, locales.CockpitTabBots(), b.err)
		return
	}
	root := ui.Column(c.Key("bots")).Grow(1).Basis(0).MinWidth(0).MinHeight(0).AlignItems(ui.Stretch).
		Focusable().FocusRing(false).Bind(&b.focus).Label(locales.CockpitTabBots())
	if a.ck.focusView {
		a.ck.focusView = false
		b.focus.Focus()
	}
	if a.botsKeys(c, root) {
		c.Invalidate()
	}
	root.Children(func() {
		head := ui.Row(c.Key("bots-head")).Shrink(0).Padding(12, 16, 8, 16).Gap(sp3).AlignItems(ui.Center)
		head.Children(func() {
			if button(c, "bot-new", locales.BotNew(), "", true, pal) {
				a.openBotSheet()
			}
			if s := botCountsText(b.rows); s != "" {
				ui.Text(c, s).FontSize(fsSmall).TextColor(pal.textMuted).SingleLine()
			}
		})
		switch {
		case b.loading && len(b.rows) == 0:
			ui.Column(c).Grow(1).Center().Children(func() { ui.Spinner(c) })
		case len(b.rows) == 0:
			emptyBlock(c, pal, nil, locales.BotEmptyTitle(), locales.BotEmptyDetail(), false, func() {
				if button(c, "bot-empty-new", locales.BotNew(), "", true, pal) {
					a.openBotSheet()
				}
			})
		case a.ck.stacked:
			ui.Column(c.Key("bots-stack")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Gap(paneGap).Padding(0, 16, 14, 16).Children(func() {
				a.botListView(c, pal, true)
				a.botDetailView(c, pal)
			})
		default:
			ui.Row(c.Key("bots-cols")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Gap(paneGap).Padding(0, 16, 14, 16).Children(func() {
				a.botListView(c, pal, false)
				a.botDetailView(c, pal)
			})
		}
	})
}

func (a *App) botListView(c *ui.Context, pal *palette, stacked bool) {
	b := &a.ck.bots
	col := ui.Column(c.Key("bot-list")).MinHeight(0).AlignItems(ui.Stretch)
	if stacked {
		col.Height(220).Shrink(0)
	} else {
		col.Width(340).Shrink(0)
	}
	ckPanel(col, pal)
	col.Children(func() {
		ui.Scroll(c.Key("bot-rows")).Grow(1).Padding(8, 8, 12, 8).Children(func() {
			groups := botGrouped(b.rows)
			for gi, group := range groups {
				if len(group) == 0 {
					continue
				}
				name := botGroupOrder[gi]
				head := ui.Row(c.Key("bot-head-"+name)).Height(30).Padding(0, 10).Gap(8).AlignItems(ui.Center).Margin(6, 0, 0, 0)
				head.Children(func() {
					oneLine(c, name, fsSmall, wMedium).TextColor(pal.textMuted)
					ui.Text(c, itoa(len(group))).FontSize(fsSmall).TextColor(pal.text4).FontFeatures("tnum").Shrink(0)
				})
				for _, row := range group {
					a.botRowView(c, pal, row)
				}
			}
		})
	})
}

func (a *App) botSelect(id string) {
	b := &a.ck.bots
	if b.sel == id {
		return
	}
	b.sel = id
	a.fetchRuns(id)
}

func (a *App) botRowView(c *ui.Context, pal *palette, row botListRow) {
	b := &a.ck.bots
	id := row.Manifest.ID
	sel := id == b.sel
	r := ui.Row(c.Key("bot-row-"+id)).Height(float32(ckRowH)).Padding(0, 12, 0, 10).Gap(12).AlignItems(ui.Center).Radius(rControl).Margin(0, 0, 2, 0)
	bg := ui.Transparent
	switch {
	case sel:
		bg = pal.rowSelected
	case r.Hovered():
		bg = pal.rowHover
	}
	r.Background(r.AnimateColor("bg", bg, ui.Animation{Duration: dHoverOut}))
	if r.Pressed() || r.Clicked() {
		a.botSelect(id)
	}
	if r.DoubleClicked() {
		a.openBotEdit(id)
	}
	r.ContextMenu(func(m *ui.Menu) { a.botRowMenu(m, row) })
	var parts []string
	if row.Manifest.RuntimeMode != "" {
		parts = append(parts, row.Manifest.RuntimeMode)
	}
	if ag := botAgent(row); ag != "" {
		parts = append(parts, ag)
	}
	if t := botTime(row.NextRunAt); t != "" {
		parts = append(parts, t)
	}
	if row.State.LastStatus != "" {
		parts = append(parts, row.State.LastStatus)
	}
	line2 := strings.Join(parts, " · ")
	r.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				oneLine(c, botName(row), fsBody, wMedium).TextColor(pal.text)
				ui.Spacer(c)
				if row.Running > 0 {
					ui.Text(c, itoa(row.Running)).FontSize(fsSmall).TextColor(pal.textFaint).FontFeatures("tnum").SingleLine().Shrink(0)
				}
			})
			if line2 != "" {
				ui.Text(c, flat(line2)).FontSize(fsSmall).TextColor(pal.textMuted).SingleLine().Ellipsis("…").MinWidth(0)
			}
		})
	})
}

func (a *App) botRowMenu(m *ui.Menu, row botListRow) {
	id := row.Manifest.ID
	if m.Item(locales.BotRun()).Chosen() {
		a.botSelect(id)
		a.runBot(id)
	}
	if row.Running > 0 && m.Item(locales.BotStopRun()).Chosen() {
		a.botSelect(id)
		a.stopBotRun(id)
	}
	label := locales.BotEnable()
	if row.Manifest.Enabled {
		label = locales.BotDisable()
	}
	if m.Item(label).Chosen() {
		a.botSelect(id)
		a.toggleBotEnabled(row)
	}
	m.Separator()
	if m.Item(locales.BotEdit()).Chosen() {
		a.botSelect(id)
		a.openBotEdit(id)
	}
	if m.Item(locales.BotEditSoul()).Chosen() {
		a.botSelect(id)
		a.editBotFile(row.SoulPath)
	}
	if m.Item(locales.BotEditMemory()).Chosen() {
		a.botSelect(id)
		a.editBotFile(row.MemoryPath)
	}
	m.Separator()
	if m.Item(locales.BotDelete()).Chosen() {
		a.botSelect(id)
		a.askDeleteBot(row)
	}
}

func botFact(c *ui.Context, pal *palette, label, value string) {
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Text(c, label).FontSize(fsSmall).TextColor(pal.textFaint).Width(132).Shrink(0).SingleLine()
		ui.Text(c, value).FontSize(fsBody).TextColor(pal.text).Grow(1).MinWidth(0)
	})
}

func (a *App) botDetailView(c *ui.Context, pal *palette) {
	b := &a.ck.bots
	col := ui.Column(c.Key("bot-detail-col")).Grow(1).Basis(0).MinWidth(0).MinHeight(0).AlignItems(ui.Stretch)
	ckPanel(col, pal)
	row, ok := b.selected()
	if !ok {
		col.Children(func() {
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, locales.BotEmptyTitle()).FontSize(fsBody).TextColor(pal.textMuted)
			})
		})
		return
	}
	col.Children(func() {
		ui.Scroll(c.Key("bot-detail")).Grow(1).Padding(14, 16).Children(func() {
			ui.Column(c).Gap(4).AlignItems(ui.Stretch).Children(func() {
				m := row.Manifest
				botFact(c, pal, "Name", botName(row))
				botFact(c, pal, "ID", m.ID)
				status := botGroupOf(row)
				if m2 := row.State.AutoPauseReason; row.State.AutoPaused && m2 != "" {
					status += " · " + m2
				}
				botFact(c, pal, "Status", status)
				botFact(c, pal, "Runtime", m.RuntimeMode)
				botFact(c, pal, "Agent", botAgent(row))
				if m.Model != "" {
					botFact(c, pal, "Model", m.Model)
				}
				if m.Effort != "" {
					botFact(c, pal, "Effort", m.Effort)
				}
				if m.PermissionMode != "" {
					botFact(c, pal, "Permission mode", m.PermissionMode)
				}
				if m.Template != "" {
					botFact(c, pal, "Template", m.Template)
				}
				botFact(c, pal, "Triggers", bots.FormatTriggers(m.Triggers))
				if t := botTime(row.NextRunAt); t != "" {
					botFact(c, pal, "Next run", t)
				}
				if t := botTime(row.State.LastRunAt); t != "" || row.State.LastStatus != "" {
					v := t
					if row.State.LastStatus != "" {
						if v != "" {
							v += " · "
						}
						v += row.State.LastStatus
					}
					botFact(c, pal, "Last run", v)
				}
				botFact(c, pal, "Cwd", m.Cwd)
				if m.Session != "" {
					botFact(c, pal, "Session", m.Session)
				}
				botFact(c, pal, "Isolation", m.Isolation)
				if m.Isolation == bots.IsolationWorktree && m.BaseBranch != "" {
					botFact(c, pal, "Base branch", m.BaseBranch)
				}
				botFact(c, pal, "Overlap", m.Overlap)
				botFact(c, pal, "Timeout", m.Timeout)
				if m.QuietHours != "" {
					botFact(c, pal, "Quiet hours", m.QuietHours)
				}
				if len(m.Grants) > 0 {
					botFact(c, pal, "Grants", strings.Join(m.Grants, ", "))
				}
				botFact(c, pal, "Task", m.Task)
			})
			ui.Row(c.Key("bot-actions")).Gap(sp2).Wrap().Margin(12, 0, 0, 0).Children(func() {
				id := row.Manifest.ID
				if button(c, "bot-run-act", locales.BotRun(), "", true, pal) {
					a.runBot(id)
				}
				if b.runsFor == id && b.hasRunningRun() {
					if fieldButton(c, "bot-stop-act", locales.BotStopRun(), false, pal) {
						a.stopBotRun(id)
					}
				}
				label := locales.BotEnable()
				if row.Manifest.Enabled {
					label = locales.BotDisable()
				}
				if fieldButton(c, "bot-toggle-act", label, false, pal) {
					a.toggleBotEnabled(row)
				}
				if fieldButton(c, "bot-edit-act", locales.BotEdit(), false, pal) {
					a.openBotEdit(id)
				}
				if fieldButton(c, "bot-soul-act", locales.BotEditSoul(), false, pal) {
					a.editBotFile(row.SoulPath)
				}
				if fieldButton(c, "bot-memory-act", locales.BotEditMemory(), false, pal) {
					a.editBotFile(row.MemoryPath)
				}
				if fieldButton(c, "bot-delete-act", locales.BotDelete(), false, pal) {
					a.askDeleteBot(row)
				}
			})
			ui.Text(c, locales.BotRunsTitle()).FontSize(fsSmall).FontWeight(wMedium).TextColor(pal.textMuted).Margin(16, 0, 6, 0)
			for _, run := range b.runs {
				a.botRunRowView(c, pal, run)
			}
		})
	})
}

func (a *App) botFocusRun(run bots.RunRecord) {
	if run.WindowID == "" {
		a.toast(locales.CockpitNoPane())
		return
	}
	a.goToAgent(client.Agent{Session: run.Session, Window: run.WindowID})
}

func (a *App) botRunRowView(c *ui.Context, pal *palette, run bots.RunRecord) {
	b := &a.ck.bots
	sel := run.RunID != "" && run.RunID == b.selRun
	r := ui.Row(c.Key("bot-run-row-"+run.RunID)).Padding(6, 10).Radius(rControl).Margin(0, 0, 2, 0).AlignItems(ui.Start)
	bg := ui.Transparent
	switch {
	case sel:
		bg = pal.rowSelected
	case r.Hovered():
		bg = pal.rowHover
	}
	r.Background(bg)
	if r.Clicked() {
		b.selRun = run.RunID
	}
	if r.DoubleClicked() {
		a.botFocusRun(run)
	}
	var parts []string
	if run.Status != "" {
		parts = append(parts, run.Status)
	}
	if run.Trigger != "" {
		parts = append(parts, run.Trigger)
	}
	if t := botTime(run.StartedAt); t != "" {
		parts = append(parts, t)
	}
	if run.EndedAt > run.StartedAt && run.StartedAt > 0 {
		parts = append(parts, shortDuration(time.Duration(run.EndedAt-run.StartedAt)))
	}
	detail := run.Summary
	if run.Error != "" {
		detail = run.Error
	}
	var where []string
	if run.Worktree != "" {
		where = append(where, run.Worktree)
	}
	if run.Branch != "" {
		where = append(where, run.Branch)
	}
	r.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, flat(strings.Join(parts, " · "))).FontSize(fsBody).TextColor(pal.text).SingleLine().Ellipsis("…")
			if detail != "" {
				ui.Text(c, flat(detail)).FontSize(fsSmall).TextColor(pal.textMuted).SingleLine().Ellipsis("…")
			}
			if len(where) > 0 {
				ui.Text(c, flat(strings.Join(where, " · "))).FontSize(fsSmall).TextColor(pal.textFaint).SingleLine().Ellipsis("…")
			}
		})
	})
}

func (a *App) botsKeys(c *ui.Context, root ui.Element) (handled bool) {
	b := &a.ck.bots
	if !b.focus.FocusWithin(c) {
		return false
	}
	handled = true
	key := func(m ui.Modifiers, k ui.Key) bool { return root.Shortcut(m, k) }
	move := func(d int) {
		flatRows := botFlat(b.rows)
		if len(flatRows) == 0 {
			return
		}
		ix := -1
		for i, r := range flatRows {
			if r.Manifest.ID == b.sel {
				ix = i
				break
			}
		}
		nix := ix + d
		if ix < 0 {
			nix = 0
		}
		nix = min(max(nix, 0), len(flatRows)-1)
		a.botSelect(flatRows[nix].Manifest.ID)
	}
	if d, to, ok := listMove(root); ok {
		switch {
		case to < 0:
			if f := botFlat(b.rows); len(f) > 0 {
				a.botSelect(f[0].Manifest.ID)
			}
		case to > 0:
			if f := botFlat(b.rows); len(f) > 0 {
				a.botSelect(f[len(f)-1].Manifest.ID)
			}
		default:
			move(d)
		}
		return true
	}
	row, hasRow := b.selected()
	selRun, hasRun := bots.RunRecord{}, false
	if r, ok := b.run(b.selRun); ok {
		selRun, hasRun = r, true
	}
	if text, ok := typedText(root); ok {
		switch text {
		case "j":
			move(1)
		case "k":
			move(-1)
		case "n":
			a.openBotSheet()
		case "r":
			if hasRow {
				a.runBot(row.Manifest.ID)
			}
		case "e":
			if hasRow {
				a.openBotEdit(row.Manifest.ID)
			}
		case "d":
			if hasRow {
				a.askDeleteBot(row)
			}
		case "s":
			if hasRow {
				a.editBotFile(row.SoulPath)
			}
		case "m":
			if hasRow {
				a.editBotFile(row.MemoryPath)
			}
		default:
			handled = false
		}
		return handled
	}
	switch {
	case key(0, ui.KeyEnter):
		if hasRun {
			a.botFocusRun(selRun)
		}
	case key(0, ui.KeyEscape):
		a.ckSetView(viewAgents)
	default:
		handled = false
	}
	return handled
}
