package main

import (
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Gaurav-Gosain/mygo/ui"

	"github.com/Gaurav-Gosain/tuios/cmd/guios/locales"
	"github.com/Gaurav-Gosain/tuios/internal/bots"
	"github.com/Gaurav-Gosain/tuios/internal/harness"
)

type botSheet struct {
	open          bool
	editingID     string
	gen           uint64
	notice        string
	busy          bool
	templates     []bots.Template
	templateIx    int
	argVals       map[string]string
	argHandles    map[string]ui.Handle
	id            string
	name          string
	task          string
	agent         string
	agentOpts     []string
	cwd           string
	schedText     string
	origAgent     string
	runtimeIx     int
	isolationIx   int
	schedEditable bool
	schedMode     int
	everyIx       int
	customEvery   string
	weekdays      [7]bool
	schedTime     string
	timeSeen      string
	rawCron       string
	rawCustom     bool
	calYear       int
	calMonth      int
	calDay        int

	idH, nameH, taskH, agentH, cwdH ui.Handle
	customEveryH, timeH, rawH       ui.Handle
	templateH, runtimeH, isolationH ui.Handle
	schedModeH, everyH              ui.Handle
	focusDone                       bool
	focusTries                      int
}

func (s *botSheet) editing() bool { return s.editingID != "" }

func (s *botSheet) template() (bots.Template, bool) {
	if s.templateIx <= 0 || s.templateIx-1 >= len(s.templates) {
		return bots.Template{}, false
	}
	return s.templates[s.templateIx-1], true
}

func (s *botSheet) botRebuildArgs() {
	if s.argVals == nil {
		s.argVals = map[string]string{}
	}
	if s.argHandles == nil {
		s.argHandles = map[string]ui.Handle{}
	}
	tpl, ok := s.template()
	if !ok {
		return
	}
	for _, arg := range tpl.Args {
		if _, has := s.argVals[arg.Name]; !has {
			s.argVals[arg.Name] = arg.Default
		}
	}
}

func indexOfStr(list []string, v string) int {
	for i, s := range list {
		if s == v {
			return i
		}
	}
	return 0
}

const (
	botSchedManual = iota
	botSchedInterval
	botSchedCron
	botSchedOnce
)

var botEveryChips = []string{"5m", "15m", "30m", "1h", "6h", "24h"}

var botWeekdayNames = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

func botSchedModeNames() []string {
	return []string{locales.BotSchedManual(), locales.BotSchedInterval(), locales.BotSchedCron(), locales.BotSchedDateTime()}
}

func botSchedInit(s *botSheet, triggers []bots.Trigger, now time.Time) {
	s.weekdays = [7]bool{}
	s.customEvery = ""
	s.rawCron = ""
	s.rawCustom = false
	s.schedMode = botSchedManual
	s.everyIx = 2
	s.schedTime = now.Format("15:04")
	s.timeSeen = s.schedTime
	s.calYear, s.calMonth, s.calDay = now.Year(), int(now.Month()), now.Day()
	if len(triggers) != 1 {
		return
	}
	tr := triggers[0]
	switch tr.Kind {
	case bots.TriggerInterval:
		s.schedMode = botSchedInterval
		s.everyIx = 0
		found := false
		for i, c := range botEveryChips {
			if c == tr.Every {
				s.everyIx = i
				found = true
			}
		}
		if !found {
			s.customEvery = tr.Every
		}
	case bots.TriggerCron:
		s.schedMode = botSchedCron
		if sched, err := bots.ParseCron(tr.Expr); err == nil {
			for d := range 7 {
				if sched.DOW[d] {
					s.weekdays[(d+6)%7] = true
				}
			}
			for h := range 24 {
				if sched.Hour[h] {
					s.schedTime = fmt.Sprintf("%02d:%s", h, s.schedTime[3:])
					break
				}
			}
			for mi := range 60 {
				if sched.Minute[mi] {
					s.schedTime = s.schedTime[:3] + fmt.Sprintf("%02d", mi)
					break
				}
			}
			s.timeSeen = s.schedTime
			if !botCronRepresentable(sched) {
				s.rawCustom = true
				s.rawCron = tr.Expr
			}
		} else {
			s.rawCustom = true
			s.rawCron = tr.Expr
		}
	case bots.TriggerOnce:
		s.schedMode = botSchedOnce
		if ts, err := bots.ParseTimestamp(tr.At); err == nil {
			s.calYear, s.calMonth, s.calDay = ts.Year(), int(ts.Month()), ts.Day()
			s.schedTime = ts.Format("15:04")
			s.timeSeen = s.schedTime
		}
	}
}

func botCronRepresentable(s *bots.CronSchedule) bool {
	minutes, hours := 0, 0
	for _, on := range s.Minute {
		if on {
			minutes++
		}
	}
	for _, on := range s.Hour {
		if on {
			hours++
		}
	}
	if minutes != 1 || hours != 1 {
		return false
	}
	for d := 1; d <= 31; d++ {
		if !s.DOM[d] {
			return false
		}
	}
	for m := 1; m <= 12; m++ {
		if !s.Month[m] {
			return false
		}
	}
	return true
}

func (s *botSheet) botSchedResult() (bots.Trigger, error) {
	var tr bots.Trigger
	hourOf := func() (int, int, error) {
		t, err := time.Parse("15:04", strings.TrimSpace(s.schedTime))
		if err != nil {
			return 0, 0, fmt.Errorf("time must be HH:MM")
		}
		return t.Hour(), t.Minute(), nil
	}
	switch s.schedMode {
	case botSchedInterval:
		every := strings.TrimSpace(s.customEvery)
		if every == "" {
			ix := s.everyIx
			if ix < 0 || ix >= len(botEveryChips) {
				ix = 2
			}
			every = botEveryChips[ix]
		}
		tr = bots.Trigger{Kind: bots.TriggerInterval, Every: every}
	case botSchedCron:
		raw := ""
		if s.rawCustom {
			raw = strings.TrimSpace(s.rawCron)
		}
		if raw != "" {
			tr = bots.Trigger{Kind: bots.TriggerCron, Expr: raw}
		} else {
			hour, minute, err := hourOf()
			if err != nil {
				return bots.Trigger{}, err
			}
			var dow []string
			if s.weekdays[6] {
				dow = append(dow, "0")
			}
			for i := range 6 {
				if s.weekdays[i] {
					dow = append(dow, fmt.Sprint(i+1))
				}
			}
			if len(dow) == 0 {
				return bots.Trigger{}, fmt.Errorf("pick at least one weekday")
			}
			tr = bots.Trigger{Kind: bots.TriggerCron, Expr: fmt.Sprintf("%d %d * * %s", minute, hour, strings.Join(dow, ","))}
		}
	case botSchedOnce:
		hour, minute, err := hourOf()
		if err != nil {
			return bots.Trigger{}, err
		}
		ts := time.Date(s.calYear, time.Month(s.calMonth), s.calDay, hour, minute, 0, 0, time.Local)
		tr = bots.Trigger{Kind: bots.TriggerOnce, At: ts.Format(time.RFC3339)}
	default:
		tr = bots.Trigger{Kind: bots.TriggerManual}
	}
	if err := tr.Validate(); err != nil {
		return bots.Trigger{}, err
	}
	return tr, nil
}

func botAgentOptions(a *App) []string {
	seen := map[string]int{}
	for _, ag := range a.ck.agents {
		if ag.Harness != "" {
			seen[ag.Harness]++
		}
	}
	type agentSeen struct {
		id   string
		seen int
	}
	var active []agentSeen
	for id, n := range seen {
		active = append(active, agentSeen{id, n})
	}
	slices.SortStableFunc(active, func(x, y agentSeen) int {
		if x.seen != y.seen {
			return y.seen - x.seen
		}
		return strings.Compare(x.id, y.id)
	})
	var opts []string
	add := func(id string) {
		if id != "" && !slices.Contains(opts, id) {
			opts = append(opts, id)
		}
	}
	for _, x := range active {
		add(x.id)
	}
	if reg, _ := harness.Load(harness.UserDir()); reg != nil {
		for _, id := range reg.IDs() {
			if _, err := exec.LookPath(reg.Lookup(id).Command()); err != nil {
				continue
			}
			add(id)
		}
	}
	if len(opts) == 0 {
		return []string{"claude"}
	}
	return opts
}

func (a *App) openBotSheet() {
	if a.cockpitClient() == nil {
		a.toast(locales.SpawnNoDaemon())
		return
	}
	b := &a.ck.bots
	if !a.ck.open {
		a.toggleCockpit()
	}
	a.ckSetView(viewBots)
	b.sheetGen++
	s := &botSheet{
		open:          true,
		gen:           b.sheetGen,
		argVals:       map[string]string{},
		argHandles:    map[string]ui.Handle{},
		agentOpts:     botAgentOptions(a),
		schedEditable: true,
	}
	botSchedInit(s, nil, time.Now())
	b.sheet = s
	cl := a.cockpitClient()
	gen := s.gen
	go func() {
		var out botTemplates
		err := cl.VerbInto("list-bot-templates", nil, false, &out)
		a.update(func() {
			cur := a.ck.bots.sheet
			if cur == nil || cur.gen != gen {
				return
			}
			if err != nil {
				cur.notice = err.Error()
				return
			}
			cur.templates = out.Templates
			cur.botRebuildArgs()
		})
	}()
}

func (a *App) openBotEdit(id string) {
	if a.cockpitClient() == nil {
		a.toast(locales.SpawnNoDaemon())
		return
	}
	b := &a.ck.bots
	if !a.ck.open {
		a.toggleCockpit()
	}
	a.ckSetView(viewBots)
	b.sheetGen++
	s := &botSheet{
		open:          true,
		editingID:     id,
		gen:           b.sheetGen,
		argVals:       map[string]string{},
		argHandles:    map[string]ui.Handle{},
		agentOpts:     botAgentOptions(a),
		schedEditable: true,
	}
	botSchedInit(s, nil, time.Now())
	b.sheet = s
	cl := a.cockpitClient()
	gen := s.gen
	go func() {
		var out botOne
		err := cl.VerbInto("get-bot", map[string]any{"id": id}, false, &out)
		a.update(func() {
			cur := a.ck.bots.sheet
			if cur == nil || cur.gen != gen {
				return
			}
			if err != nil {
				cur.notice = err.Error()
				return
			}
			m := out.Bot.Manifest
			cur.name = m.Name
			cur.task = m.Task
			cur.agent = m.Agent
			cur.origAgent = m.Agent
			cur.cwd = m.Cwd
			cur.runtimeIx = indexOfStr(bots.RuntimeModes, m.RuntimeMode)
			cur.isolationIx = indexOfStr(bots.IsolationModes, m.Isolation)
			editable := len(m.Triggers) == 1 && m.Triggers[0].TZ == ""
			if editable {
				switch m.Triggers[0].Kind {
				case bots.TriggerManual, bots.TriggerInterval, bots.TriggerCron, bots.TriggerOnce:
				default:
					editable = false
				}
			}
			cur.schedEditable = editable
			if editable {
				botSchedInit(cur, m.Triggers, time.Now())
			} else {
				cur.schedText = bots.FormatTriggers(m.Triggers)
			}
		})
	}()
}

func (s *botSheet) botParams() (verb string, params map[string]any, err error) {
	trim := strings.TrimSpace
	if s.editing() {
		params = map[string]any{"id": s.editingID}
		if v := trim(s.name); v != "" {
			params["name"] = v
		}
		if s.runtimeIx >= 0 && s.runtimeIx < len(bots.RuntimeModes) {
			params["runtime_mode"] = bots.RuntimeModes[s.runtimeIx]
		}
		params["task"] = trim(s.task)
		if trim(s.agent) != trim(s.origAgent) {
			params["agent"] = trim(s.agent)
		}
		if s.isolationIx >= 0 && s.isolationIx < len(bots.IsolationModes) {
			params["isolation"] = bots.IsolationModes[s.isolationIx]
		}
		if v := trim(s.cwd); v != "" {
			params["cwd"] = v
		}
		if s.schedEditable {
			tr, perr := s.botSchedResult()
			if perr != nil {
				return "", nil, perr
			}
			params["triggers"] = []bots.Trigger{tr}
		}
		return "update-bot", params, nil
	}
	id := trim(s.id)
	if verr := bots.ValidateID(id); verr != nil {
		return "", nil, verr
	}
	tr, perr := s.botSchedResult()
	if perr != nil {
		return "", nil, perr
	}
	params = map[string]any{"id": id}
	if tpl, ok := s.template(); ok {
		params["template"] = tpl.ID
		args := map[string]any{}
		for _, arg := range tpl.Args {
			if v := trim(s.argVals[arg.Name]); v != "" {
				args[arg.Name] = v
			}
		}
		if len(args) > 0 {
			params["args"] = args
		}
	}
	if v := trim(s.name); v != "" {
		params["name"] = v
	}
	if s.runtimeIx >= 0 && s.runtimeIx < len(bots.RuntimeModes) {
		params["runtime_mode"] = bots.RuntimeModes[s.runtimeIx]
	} else {
		params["runtime_mode"] = bots.RuntimeTUI
	}
	if _, ok := s.template(); !ok {
		if v := trim(s.task); v != "" {
			params["task"] = v
		}
	}
	if v := trim(s.agent); v != "" {
		params["agent"] = v
	}
	if s.isolationIx >= 0 && s.isolationIx < len(bots.IsolationModes) {
		params["isolation"] = bots.IsolationModes[s.isolationIx]
	} else {
		params["isolation"] = bots.IsolationShared
	}
	if v := trim(s.cwd); v != "" {
		params["cwd"] = v
	}
	params["triggers"] = []bots.Trigger{tr}
	return "create-bot", params, nil
}

func (a *App) submitBotSheet() {
	s := a.ck.bots.sheet
	if s == nil || s.busy {
		return
	}
	verb, params, err := s.botParams()
	if err != nil {
		s.notice = err.Error()
		return
	}
	cl := a.cockpitClient()
	if cl == nil {
		s.notice = locales.SpawnNoDaemon()
		return
	}
	s.busy = true
	s.notice = ""
	selID := s.editingID
	if selID == "" {
		selID, _ = params["id"].(string)
	}
	go func() {
		_, verr := cl.Verb(verb, params, true)
		a.update(func() {
			cur := a.ck.bots.sheet
			if cur == nil || cur != s {
				return
			}
			cur.busy = false
			if verr != nil {
				cur.notice = verr.Error()
				return
			}
			a.ck.bots.sheet = nil
			if selID != "" {
				a.ck.bots.sel = selID
			}
			a.fetchBots()
		})
	}()
}

func (a *App) botCloseSheet() {
	s := a.ck.bots.sheet
	if s == nil {
		return
	}
	s.open = false
	a.ck.bots.sheet = nil
	a.ck.bots.focus.Focus()
}

func botLabel(c *ui.Context, pal *palette, text string) {
	ui.Text(c, text).FontSize(fsSmall).FontWeight(wMedium).TextColor(pal.textMuted).SingleLine()
}

func botTextField(c *ui.Context, key string, value *string, placeholder string, bind *ui.Handle, pal *palette) {
	var in ui.Element
	frame := ui.Row(c.Key(key)).Cursor(ui.CursorText).Grow(1)
	frame.Children(func() {
		in = ui.TextInputBase(c.Key("in"), value).Bind(bind).Grow(1).MinWidth(0).AlignSelf(ui.Stretch).Padding(0, 8).FontSize(fsBody).Placeholder(placeholder).Label(placeholder)
	})
	field(c, frame, in.Focused(), pal).Padding(0)
}

func (a *App) botComboIx(c *ui.Context, pal *palette, key string, options []string, ix *int, bind *ui.Handle, placeholder string) {
	if len(options) == 0 {
		return
	}
	if *ix < 0 || *ix >= len(options) {
		*ix = 0
	}
	v := options[*ix]
	a.spawnCombo(c, pal, key, &v, placeholder, options, bind, 240)
	if i := slices.Index(options, v); i >= 0 {
		*ix = i
	}
}

func (a *App) botSheetView(c *ui.Context, pal *palette) {
	s := a.ck.bots.sheet
	if s == nil || !a.ck.open {
		return
	}
	start := false
	ui.DialogBase(c.Key("bot-sheet"), &s.open, func(backdrop, panel ui.Element) {
		dialogMotion(backdrop, panel, pal.overlay)
		ww, wh := c.Size()
		w := min(float32(560), ww-2*sp4)
		title := locales.BotNew()
		if s.editing() {
			title = locales.BotEdit()
		}
		floating(panel.Width(w).MaxHeight(wh-2*sp4).Padding(sp5).Gap(sp4).Radius(rSheet).Background(pal.popover), pal).Label(title)
		if c.Shortcut(ui.Cmd, ui.KeyEnter) || c.Shortcut(ui.Ctrl, ui.KeyEnter) {
			start = true
		}
		ui.Scroll(c.Key("bot-sheet-body")).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Gap(sp3).Padding(2).Children(func() {
				a.botSheetFields(c, pal, s)
			})
		})
		if s.notice != "" {
			ui.Text(c, s.notice).FontSize(fsSmall).TextColor(pal.attention).MaxLines(2).Shrink(0)
		}
		ui.Row(c).Gap(sp3).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Spacer(c)
			if button(c, "bot-sheet-cancel", locales.CommonCancel(), "Esc", false, pal) {
				s.open = false
			}
			label := locales.BotCreate()
			if s.editing() {
				label = locales.BotSave()
			}
			if button(c, "bot-sheet-submit", label, "", true, pal) {
				start = true
			}
		})
	})
	if start && s.open {
		a.submitBotSheet()
	}
	if !s.open && a.ck.bots.sheet == s {
		a.botCloseSheet()
		return
	}
	if !s.focusDone && a.ck.bots.sheet == s {
		s.focusTries++
		var h *ui.Handle
		if s.editing() {
			h = &s.nameH
		} else {
			h = &s.idH
		}
		if s.focusTries > 10 || h.FocusWithin(c) && s.focusTries > 3 {
			s.focusDone = true
		} else {
			if !h.FocusWithin(c) {
				h.Focus()
			}
			c.Invalidate()
		}
	}
}

func (a *App) botSheetFields(c *ui.Context, pal *palette, s *botSheet) {
	field := func(label string, fill func()) {
		ui.Column(c).Gap(6).Children(func() {
			botLabel(c, pal, label)
			fill()
		})
	}
	if !s.editing() {
		opts := []string{locales.BotBlank()}
		for _, tpl := range s.templates {
			opts = append(opts, tpl.ID)
		}
		field(locales.BotTemplate(), func() {
			before := s.templateIx
			a.botComboIx(c, pal, "bot-template", opts, &s.templateIx, &s.templateH, locales.BotBlank())
			if s.templateIx != before {
				s.botRebuildArgs()
			}
		})
		if tpl, ok := s.template(); ok {
			for _, arg := range tpl.Args {
				arg := arg
				field(arg.Label, func() { a.botArgField(c, pal, s, arg) })
			}
		}
		field(locales.BotIDLabel(), func() {
			botTextField(c, "bot-id", &s.id, "", &s.idH, pal)
		})
	}
	field(locales.BotNameLabel(), func() {
		botTextField(c, "bot-name", &s.name, "", &s.nameH, pal)
	})
	showTask := s.editing()
	if !s.editing() {
		_, hasTpl := s.template()
		showTask = !hasTpl
	}
	if showTask {
		field(locales.BotTaskLabel(), func() {
			box := ui.Column(c).Radius(rControl).Padding(8, 10, 6, 10).Gap(6).AlignItems(ui.Stretch).Cursor(ui.CursorText)
			fieldFace(box, s.taskH.FocusWithin(c), pal)
			box.Children(func() {
				ui.TextAreaBase(c.Key("bot-task"), &s.task).Bind(&s.taskH).MinHeight(66).MaxHeight(176).
					FontSize(fsProse).LineHeight(1.5).TextColor(pal.text).Placeholder(locales.BotTaskLabel()).Label(locales.BotTaskLabel())
			})
		})
	}
	field(locales.BotRuntimeLabel(), func() {
		a.botComboIx(c, pal, "bot-runtime", bots.RuntimeModes, &s.runtimeIx, &s.runtimeH, bots.RuntimeModes[0])
	})
	field(locales.BotAgentLabel(), func() {
		opts := s.agentOpts
		if s.agent != "" && !slices.Contains(opts, s.agent) {
			opts = append([]string{s.agent}, opts...)
		}
		a.spawnCombo(c, pal, "bot-agent", &s.agent, locales.BotAgentLabel(), opts, &s.agentH, 240)
	})
	field(locales.BotIsolationLabel(), func() {
		a.botComboIx(c, pal, "bot-isolation", bots.IsolationModes, &s.isolationIx, &s.isolationH, bots.IsolationModes[0])
	})
	field(locales.BotCwdLabel(), func() {
		botTextField(c, "bot-cwd", &s.cwd, "", &s.cwdH, pal)
	})
	field(locales.BotScheduleLabel(), func() {
		if !s.schedEditable {
			ui.Text(c, s.schedText).FontSize(fsBody).TextColor(pal.text).SingleLine()
			return
		}
		ui.Column(c).Gap(10).Children(func() {
			a.botComboIx(c, pal, "bot-sched-mode", botSchedModeNames(), &s.schedMode, &s.schedModeH, locales.BotSchedManual())
			switch s.schedMode {
			case botSchedInterval:
				botLabel(c, pal, locales.BotEvery())
				a.botComboIx(c, pal, "bot-every", botEveryChips, &s.everyIx, &s.everyH, botEveryChips[2])
				botLabel(c, pal, locales.BotCustomEvery())
				botTextField(c, "bot-every-custom", &s.customEvery, "30m", &s.customEveryH, pal)
			case botSchedCron:
				if s.schedTime != s.timeSeen {
					s.rawCustom = false
					s.timeSeen = s.schedTime
				}
				botLabel(c, pal, locales.BotDays())
				a.botWeekdays(c, pal, s)
				botLabel(c, pal, locales.BotTime())
				botTextField(c, "bot-sched-time", &s.schedTime, "09:00", &s.timeH, pal)
				if s.rawCustom {
					botLabel(c, pal, locales.BotCronRaw())
					botTextField(c, "bot-cron-raw", &s.rawCron, "0 9 * * 1-5", &s.rawH, pal)
				}
			case botSchedOnce:
				botLabel(c, pal, locales.BotDate())
				a.botCalendar(c, pal, s)
				botLabel(c, pal, locales.BotTime())
				botTextField(c, "bot-sched-time", &s.schedTime, "09:00", &s.timeH, pal)
			}
		})
	})
}

func (a *App) botWeekdays(c *ui.Context, pal *palette, s *botSheet) {
	row := ui.Row(c.Key("bot-days")).Gap(6).AlignItems(ui.Center).Wrap()
	row.Children(func() {
		for i, name := range botWeekdayNames {
			b := ui.Row(c.Key("bot-day-"+name)).Height(hControlSm).Padding(0, 10).Gap(6).Radius(rRow).AlignItems(ui.Center).Shrink(0).Label(name).Cursor(ui.CursorPointer)
			fg, bg := pal.text, pal.chip
			if s.weekdays[i] {
				fg, bg = pal.accentInk, pal.accentFill
			} else if b.Hovered() {
				bg = pal.rowHover
			}
			b.Background(bg).TextColor(fg)
			if b.Clicked() {
				c.Invalidate()
				s.weekdays[i] = !s.weekdays[i]
				s.rawCustom = false
			}
			b.Children(func() {
				ui.Text(c, name).FontSize(fsSmall).FontWeight(wMedium).SingleLine()
			})
		}
	})
}

func (a *App) botCalendar(c *ui.Context, pal *palette, s *botSheet) {
	if s.calMonth < 1 {
		s.calMonth = 1
	}
	if s.calMonth > 12 {
		s.calMonth = 12
	}
	nav := func(key, glyph string, delta int) {
		b := ui.ButtonBase(c.Key(key)).Height(hControlSm).Width(30).Radius(rRow).Label(glyph).Cursor(ui.CursorPointer)
		if b.Hovered() {
			b.Background(pal.rowHover)
		}
		if b.Clicked() {
			c.Invalidate()
			m := s.calMonth + delta
			y := s.calYear
			for m > 12 {
				m -= 12
				y++
			}
			for m < 1 {
				m += 12
				y--
			}
			s.calYear, s.calMonth = y, m
			if dim := botDaysInMonth(y, m); s.calDay > dim {
				s.calDay = dim
			}
		}
		b.Children(func() { ui.Text(c, glyph).FontSize(fsBody) })
	}
	ui.Column(c).Gap(4).Children(func() {
		ui.Row(c.Key("bot-cal-head")).Gap(6).AlignItems(ui.Center).Children(func() {
			nav("bot-cal-prev", "‹", -1)
			ui.Text(c, fmt.Sprintf("%04d-%02d", s.calYear, s.calMonth)).FontSize(fsSmall).FontWeight(wMedium).TextColor(pal.text)
			nav("bot-cal-next", "›", 1)
		})
		ui.Row(c.Key("bot-cal-wd")).Gap(2).Children(func() {
			for _, name := range botWeekdayNames {
				ui.Text(c, name).Width(36).FontSize(fsSmall).TextColor(pal.textFaint).TextAlign(ui.Center).SingleLine()
			}
		})
		dim := botDaysInMonth(s.calYear, s.calMonth)
		first := time.Date(s.calYear, time.Month(s.calMonth), 1, 0, 0, 0, 0, time.Local)
		lead := (int(first.Weekday()) + 6) % 7
		weeks := (lead + dim + 6) / 7
		for wk := range weeks {
			ui.Row(c.Key("bot-cal-wk-" + fmt.Sprint(wk))).Gap(2).Children(func() {
				for col := range 7 {
					d := wk*7 + col - lead + 1
					if d < 1 || d > dim {
						ui.Row(c.Key(fmt.Sprintf("bot-cal-blank-%d-%d", wk, col))).Width(36).Height(28)
						continue
					}
					b := ui.Row(c.Key(fmt.Sprintf("bot-cal-day-%d", d))).Width(36).Height(28).Radius(rRow).AlignItems(ui.Center).Label(fmt.Sprint(d)).Cursor(ui.CursorPointer)
					fg, bg := pal.text, pal.chip
					if d == s.calDay {
						fg, bg = pal.accentInk, pal.accentFill
					} else if b.Hovered() {
						bg = pal.rowHover
					}
					b.Background(bg).TextColor(fg)
					dayNum := d
					if b.Clicked() {
						c.Invalidate()
						s.calDay = dayNum
					}
					b.Children(func() {
						ui.Text(c, fmt.Sprint(dayNum)).FontSize(fsSmall).Grow(1).TextAlign(ui.Center).SingleLine()
					})
				}
			})
		}
	})
}

func botDaysInMonth(year, month int) int {
	return time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.Local).Day()
}

func (a *App) botArgField(c *ui.Context, pal *palette, s *botSheet, arg bots.TemplateArg) {
	if s.argVals == nil {
		s.argVals = map[string]string{}
	}
	if s.argHandles == nil {
		s.argHandles = map[string]ui.Handle{}
	}
	h, ok := s.argHandles[arg.Name]
	if !ok {
		h = ui.Handle{}
		s.argHandles[arg.Name] = h
	}
	switch arg.Type {
	case bots.ArgEnum:
		v := s.argVals[arg.Name]
		if v == "" && len(arg.Options) > 0 {
			v = arg.Options[0]
		}
		a.spawnCombo(c, pal, "bot-arg-"+arg.Name, &v, arg.Label, arg.Options, &h, 240)
		s.argVals[arg.Name] = v
		s.argHandles[arg.Name] = h
	case bots.ArgBool:
		on := s.argVals[arg.Name] == "true"
		toggle(c, &on, pal)
		s.argVals[arg.Name] = strconv.FormatBool(on)
	default:
		v := s.argVals[arg.Name]
		botTextField(c, "bot-arg-"+arg.Name, &v, arg.Default, &h, pal)
		s.argVals[arg.Name] = v
		s.argHandles[arg.Name] = h
	}
}
