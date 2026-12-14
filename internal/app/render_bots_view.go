package app

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Gaurav-Gosain/tuios/internal/bots"
	"github.com/Gaurav-Gosain/tuios/internal/chromekit"
	"github.com/Gaurav-Gosain/tuios/internal/overlay"
)

const (
	botOneColumn = 80
	botTwoLine   = 120
)

func botFleetWidth(w int) int {
	switch {
	case w >= 170:
		return 56
	case w >= botTwoLine:
		return 48
	default:
		return 38
	}
}

type botViewGeom struct {
	w, h                   int
	hdrY, colTop, colBot   int
	listTop                int
	hintsY                 int
	fleetW, focusX, focusW int
	narrow                 bool
}

func botViewGeometry(w, h int) botViewGeom {
	g := botViewGeom{w: w, h: h}
	if h >= 32 {
		g.hdrY = 1
	}
	g.colTop, g.colBot, g.hintsY = g.hdrY+2, h-2, h-1
	if h < 16 {
		g.colTop, g.colBot = g.hdrY+1, h-1
	}
	g.listTop = g.colTop
	if g.colBot-g.colTop >= 6 {
		g.listTop = g.colTop + 1
	}
	if w >= botOneColumn {
		g.fleetW = botFleetWidth(w)
		g.focusX = g.fleetW + 3
		g.focusW = w - g.fleetW - 5
	} else {
		g.narrow = true
		g.fleetW = w
		g.focusX = 2
		g.focusW = w - 4
	}
	return g
}

func (g botViewGeom) detailRight() int { return g.focusX + g.focusW - 2 }

func (m *OS) renderBotsView() (string, int, int, int) {
	st := &m.bots
	res := m.viewReserve()
	w, top := m.GetRenderWidth(), res.Top
	h := m.GetRenderHeight() - res.Top - res.Bottom
	if w <= 0 || h <= 0 {
		return "", 0, 0, 0
	}
	l := m.cockpitLook()
	st.viewActive = true
	cp := st.canvas.reset(w, h, l.canvas)
	st.canvas = *cp
	c := &st.canvas
	g := botViewGeometry(w, h)
	m.drawBotsHeader(c, l, g)
	if len(st.rows) == 0 && st.err == "" {
		m.drawBotsEmpty(c, l, g)
		m.drawBotsHints(c, l, g)
	} else {
		detailShown := !g.narrow || st.detailOpen
		if !(g.narrow && st.detailOpen) {
			m.drawBotsFleet(c, l, g)
		}
		if detailShown {
			if _, ok := m.selectedBot(); ok {
				m.drawBotsDetail(c, l, g)
			}
		}
		if st.err != "" {
			if y := g.colTop - 1; y > g.hdrY {
				c.text(2, y, w-2, ckSeg{t: ckTrunc(st.err, max(w-4, 0)), fg: l.pal.Warning})
			}
		} else {
			m.drawBotsRegionMark(c, l, g)
		}
		m.drawBotsHints(c, l, g)
	}
	if st.mode == botModeForm {
		c.dim(l, map[color.Color]color.Color{})
		m.drawBotFormSheet(c, l, g)
	}
	return c.render(), top, w, h
}

var botGroupOrder = []string{"Running", "Paused", "Disabled", "Idle"}

func botGroupOf(row botRow) string {
	switch {
	case row.state.AutoPaused:
		return "Paused"
	case !row.manifest.Enabled:
		return "Disabled"
	case row.running > 0:
		return "Running"
	default:
		return "Idle"
	}
}

func botGroupCounts(rows []botRow) [4]int {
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

type botDisplayRow struct {
	head     string
	botIndex int
	count    int
	lines    int
}

func botDisplayRows(rows []botRow, twoLine bool) []botDisplayRow {
	lines := 1
	if twoLine {
		lines = 2
	}
	var out []botDisplayRow
	for _, group := range botGroupOrder {
		var idxs []int
		for i, row := range rows {
			if botGroupOf(row) == group {
				idxs = append(idxs, i)
			}
		}
		if len(idxs) == 0 {
			continue
		}
		out = append(out, botDisplayRow{head: group, botIndex: -1, count: len(idxs), lines: 1})
		for _, i := range idxs {
			out = append(out, botDisplayRow{botIndex: i, lines: lines})
		}
	}
	return out
}

func botDisplayIndex(disp []botDisplayRow, cursor int) int {
	for i, r := range disp {
		if r.botIndex == cursor && r.botIndex >= 0 {
			return i
		}
	}
	return -1
}

func (m *OS) botFleetTwoLine(g botViewGeom) bool {
	st := &m.bots
	if g.fleetW < 48 {
		return false
	}
	visible := g.colBot - g.listTop
	if st.confirmDelete {
		visible -= 2
	}
	seen := map[string]bool{}
	for _, row := range st.rows {
		seen[botGroupOf(row)] = true
	}
	heads := len(seen)
	return heads+2*len(st.rows) <= visible
}

func botAdjustScroll(disp []botDisplayRow, start, curIdx, height int) int {
	if len(disp) == 0 || height <= 0 {
		return 0
	}
	if curIdx < 0 {
		curIdx = 0
	}
	if start > curIdx {
		start = curIdx
	}
	if start < 0 {
		start = 0
	}
	end := start
	acc := 0
	for end < len(disp) && acc+disp[end].lines <= height {
		acc += disp[end].lines
		end++
	}
	if curIdx >= end {
		acc = disp[curIdx].lines
		s := curIdx
		for s > 0 && acc+disp[s-1].lines <= height {
			s--
			acc += disp[s].lines
		}
		start = s
	}
	acc = 0
	maxStart := len(disp)
	for maxStart > 0 && acc+disp[maxStart-1].lines <= height {
		maxStart--
		acc += disp[maxStart].lines
	}
	if start > maxStart {
		start = maxStart
	}
	return start
}

func botStatusGlyph(l ckLook, row botRow) (string, color.Color) {
	pal := l.pal
	switch botGroupOf(row) {
	case "Running":
		return l.g(ckGlyphWorking), pal.Busy
	case "Paused":
		return l.g(ckGlyphLimit), pal.Warn
	default:
		return l.g(ckGlyphIdle), pal.FgMute
	}
}

func (m *OS) drawBotsHeader(c *ckCanvas, l ckLook, g botViewGeom) {
	pal := l.pal
	st := &m.bots
	x := c.text(2, g.hdrY, 0, ckSeg{t: "Bots", fg: pal.Fg, attrs: ckBold})
	x += 3
	counts := botGroupCounts(st.rows)
	glyphs := []struct {
		g    string
		ink  color.Color
		word string
	}{
		{l.g(ckGlyphWorking), pal.Busy, "running"},
		{l.g(ckGlyphLimit), pal.Warn, "paused"},
		{l.g(ckGlyphIdle), pal.FgMute, "disabled"},
		{l.g(ckGlyphIdle), pal.FgMute, "idle"},
	}
	pillW := ckWidth(ckSeg{t: " + New bot "})
	pillX := g.w - 2 - pillW
	limit := max(pillX-3, 2)
	for i, chip := range glyphs {
		if counts[i] == 0 && i > 0 {
			continue
		}
		segs := []ckSeg{
			{t: chip.g + " ", fg: chip.ink},
			{t: strconv.Itoa(counts[i]), fg: pal.Fg, attrs: ckBold},
			{t: " " + chip.word, fg: pal.FgDim},
		}
		if x+ckWidth(segs...) > limit {
			segs = segs[:2]
		}
		x = c.text(x, g.hdrY, limit, segs...) + 3
		if x > limit {
			break
		}
	}
	if pillX > x {
		c.textR(g.w-2, g.hdrY, ckSeg{t: " + New bot ", fg: pal.PillFg, bg: pal.Accent, attrs: ckBold})
		c.mark(pal, pillX, g.hdrY, pillW, 1, ckOn)
	}
}

func (m *OS) drawBotsFleet(c *ckCanvas, l ckLook, g botViewGeom) {
	st := &m.bots
	pal := l.pal
	x := 0
	c.fill(x, g.colTop, g.fleetW, max(g.colBot-g.colTop, 0), l.panel)
	listTop := g.listTop
	listBot := g.colBot
	if st.confirmDelete {
		listBot -= 2
	}
	visibleH := max(listBot-listTop, 0)
	disp := botDisplayRows(st.rows, m.botFleetTwoLine(g))
	curIdx := botDisplayIndex(disp, st.cursor)
	st.listScroll = botAdjustScroll(disp, st.listScroll, curIdx, visibleH)
	right := x + g.fleetW - 2
	nameW := 15
	if g.fleetW < 50 {
		nameW = 13
	}
	lineY := listTop
	for i := st.listScroll; i < len(disp); i++ {
		r := disp[i]
		if lineY+r.lines > listBot {
			break
		}
		y := lineY
		lineY += r.lines
		if r.head != "" {
			end := c.text(x+2, y, right, ckSeg{t: r.head, fg: pal.FgDim, attrs: ckBold}, ckSeg{t: "  " + strconv.Itoa(r.count), fg: pal.FgMute})
			c.hline(end+2, y, max(right-end-2, 0), hzGlyph(), l.edgePanel)
			continue
		}
		row := st.rows[r.botIndex]
		cursor := r.botIndex == st.cursor
		ground := l.panel
		if cursor {
			ground = l.cursor
			c.fill(x, y, g.fleetW, r.lines, ground)
		}
		ink := func(col color.Color) color.Color {
			if cursor {
				return chromekit.Readable(col, ground)
			}
			return col
		}
		if cursor {
			for j := range r.lines {
				c.text(x, y+j, 0, ckSeg{t: "▌", fg: pal.Accent})
			}
		}
		group := botGroupOf(row)
		glyph, glyphInk := botStatusGlyph(l, row)
		c.text(x+2, y, right, ckSeg{t: glyph, fg: glyphInk})
		nx := x + 5
		nameInk := pal.Fg
		if group == "Disabled" {
			nameInk = pal.FgDim
		}
		rx := right
		var rightSegs []ckSeg
		leftEnd := nx + nameW + 9
		addSeg := func(s ckSeg) {
			w := ckWidth(append(slicesCloneSegs(rightSegs), s)...)
			if rx-w >= leftEnd+4 {
				rightSegs = append(rightSegs, s)
			}
		}
		if row.running > 0 {
			addSeg(ckSeg{t: fmt.Sprintf("running %d", row.running), fg: ink(pal.Busy), attrs: ckBold})
		}
		if row.nextRunAt > 0 {
			next := "next " + time.Unix(0, row.nextRunAt).Format("15:04")
			var s ckSeg
			if len(rightSegs) > 0 {
				s = ckSeg{t: " " + next, fg: ink(pal.FgMute)}
			} else {
				s = ckSeg{t: next, fg: ink(pal.FgMute)}
			}
			addSeg(s)
		}
		if len(rightSegs) > 0 {
			rx = c.textR(right, y, rightSegs...) - 1
		}
		name := row.manifest.Name
		if name == "" {
			name = row.manifest.ID
		}
		c.text(nx, y, nx+nameW, ckSeg{t: ckTrunc(name, nameW), fg: ink(nameInk), attrs: ckBold})
		mode := row.manifest.RuntimeMode
		if mode != "" {
			c.text(nx+nameW, y, max(rx, nx+nameW), ckSeg{t: ckPad(mode, 9), fg: ink(pal.FgDim)})
		}
		if r.lines > 1 {
			verb := strings.ToLower(group)
			if group == "Running" && row.running > 0 {
				verb = fmt.Sprintf("running %d", row.running)
			}
			rest := bots.FormatTriggers(row.manifest.Triggers)
			if row.manifest.Cwd != "" {
				rest += " · " + row.manifest.Cwd
			}
			lx := c.text(nx, y+1, right, ckSeg{t: verb, fg: ink(glyphInk), attrs: ckBold})
			if rest != "" {
				c.text(lx+2, y+1, right, ckSeg{t: ckTrunc(rest, max(right-lx-2, 0)), fg: ink(pal.FgDim)})
			}
		}
		if cursor {
			c.mark(pal, x+1, y, g.fleetW-1, r.lines, chromekit.RowState{Cursor: true, Focused: st.region == botRegionList})
		}
	}
	if st.confirmDelete {
		id := ""
		if row, ok := m.selectedBot(); ok {
			id = row.manifest.ID
		}
		c.text(x+2, g.colBot-2, right, ckSeg{t: "Delete " + id + "?", fg: pal.Warning, attrs: ckBold})
		c.text(x+2, g.colBot-1, right, ckSeg{t: "y delete · n cancel", fg: pal.FgDim})
	}
}

func slicesCloneSegs(in []ckSeg) []ckSeg {
	out := make([]ckSeg, len(in))
	copy(out, in)
	return out
}

type botMetaSeg struct {
	t    string
	role string
}

func botMetaSegs(row botRow) []botMetaSeg {
	var segs []botMetaSeg
	if row.manifest.Agent != "" {
		segs = append(segs, botMetaSeg{row.manifest.Agent, "agent"})
	}
	if row.manifest.Model != "" {
		segs = append(segs, botMetaSeg{row.manifest.Model, "dim"})
	}
	if row.manifest.Isolation != "" && row.manifest.Isolation != "shared" {
		segs = append(segs, botMetaSeg{row.manifest.Isolation, "dim"})
	}
	if row.manifest.Session != "" {
		segs = append(segs, botMetaSeg{row.manifest.Session, "mute"})
	}
	if row.dir != "" {
		segs = append(segs, botMetaSeg{row.dir, "dir"})
	}
	return segs
}

func botFactLines(row botRow) [][2]string {
	var facts [][2]string
	add := func(label, value string) {
		if value != "" {
			facts = append(facts, [2]string{label, value})
		}
	}
	add("Description", row.manifest.Description)
	add("Template", row.manifest.Template)
	sched := bots.FormatTriggers(row.manifest.Triggers)
	if row.nextRunAt > 0 {
		sched += " · next " + time.Unix(0, row.nextRunAt).Format("2006-01-02 15:04")
	}
	add("Schedule", sched)
	if row.state.LastRunAt > 0 {
		v := time.Unix(0, row.state.LastRunAt).Format("2006-01-02 15:04")
		if row.state.LastStatus != "" {
			v = row.state.LastStatus + " · " + v
		}
		add("Last run", v)
	}
	if row.state.LastSuccessAt > 0 {
		add("Last success", time.Unix(0, row.state.LastSuccessAt).Format("2006-01-02 15:04"))
	}
	if row.state.ConsecutiveFailures > 0 {
		v := strconv.Itoa(row.state.ConsecutiveFailures) + " consecutive"
		if row.state.AutoPaused && row.state.AutoPauseReason != "" {
			v += " · " + row.state.AutoPauseReason
		}
		add("Failures", v)
	}
	return facts
}

func botTaskLines(task string, maxW int) []string {
	if maxW <= 0 {
		return nil
	}
	var lines []string
	cur := ""
	flush := func() {
		if cur != "" {
			lines = append(lines, cur)
			cur = ""
		}
	}
	for _, word := range strings.Fields(task) {
		if ckWidth(ckSeg{t: word}) > maxW {
			flush()
			lines = append(lines, ckTrunc(word, maxW))
			continue
		}
		if cur == "" {
			cur = word
		} else if ckWidth(ckSeg{t: cur + " " + word}) <= maxW {
			cur += " " + word
		} else {
			flush()
			cur = word
		}
	}
	flush()
	return lines
}

func botDetailRunsTop(g botViewGeom, row botRow) int {
	y := g.colTop
	if g.narrow {
		y += 2
	}
	y++
	if len(botMetaSegs(row)) > 0 {
		y += 2
	}
	facts := botFactLines(row)
	y += len(facts)
	if row.manifest.Task != "" {
		if len(facts) > 0 {
			y++
		}
		y++
		ls := botTaskLines(row.manifest.Task, max(g.focusW-4, 0))
		maxLines := g.colBot - 3 - y
		if maxLines < 0 {
			maxLines = 0
		}
		if len(ls) > maxLines {
			ls = ls[:maxLines]
		}
		y += len(ls)
	}
	y++
	return y + 1
}

func botPillInfo(l ckLook, status string, running int) (string, string, color.Color, color.Color) {
	pal := l.pal
	word := status
	switch {
	case strings.HasPrefix(status, "running"):
		if running > 0 {
			word = fmt.Sprintf("running %d", running)
		}
		return l.g(ckGlyphWorking), word, l.busyTint, pal.Busy
	case status == "paused":
		return l.g(ckGlyphLimit), word, l.warnTint, pal.Warn
	default:
		return l.g(ckGlyphIdle), word, l.panel, pal.FgMute
	}
}

func drawBotStatePill(c *ckCanvas, l ckLook, status string, running int, right, y int) int {
	pal := l.pal
	glyph, word, bg, ink := botPillInfo(l, status, running)
	x := c.textR(right, y, ckSeg{t: " " + glyph + " " + word + " ", fg: chromekit.Readable(ink, bg), bg: bg, attrs: ckBold})
	c.mark(pal, x, y, right-x, 1, chromekit.RowState{Cursor: true, Focused: true})
	return x
}

func (m *OS) drawBotsDetail(c *ckCanvas, l ckLook, g botViewGeom) {
	st := &m.bots
	pal := l.pal
	row, ok := m.selectedBot()
	if !ok {
		return
	}
	x := g.focusX
	rightEdge := g.detailRight()
	y := g.colTop
	if g.narrow {
		c.text(2, y, rightEdge, ckSeg{t: "← back", fg: pal.FgDim})
		y += 2
	}
	status := botRowStatus(row)
	pg, pw, _, _ := botPillInfo(l, botRowStatus(row), row.running)
	pillW := ckWidth(ckSeg{t: " " + pg + " " + pw + " "})
	name := row.manifest.Name
	if name == "" {
		name = row.manifest.ID
	}
	titleSegs := []ckSeg{
		{t: name, fg: pal.Fg, attrs: ckBold},
		{t: "  " + row.manifest.ID, fg: pal.FgMute},
	}
	if row.manifest.RuntimeMode != "" {
		titleSegs = append(titleSegs, ckSeg{t: " · " + row.manifest.RuntimeMode, fg: pal.FgDim})
	}
	titleLimit := rightEdge - pillW - 2
	if titleLimit < x+1 {
		titleLimit = rightEdge
	}
	c.text(x, y, titleLimit, titleSegs...)
	drawBotStatePill(c, l, status, row.running, rightEdge, y)
	y++
	meta := botMetaSegs(row)
	if len(meta) > 0 {
		mx := x
		used := 0
		for _, seg := range meta {
			text := seg.t
			isDir := seg.role == "dir"
			fg := pal.FgDim
			switch seg.role {
			case "agent":
				fg = pal.Fg
			case "mute", "dir":
				fg = pal.FgMute
			}
			if isDir {
				room := g.focusW - 4 - used
				if room < 4 {
					break
				}
				text = ckTruncPath(text, room)
			}
			w := ckWidth(ckSeg{t: text})
			gap := 0
			if used > 0 {
				gap = 3
			}
			if used+gap+w > g.focusW-4 {
				break
			}
			if gap > 0 {
				mx += gap
				used += gap
			}
			mx = c.text(mx, y, rightEdge, ckSeg{t: text, fg: fg})
			used += w
		}
		y++
		c.hline(x, y, rightEdge-x, hzGlyph(), l.edgePanel)
		y++
	}
	facts := botFactLines(row)
	for _, f := range facts {
		if y >= g.colBot {
			break
		}
		lx := c.text(x, y, rightEdge, ckSeg{t: f[0], fg: pal.FgMute})
		vx := lx + 2
		if g.focusW >= 40 {
			vx = x + 16
		}
		c.text(vx, y, rightEdge, ckSeg{t: f[1], fg: pal.Fg})
		y++
	}
	if row.manifest.Task != "" {
		if len(facts) > 0 {
			y++
		}
		if y < g.colBot {
			c.text(x, y, rightEdge, ckSeg{t: "Task", fg: pal.FgMute})
			y++
		}
		runsTop := botDetailRunsTop(g, row)
		maxLines := runsTop - 1 - y - 1
		ls := botTaskLines(row.manifest.Task, max(g.focusW-4, 0))
		if maxLines < 0 {
			maxLines = 0
		}
		if len(ls) > maxLines {
			ls = ls[:maxLines]
		}
		for _, line := range ls {
			if y >= g.colBot {
				break
			}
			c.text(x, y, rightEdge, ckSeg{t: line, fg: pal.FgDim})
			y++
		}
	}
	y++
	st.runsTop = -1
	if y < g.colBot {
		end := c.text(x, y, rightEdge, ckSeg{t: "Recent runs", fg: pal.FgDim, attrs: ckBold})
		c.hline(end+2, y, max(rightEdge-end-2, 0), hzGlyph(), l.edgePanel)
		y++
		st.runsTop = y
	}
	focused := (g.narrow && st.detailOpen) || (!g.narrow && st.region == botRegionDetail)
	visible := max(g.colBot-y, 0)
	if len(st.logs) == 0 {
		if y < g.colBot {
			c.text(x, y, rightEdge, ckSeg{t: "No runs yet.", fg: pal.FgDim})
		}
		return
	}
	if st.logsCursor < st.runsScroll {
		st.runsScroll = st.logsCursor
	}
	if visible > 0 && st.logsCursor >= st.runsScroll+visible {
		st.runsScroll = st.logsCursor - visible + 1
	}
	if st.runsScroll < 0 {
		st.runsScroll = 0
	}
	if maxScroll := max(len(st.logs)-visible, 0); st.runsScroll > maxScroll {
		st.runsScroll = maxScroll
	}
	for i := st.runsScroll; i < len(st.logs) && y < g.colBot; i++ {
		r := st.logs[i]
		selected := focused && i == st.logsCursor
		if selected {
			c.fill(x, y, g.focusW, 1, l.cursor)
			c.text(x, y, x+1, ckSeg{t: "▌", fg: pal.Accent})
		}
		ink := func(col color.Color) color.Color {
			if selected {
				return chromekit.Readable(col, l.cursor)
			}
			return col
		}
		var glyph string
		var glyphInk color.Color
		switch r.Status {
		case bots.RunStatusDone:
			glyph, glyphInk = l.g(ckGlyphReview), pal.Success
		case bots.RunStatusErrored, bots.RunStatusTimeout:
			glyph, glyphInk = l.g(ckGlyphFailed), pal.Warn
		case bots.RunStatusRunning:
			glyph, glyphInk = l.g(ckGlyphWorking), pal.Busy
		default:
			glyph, glyphInk = l.g(ckGlyphIdle), pal.FgMute
		}
		cx := x + 2
		var segs []ckSeg
		segs = append(segs, ckSeg{t: glyph, fg: glyphInk})
		segs = append(segs, ckSeg{t: " " + time.Unix(0, r.StartedAt).Format("2006-01-02 15:04"), fg: ink(pal.Fg)})
		if r.Trigger != "" {
			segs = append(segs, ckSeg{t: " " + r.Trigger, fg: ink(pal.FgDim)})
		}
		if r.Session != "" || r.WindowID != "" {
			segs = append(segs, ckSeg{t: " " + r.Session + "/" + r.WindowID, fg: ink(pal.FgMute)})
		}
		detail := r.Summary
		if r.Error != "" {
			detail = r.Error
		}
		if detail != "" {
			segs = append(segs, ckSeg{t: " " + detail, fg: ink(pal.FgDim)})
		}
		c.text(cx, y, rightEdge, segs...)
		if selected {
			c.mark(pal, x+1, y, g.focusW-1, 1, chromekit.RowState{Cursor: true, Focused: true})
		}
		y++
	}
}

func (m *OS) drawBotsRegionMark(c *ckCanvas, l ckLook, g botViewGeom) {
	st := &m.bots
	y := g.colTop - 1
	if y <= g.hdrY {
		return
	}
	if (!g.narrow && st.region == botRegionDetail) || (g.narrow && st.detailOpen) {
		c.text(g.focusX, y, g.focusX+g.focusW, ckSeg{t: strings.Repeat("▁", max(g.focusW, 0)), fg: l.pal.Accent})
		return
	}
	if g.narrow {
		c.text(0, y, g.w, ckSeg{t: strings.Repeat("▁", g.w), fg: l.pal.Accent})
		return
	}
	c.text(0, y, g.fleetW, ckSeg{t: strings.Repeat("▁", g.fleetW), fg: l.pal.Accent})
}

func (m *OS) drawBotsHints(c *ckCanvas, l ckLook, g botViewGeom) {
	st := &m.bots
	pal := l.pal
	enter := overlay.EnterGlyph
	var hints []overlay.Hint
	regionName := "List"
	switch {
	case g.narrow && st.detailOpen:
		regionName = "Detail"
		hints = []overlay.Hint{{Key: enter, Label: "open pane"}, {Key: "e", Label: "edit"}, {Key: "esc", Label: "back", Priority: overlay.HintEssential}}
	case !g.narrow && st.region == botRegionDetail:
		regionName = "Detail"
		hints = []overlay.Hint{{Key: "j/k", Label: "runs"}, {Key: enter, Label: "open pane"}, {Key: "e", Label: "edit"}, {Key: "r", Label: "run"}, {Key: "tab", Label: "list", Priority: overlay.HintEssential}, {Key: "esc", Label: "back", Priority: overlay.HintEssential}}
	default:
		hints = []overlay.Hint{{Key: "r", Label: "run"}, {Key: "e", Label: "enable/disable"}, {Key: "n", Label: "new"}, {Key: enter, Label: "edit"}, {Key: "l", Label: "runs"}, {Key: "d", Label: "delete"}, {Key: "s", Label: "soul"}, {Key: "m", Label: "memory"}}
		if !g.narrow {
			hints = append(hints, overlay.Hint{Key: "tab", Label: "detail", Priority: overlay.HintEssential})
		}
		hints = append(hints, overlay.Hint{Key: "esc", Label: "close", Priority: overlay.HintEssential})
	}
	room := g.w - 4
	labelW := ckWidth(ckSeg{t: regionName}, ckSeg{t: " ›"}) + 3
	essential := func(h overlay.Hint) bool {
		return h.Key == "tab" || h.Key == "esc" || h.Priority == overlay.HintEssential
	}
	widthOf := func(hs []overlay.Hint) int {
		n := labelW
		for i, h := range hs {
			if i > 0 {
				n += 3
			}
			n += ckWidth(ckSeg{t: h.Key}) + 1 + ckWidth(ckSeg{t: h.Label})
		}
		return n
	}
	countText := strconv.Itoa(len(st.rows)) + " bot"
	if len(st.rows) != 1 {
		countText += "s"
	}
	countW := ckWidth(ckSeg{t: countText})
	showCount := widthOf(hints)+3+countW <= room
	if showCount {
		room -= countW + 3
	}
	for widthOf(hints) > room {
		dropped := false
		for i, h := range hints {
			if !essential(h) {
				hints = append(hints[:i], hints[i+1:]...)
				dropped = true
				break
			}
		}
		if !dropped {
			break
		}
	}
	x := 2
	x = c.text(x, g.hintsY, g.w-2, ckSeg{t: regionName, fg: pal.Fg, attrs: ckBold}, ckSeg{t: " ›", fg: pal.FgDim}) + 3
	for _, h := range hints {
		if x >= g.w-2 {
			break
		}
		x = c.text(x, g.hintsY, g.w-2, ckSeg{t: h.Key, fg: pal.AccentBright, attrs: ckBold}, ckSeg{t: " " + h.Label, fg: pal.FgMute}) + 3
	}
	if showCount && x+countW <= g.w-2 {
		c.textR(g.w-2, g.hintsY, ckSeg{t: countText, fg: pal.FgMute})
	}
}

func botEmptyPillRect(g botViewGeom) (int, int, int) {
	bw := min(g.w-4, 76)
	x := (g.w - bw) / 2
	if x < 0 {
		x = 0
	}
	y := g.colTop + max((g.colBot-g.colTop-4)/2, 0)
	return x, y + 3, ckWidth(ckSeg{t: " n "}, ckSeg{t: " New bot "})
}

func (m *OS) drawBotsEmpty(c *ckCanvas, l ckLook, g botViewGeom) {
	pal := l.pal
	bw := min(g.w-4, 76)
	x := (g.w - bw) / 2
	if x < 0 {
		x = 0
	}
	y := g.colTop + max((g.colBot-g.colTop-4)/2, 0)
	c.text(x, y, x+bw, ckSeg{t: "No bots yet", fg: pal.Fg, attrs: ckBold})
	c.text(x, y+1, x+bw, ckSeg{t: ckTrunc("Create one to run an agent on a schedule.", bw), fg: pal.FgDim})
	px, py, pw := botEmptyPillRect(g)
	c.text(px, py, px+bw, ckSeg{t: " n ", fg: pal.PillFg, bg: pal.Accent, attrs: ckBold}, ckSeg{t: " New bot ", fg: chromekit.Readable(pal.Fg, pal.Card), bg: pal.Card})
	c.mark(pal, px, py, pw, 1, ckOn)
}

func (m *OS) botSheetAction(action string) {
	st := &m.bots
	f := &st.form
	switch {
	case action == "save":
		m.submitBotForm()
	case action == "cancel":
		st.mode = botModeList
		st.err = ""
	case strings.HasPrefix(action, "cycle:") || strings.HasPrefix(action, "cycleprev:"):
		prev := strings.HasPrefix(action, "cycleprev:")
		key := strings.TrimPrefix(action, "cycle:")
		if prev {
			key = strings.TrimPrefix(action, "cycleprev:")
		}
		for i := range f.fields {
			if f.fields[i].key == key && len(f.fields[i].options) > 0 {
				if prev {
					f.fields[i].choice = (f.fields[i].choice - 1 + len(f.fields[i].options)) % len(f.fields[i].options)
				} else {
					f.fields[i].choice = (f.fields[i].choice + 1) % len(f.fields[i].options)
				}
				f.cursor = i
				m.botFormEnumChanged(&f.fields[i])
				f.cursor = i
				break
			}
		}
	case strings.HasPrefix(action, "field:"):
		if idx, err := strconv.Atoi(strings.TrimPrefix(action, "field:")); err == nil && idx >= 0 && idx < len(f.fields) {
			f.cursor = idx
		}
	case strings.HasPrefix(action, "chip:"):
		rest := strings.TrimPrefix(action, "chip:")
		parts := strings.SplitN(rest, ":", 2)
		if len(parts) == 2 {
			for i := range f.fields {
				if f.fields[i].key == parts[0] {
					f.fields[i].choice = indexOf(f.fields[i].options, parts[1])
					f.cursor = i
				}
			}
		}
	case strings.HasPrefix(action, "radio:isolation:"):
		if idx, err := strconv.Atoi(strings.TrimPrefix(action, "radio:isolation:")); err == nil {
			for i := range f.fields {
				if f.fields[i].key == "isolation" && idx >= 0 && idx < len(f.fields[i].options) {
					f.fields[i].choice = idx
					f.cursor = i
				}
			}
		}
	case action == "calprev" || action == "calnext":
		if f.picker != nil {
			delta := 1
			if action == "calprev" {
				delta = -1
			}
			f.picker.addMonths(delta)
			for i := range f.fields {
				if f.fields[i].key == "schedDate" {
					f.cursor = i
					break
				}
			}
		}
	case strings.HasPrefix(action, "wd:"):
		if f.picker != nil {
			if idx, err := strconv.Atoi(strings.TrimPrefix(action, "wd:")); err == nil && idx >= 0 && idx < 7 {
				f.picker.weekdays[idx] = !f.picker.weekdays[idx]
				f.picker.wdCursor = idx
				for i := range f.fields {
					if f.fields[i].key == "schedDays" {
						f.cursor = i
						break
					}
				}
			}
		}
	}
}

func (m *OS) BotsClick(x, y int) (tea.Cmd, bool) {
	st := &m.bots
	hit, ok := m.overlayHitByKind("bots")
	if !ok {
		return nil, false
	}
	lx, ly := x-hit.OriginX, y-hit.OriginY
	g := botViewGeometry(hit.Geo.Width, hit.Geo.Height)
	if st.mode == botModeForm {
		for i := len(st.sheetHits) - 1; i >= 0; i-- {
			sh := st.sheetHits[i]
			if lx >= sh.x0 && lx < sh.x1 && ly >= sh.y0 && ly < sh.y1 {
				m.botSheetAction(sh.action)
				return nil, true
			}
		}
	}
	pillW := ckWidth(ckSeg{t: " + New bot "})
	pillX := g.w - 2 - pillW
	if ly == g.hdrY && lx >= pillX && lx < g.w-2 {
		m.openBotNewForm()
		return nil, true
	}
	if len(st.rows) == 0 && st.err == "" {
		px, py, pw := botEmptyPillRect(g)
		if ly == py && lx >= px && lx < px+pw {
			m.openBotNewForm()
			return nil, true
		}
		return nil, true
	}
	if g.narrow && st.detailOpen {
		if ly == g.colTop && lx >= 2 && lx < 2+ckWidth(ckSeg{t: "← back"}) {
			st.detailOpen = false
			return nil, true
		}
	} else {
		listBot := g.colBot
		if st.confirmDelete {
			listBot -= 2
		}
		if ly >= g.colTop && ly < listBot && lx >= 0 && lx < g.fleetW {
			disp := botDisplayRows(st.rows, m.botFleetTwoLine(g))
			lineY := g.listTop
			for i := st.listScroll; i < len(disp); i++ {
				r := disp[i]
				if ly >= lineY && ly < lineY+r.lines {
					if r.botIndex >= 0 {
						m.botFleetClick(r.botIndex, g)
					}
					return nil, true
				}
				lineY += r.lines
				if lineY >= listBot {
					break
				}
			}
			return nil, true
		}
	}
	detailShown := (!g.narrow || st.detailOpen)
	if detailShown {
		if _, ok := m.selectedBot(); ok {
			rt := st.runsTop
			absY := ly
			if rt >= 0 && absY >= rt && absY < g.colBot && lx >= g.focusX && lx < g.focusX+g.focusW {
				idx := st.runsScroll + (absY - rt)
				if idx >= 0 && idx < len(st.logs) {
					m.botRunClick(idx, g)
				}
				return nil, true
			}
			if lx >= g.focusX && lx < g.focusX+g.focusW && ly >= g.colTop && ly < g.colBot {
				return nil, true
			}
		}
	}
	if ly == g.hdrY && lx >= 0 && lx < g.w {
		return nil, true
	}
	return nil, false
}

func (m *OS) botFleetClick(botIndex int, g botViewGeom) {
	st := &m.bots
	now := time.Now()
	key := "bot:" + strconv.Itoa(botIndex)
	double := st.clickKey == key && now.Sub(st.clickAt) <= m.DoubleClickWindow()
	st.clickAt, st.clickKey = now, key
	if double {
		st.clickKey = ""
	}
	prevID := ""
	if row, ok := m.selectedBot(); ok {
		prevID = row.manifest.ID
	}
	st.cursor = botIndex
	st.region = botRegionList
	if row, ok := m.selectedBot(); ok && row.manifest.ID != prevID {
		st.runsScroll = 0
	}
	if row, ok := m.selectedBot(); ok && st.logsFor != row.manifest.ID {
		m.fetchBotLogs(row.manifest.ID)
	}
	if g.narrow {
		st.detailOpen = true
	} else if double {
		st.region = botRegionDetail
	}
}

func (m *OS) botRunClick(idx int, g botViewGeom) {
	st := &m.bots
	now := time.Now()
	key := "run:" + strconv.Itoa(idx)
	double := st.clickKey == key && now.Sub(st.clickAt) <= m.DoubleClickWindow()
	st.clickAt, st.clickKey = now, key
	if double {
		st.clickKey = ""
	}
	st.logsCursor = idx
	if !g.narrow {
		st.region = botRegionDetail
	}
	if double {
		m.botJumpToRun(idx)
	}
}

func (m *OS) botJumpToRun(idx int) {
	st := &m.bots
	if idx < 0 || idx >= len(st.logs) {
		return
	}
	win := st.logs[idx].WindowID
	if win != "" {
		m.CloseBots()
		_ = m.FocusWindowByID(win)
	}
}

type botSheetLayout struct {
	x0, y0, w0, h0 int
	x, w           int
	wide           bool
	lw, mx, mw     int
	gap            int
	bodyY, bodyH   int
	notes          bool
}

func botFieldColumn(field botField, wide bool) int {
	if !wide {
		return 0
	}
	switch field.key {
	case "runtime", "isolation", "schedule", "schedEvery", "schedCustom", "schedDays", "schedTime", "schedRaw", "schedDate":
		return 1
	}
	return 0
}

func botFieldNote(st *botsOverlayState, field botField, notes bool) string {
	if !notes {
		return ""
	}
	switch field.key {
	case "template":
		f := &st.form
		if f.templateIx > 0 && f.templateIx-1 < len(st.templates) {
			return st.templates[f.templateIx-1].Description
		}
	case "schedule":
		if st.form.pickerOK && st.form.picker != nil {
			return st.form.picker.preview()
		}
	}
	return ""
}

func botFieldRows(st *botsOverlayState, field botField, notes bool) int {
	if field.kind == botFieldCalendar {
		if st.form.picker == nil {
			return 2 + 8
		}
		lines := strings.Split(strings.TrimSuffix(st.form.picker.calendarText(), "\n"), "\n")
		return 2 + len(lines)
	}
	if botFieldNote(st, field, notes) != "" {
		return 3
	}
	return 2
}

func botSheetOffsets(st *botsOverlayState, wide bool, gap int, notes bool) ([]int, [2]int) {
	offsets := make([]int, len(st.form.fields))
	last := [2]int{-1, -1}
	for i, field := range st.form.fields {
		last[botFieldColumn(field, wide)] = i
	}
	var next [2]int
	for i, field := range st.form.fields {
		col := botFieldColumn(field, wide)
		offsets[i] = next[col]
		next[col] += botFieldRows(st, field, notes)
		if i != last[col] {
			next[col] += gap
		}
	}
	return offsets, next
}

func botSheetPlan(g botViewGeom, st *botsOverlayState) botSheetLayout {
	cw, ch := g.w, g.h
	p := botSheetLayout{w0: min(112, cw-4), wide: cw >= 120}
	if cw < 64 {
		p.w0 = cw
	}
	if p.w0 < 1 {
		p.w0 = 1
	}
	p.x0 = max((cw-p.w0)/2, 0)
	pad := 4
	if !p.wide {
		pad = 2
	}
	p.x, p.w = p.x0+pad, max(p.w0-2*pad, 1)
	p.lw = p.w
	if p.wide {
		p.lw = min(p.w/2-2, 44)
		p.mx, p.mw = p.x+p.lw+4, p.w-p.lw-4
	}
	p.bodyY = 3
	for _, try := range []struct {
		gap   int
		notes bool
	}{{1, true}, {0, true}, {0, false}} {
		p.gap, p.notes = try.gap, try.notes
		_, totals := botSheetOffsets(st, p.wide, p.gap, p.notes)
		p.bodyH = max(totals[0], totals[1])
		p.h0 = p.bodyH + 7
		if p.h0 <= ch-2 {
			break
		}
	}
	if p.h0 > ch-2 {
		p.h0 = max(ch-2, 7)
		p.bodyH = max(p.h0-7, 0)
	}
	p.y0 = max((ch-p.h0)/2, 0)
	p.bodyY = p.y0 + 3
	return p
}

func botSheetLabel(c *ckCanvas, l ckLook, t spawnTone, focused bool, x, y int, text string) {
	ink := l.pal.FgDim
	if focused {
		ink = chromekit.ReadableAt(l.pal.AccentBright, t.sheet, chromekit.MarkFloor)
	}
	c.text(x, y, 0, ckSeg{t: text, fg: ink, attrs: ckBold})
}

func botFieldPlaceholder(field botField) string {
	switch field.key {
	case "id":
		return "my-bot"
	case "name":
		return "Bot name"
	case "agent":
		return "claude"
	case "cwd":
		return "working directory"
	case "schedCustom":
		return "e.g. 45m"
	case "schedRaw":
		return "0 9 * * 1-5"
	}
	return ""
}

func (m *OS) drawBotFormSheet(c *ckCanvas, l ckLook, g botViewGeom) {
	st := &m.bots
	f := &st.form
	pal := l.pal
	t := spawnTones(l)
	p := botSheetPlan(g, st)
	st.sheetHits = st.sheetHits[:0]
	hit := func(x0, y0, x1, y1 int, action string) {
		st.sheetHits = append(st.sheetHits, botSheetHit{x0: x0, y0: y0, x1: x1, y1: y1, action: action})
	}
	right := p.x + p.w
	c.fill(p.x0, p.y0, p.w0, p.h0, t.sheet)
	if pal.Depth == chromekit.Depth16 {
		spawnFrame(c, l, p.x0, p.y0, p.w0, p.h0)
	}
	hy := p.y0 + 1
	ex := c.textR(right, hy, ckSeg{t: "esc", fg: t.key, attrs: ckBold}, ckSeg{t: " close", fg: pal.FgMute})
	hit(ex, hy, right, hy+1, "cancel")
	title := "New bot"
	if f.editing() {
		title = "Edit bot " + f.editingID
	}
	c.text(p.x, hy, max(ex-2, p.x), ckSeg{t: title, fg: pal.Fg, attrs: ckBold})
	offsets, totals := botSheetOffsets(st, p.wide, p.gap, p.notes)
	if f.cursor >= 0 && f.cursor < len(f.fields) && p.bodyH > 0 {
		start := offsets[f.cursor]
		rows := botFieldRows(st, f.fields[f.cursor], p.notes)
		if start < f.scroll {
			f.scroll = start
		}
		if start >= f.scroll+p.bodyH {
			if rows > p.bodyH {
				f.scroll = start
			} else {
				f.scroll = start - p.bodyH + rows
			}
		}
		maxScroll := max(max(totals[0], totals[1])-p.bodyH, 0)
		f.scroll = min(max(f.scroll, 0), maxScroll)
	}
	expand := l.g(ckGlyphExpand)
	for i, field := range f.fields {
		col := botFieldColumn(field, p.wide)
		fx, fw := p.x, p.lw
		if col == 1 {
			fx, fw = p.mx, p.mw
		}
		if fw <= 0 {
			fw = p.w
			fx = p.x
		}
		y := p.bodyY + offsets[i] - f.scroll
		focused := i == f.cursor
		{
			y0b := max(y, p.bodyY)
			y1b := min(y+botFieldRows(st, field, p.notes), p.bodyY+p.bodyH)
			if y1b > y0b {
				hit(fx, y0b, fx+fw, y1b, "field:"+strconv.Itoa(i))
			}
		}
		if y >= p.bodyY && y < p.bodyY+p.bodyH {
			botSheetLabel(c, l, t, focused, fx, y, field.label)
		}
		cy := y + 1
		if cy < p.bodyY || cy >= p.bodyY+p.bodyH {
			continue
		}
		switch field.kind {
		case botFieldText:
			c.fill(fx, cy, fw, 1, t.field)
			val := botFieldValue(field, f)
			if val == "" {
				c.text(fx+2, cy, fx+fw, ckSeg{t: botFieldPlaceholder(field), fg: pal.FgDim})
			} else {
				limit := max(fw-4, 0)
				segs := []ckSeg{{t: ckTrunc(val, limit), fg: pal.Fg}}
				if focused {
					segs = append(segs, ckSeg{t: "▌", fg: pal.Fg})
				}
				c.text(fx+2, cy, fx+fw, segs...)
			}
			if pal.Depth == chromekit.Depth16 {
				spawnBrackets(c, l, fx, cy, fw, 1)
			}
		case botFieldCalendar:
			if f.picker != nil {
				lines := strings.Split(strings.TrimSuffix(f.picker.calendarText(), "\n"), "\n")
				for i, line := range lines {
					ly := cy + i
					if ly < p.bodyY || ly >= p.bodyY+p.bodyH {
						continue
					}
					if i == 0 {
						arrowFg := pal.FgMute
						var arrowAttrs uint8
						if focused {
							arrowFg, arrowAttrs = pal.AccentBright, ckBold
						}
						lo := strings.Index(line, "<")
						hi := strings.Index(line, ">")
						if lo >= 0 && hi > lo {
							x := fx
							if lo > 0 {
								x = c.text(x, ly, fx+fw, ckSeg{t: line[:lo], fg: pal.FgDim})
							}
							sx := x
							x = c.text(x, ly, fx+fw, ckSeg{t: line[lo : lo+1], fg: arrowFg, attrs: arrowAttrs})
							hit(sx, ly, x, ly+1, "calprev")
							x = c.text(x, ly, fx+fw, ckSeg{t: line[lo+1 : hi], fg: pal.FgDim})
							sx = x
							x = c.text(x, ly, fx+fw, ckSeg{t: line[hi : hi+1], fg: arrowFg, attrs: arrowAttrs})
							hit(sx, ly, x, ly+1, "calnext")
							if hi+1 < len(line) {
								c.text(x, ly, fx+fw, ckSeg{t: line[hi+1:], fg: pal.FgDim})
							}
							continue
						}
					}
					if lo := strings.Index(line, "["); lo >= 0 {
						if rel := strings.Index(line[lo:], "]"); rel >= 0 {
							hi := lo + rel
							x := fx
							if lo > 0 {
								x = c.text(x, ly, fx+fw, ckSeg{t: line[:lo], fg: pal.FgDim})
							}
							x = c.text(x, ly, fx+fw, ckSeg{t: line[lo : hi+1], fg: pal.AccentBright, attrs: ckBold})
							if hi+1 < len(line) {
								c.text(x, ly, fx+fw, ckSeg{t: line[hi+1:], fg: pal.FgDim})
							}
							continue
						}
					}
					c.text(fx, ly, fx+fw, ckSeg{t: line, fg: pal.FgDim})
				}
			}
		case botFieldTime:
			if f.picker != nil {
				txt := f.picker.timeText()
				hourFg, minFg, colonFg := pal.Fg, pal.Fg, pal.Fg
				var hourAttrs, minAttrs uint8
				if focused {
					hourFg, minFg, colonFg = pal.FgMute, pal.FgMute, pal.FgMute
					if f.picker.timePart == 0 {
						hourFg, hourAttrs = pal.Fg, ckBold
					} else {
						minFg, minAttrs = pal.Fg, ckBold
					}
				}
				c.text(fx, cy, fx+fw,
					ckSeg{t: txt[:2], fg: hourFg, attrs: hourAttrs},
					ckSeg{t: ":", fg: colonFg},
					ckSeg{t: txt[3:], fg: minFg, attrs: minAttrs})
			}
		case botFieldWeekdays:
			if f.picker != nil {
				letters := []string{"M", "T", "W", "T", "F", "S", "S"}
				cx := fx
				for i, letter := range letters {
					glyph, fg := l.g(ckGlyphIdle), pal.FgMute
					attrs := uint8(0)
					if f.picker.weekdays[i] {
						glyph, fg, attrs = "●", pal.Fg, ckBold
					}
					txt := glyph + letter
					bg := t.sheet
					sx := cx
					if focused && i == f.picker.wdCursor {
						bg = t.field
						cx = c.text(cx, cy, fx+fw, ckSeg{t: txt, fg: fg, bg: bg, attrs: attrs})
						c.mark(pal, sx, cy, cx-sx, 1, chromekit.RowState{Cursor: true, Focused: true})
					} else {
						cx = c.text(cx, cy, fx+fw, ckSeg{t: txt, fg: fg, bg: bg, attrs: attrs})
					}
					hit(sx, cy, cx, cy+1, "wd:"+strconv.Itoa(i))
					cx++
				}
			}
		case botFieldEnum:
			cycler := field.kind == botFieldEnum && (field.key == "agent" || field.key == "template" || field.key == "schedule")
			radio := !cycler && (field.key == "isolation" || (len(field.options) == 2 && field.key != "template"))
			dropdown := !cycler && field.key != "schedEvery" && (field.key == "template" || len(field.options) > 3)
			switch {
			case cycler:
				arrowFg, valFg := pal.FgMute, pal.FgDim
				var valAttrs uint8
				if focused {
					arrowFg, valFg, valAttrs = pal.AccentBright, pal.Fg, ckBold
				}
				leftText := chromekit.ArrowLeft() + " "
				rightText := " " + chromekit.ArrowRight()
				leftW := ckWidth(ckSeg{t: leftText})
				rightW := ckWidth(ckSeg{t: rightText})
				room := max(fw-leftW-rightW, 0)
				c.text(fx, cy, fx+fw,
					ckSeg{t: leftText, fg: arrowFg, bg: t.sheet},
					ckSeg{t: ckTrunc(botFieldValue(field, f), room), fg: valFg, bg: t.sheet, attrs: valAttrs},
					ckSeg{t: rightText, fg: arrowFg, bg: t.sheet})
				hit(fx, cy, fx+leftW, cy+1, "cycleprev:"+field.key)
				hit(fx+leftW, cy, fx+fw, cy+1, "cycle:"+field.key)
				if note := botFieldNote(st, field, p.notes); note != "" && cy+1 >= p.bodyY && cy+1 < p.bodyY+p.bodyH {
					c.text(fx, cy+1, fx+fw, ckSeg{t: ckTrunc(note, max(fw, 0)), fg: pal.FgMute})
				}
			case radio:
				rx := fx
				for oi, opt := range field.options {
					mark, mc, ink := l.g(ckGlyphIdle), pal.FgMute, pal.FgDim
					if oi == field.choice {
						mark, mc, ink = l.g(ckGlyphPicked), t.key, pal.Fg
					}
					x0 := rx
					rx = c.text(rx, cy, fx+fw, ckSeg{t: mark, fg: mc}, ckSeg{t: " " + opt, fg: ink})
					hit(x0, cy, rx, cy+1, "radio:isolation:"+strconv.Itoa(oi))
					rx += 4
				}
			case dropdown:
				shown := botFieldValue(field, f)
				room := max(fw-ckWidth(ckSeg{t: " " + expand + "  "})-2, 1)
				seg := ckSeg{t: " " + ckTrunc(shown, room) + " " + expand + " ", fg: pal.Fg, bg: t.field}
				x0 := fx
				end := c.text(fx, cy, fx+fw, seg)
				if focused {
					c.mark(pal, x0, cy, end-x0, 1, chromekit.RowState{Cursor: true, Focused: true})
				}
				if note := botFieldNote(st, field, p.notes); note != "" && cy+1 >= p.bodyY && cy+1 < p.bodyY+p.bodyH {
					c.text(fx, cy+1, fx+fw, ckSeg{t: ckTrunc(note, max(fw, 0)), fg: pal.FgMute})
				}
			default:
				cx := fx
				for oi, opt := range field.options {
					txt := " " + opt + " "
					if cx+ckWidth(ckSeg{t: txt}) > fx+fw {
						break
					}
					seg := ckSeg{t: txt, fg: pal.FgDim, bg: pal.Card}
					if oi == field.choice {
						seg = ckSeg{t: txt, fg: pal.PillFg, bg: pal.Accent, attrs: ckBold}
					}
					x0 := cx
					cx = c.text(cx, cy, fx+fw, seg)
					hit(x0, cy, cx, cy+1, "chip:"+field.key+":"+opt)
					if oi == field.choice {
						c.mark(pal, x0, cy, cx-x0, 1, ckOn)
					}
					cx++
				}
			}
		}
	}
	if st.err != "" && p.h0 >= 5 {
		c.text(p.x, p.y0+p.h0-4, right, ckSeg{t: ckTrunc(st.err, max(p.w, 0)), fg: pal.Warning})
	}
	fy := p.y0 + p.h0 - 2
	primary := "  Save bot  "
	if f.editing() {
		primary = "  Save changes  "
	}
	sx := c.textR(right, fy, ckSeg{t: primary, fg: pal.PillFg, bg: pal.Accent, attrs: ckBold})
	c.mark(pal, sx, fy, right-sx, 1, ckOn)
	cx := c.textR(sx-2, fy, ckSeg{t: "  Cancel  ", fg: pal.Fg, bg: pal.Card})
	hit(sx, fy, right, fy+1, "save")
	hit(cx, fy, sx-2, fy+1, "cancel")
	var keys []ckSeg
	used := 0
	for _, pair := range [][2]string{{overlay.EnterGlyph, "next field   "}, {"tab", "next field   "}, {"←/→", "choose   "}, {"ctrl+s", "save   "}, {"esc", "close"}} {
		pairSegs := []ckSeg{{t: pair[0], fg: t.key, attrs: ckBold}, {t: pair[1], fg: pal.FgMute}}
		if used+ckWidth(pairSegs...) >= cx-p.x-2 {
			break
		}
		keys = append(keys, pairSegs...)
		used += ckWidth(pairSegs...)
	}
	c.text(p.x, fy, max(cx-2, p.x), keys...)
}
