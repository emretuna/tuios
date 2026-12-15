package app

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Gaurav-Gosain/tuios/internal/bots"
	"github.com/Gaurav-Gosain/tuios/internal/harness"
	"github.com/Gaurav-Gosain/tuios/internal/jsonx"
	"github.com/Gaurav-Gosain/tuios/internal/textedit"
)

type botMode int

const (
	botModeList botMode = iota
	botModeForm
)

type botRow struct {
	manifest   bots.BotManifest
	dir        string
	soulPath   string
	memoryPath string
	state      bots.BotState
	running    int
	nextRunAt  int64
}

type botRegion int

const (
	botRegionList botRegion = iota
	botRegionDetail
)

type botsOverlayState struct {
	rows          []botRow
	templates     []bots.Template
	cursor        int
	mode          botMode
	form          botForm
	logs          []bots.RunRecord
	logsFor       string
	logsCursor    int
	confirmDelete bool
	err           string
	region        botRegion
	detailOpen    bool
	listScroll    int
	runsScroll    int
	runsTop       int
	viewActive    bool
	canvas        ckCanvas
	clickAt       time.Time
	clickKey      string
	sheetHits     []botSheetHit
}

type botSheetHit struct {
	x0, y0, x1, y1 int
	action         string
}

type botFieldKind int

const (
	botFieldText botFieldKind = iota
	botFieldEnum
	botFieldWeekdays
	botFieldCalendar
	botFieldTime
)

type botField struct {
	label   string
	key     string
	kind    botFieldKind
	line    *textedit.Line
	options []string
	choice  int
}

type botForm struct {
	fields       []botField
	cursor       int
	scroll       int
	editingID    string
	templateIx   int
	argLines     map[string]*textedit.Line
	idLine       textedit.Line
	nameLine     textedit.Line
	taskLine     textedit.Line
	agentCurrent string
	agentTouched bool
	origTriggers string
	cwdLine      textedit.Line
	picker       *schedulePicker
	pickerOK     bool
}

func (f *botForm) editing() bool { return f.editingID != "" }

// OpenBots shows the Bots manager and fetches the bot list.
func (m *OS) OpenBots() {
	m.ShowBots = true
	m.bots.mode = botModeList
	m.bots.cursor = 0
	m.bots.err = ""
	m.bots.confirmDelete = false
	m.bots.form = botForm{}
	m.bots.region = botRegionList
	m.bots.detailOpen = false
	m.bots.listScroll = 0
	m.bots.runsScroll = 0
	m.bots.runsTop = -1
	m.fetchBots()
	if row, ok := m.selectedBot(); ok {
		m.fetchBotLogs(row.manifest.ID)
	}
	if len(m.bots.templates) == 0 {
		m.fetchBotTemplates()
	}
}

func (m *OS) OpenBotsAt(id string) {
	m.OpenBots()
	for i, row := range m.bots.rows {
		if row.manifest.ID == id {
			m.bots.cursor = i
			break
		}
	}
	m.afterBotSelectionChange()
}

// CloseBots hides the Bots manager.
func (m *OS) CloseBots() {
	m.ShowBots = false
	m.bots.form = botForm{}
	m.bots.confirmDelete = false
	m.bots.err = ""
}

type botRowWire struct {
	Manifest   bots.BotManifest `json:"manifest"`
	Dir        string           `json:"dir"`
	SoulPath   string           `json:"soul_path"`
	MemoryPath string           `json:"memory_path"`
	State      bots.BotState    `json:"state"`
	Running    int              `json:"running"`
	NextRunAt  int64            `json:"next_run_at"`
}

func (m *OS) botVerbCall(verb string, params map[string]any) ([]byte, error) {
	return m.inboxCaller()(verb, params, 10*time.Second)
}

func (m *OS) fetchBots() {
	selID := ""
	if row, ok := m.selectedBot(); ok {
		selID = row.manifest.ID
	}
	raw, err := m.botVerbCall("list-bots", map[string]any{})
	if err != nil {
		m.bots.err = err.Error()
		return
	}
	var res struct {
		Bots []botRowWire `json:"bots"`
	}
	if err := jsonx.Unmarshal(raw, &res); err != nil {
		m.bots.err = err.Error()
		return
	}
	m.bots.rows = make([]botRow, 0, len(res.Bots))
	for _, w := range res.Bots {
		m.bots.rows = append(m.bots.rows, botRow{
			manifest: w.Manifest, dir: w.Dir, soulPath: w.SoulPath, memoryPath: w.MemoryPath,
			state: w.State, running: w.Running, nextRunAt: w.NextRunAt,
		})
	}
	if selID != "" {
		found := false
		for i, row := range m.bots.rows {
			if row.manifest.ID == selID {
				m.bots.cursor = i
				found = true
				break
			}
		}
		if !found {
			m.bots.cursor = min(max(m.bots.cursor, 0), max(len(m.bots.rows)-1, 0))
		}
	} else if m.bots.cursor < 0 || m.bots.cursor >= len(m.bots.rows) {
		m.bots.cursor = min(max(m.bots.cursor, 0), max(len(m.bots.rows)-1, 0))
	}
}

func (m *OS) fetchBotTemplates() {
	raw, err := m.botVerbCall("list-bot-templates", map[string]any{})
	if err != nil {
		m.bots.err = err.Error()
		return
	}
	var res struct {
		Templates []bots.Template `json:"templates"`
	}
	if err := jsonx.Unmarshal(raw, &res); err != nil {
		m.bots.err = err.Error()
		return
	}
	m.bots.templates = res.Templates
}

func (m *OS) selectedBot() (botRow, bool) {
	if m.bots.cursor < 0 || m.bots.cursor >= len(m.bots.rows) {
		return botRow{}, false
	}
	return m.bots.rows[m.bots.cursor], true
}

func botRowStatus(row botRow) string {
	if row.state.AutoPaused {
		return "paused"
	}
	if !row.manifest.Enabled {
		return "disabled"
	}
	if row.running > 0 {
		return fmt.Sprintf("running %d", row.running)
	}
	return "idle"
}

type BotsRefreshMsg struct{}

func (m *OS) refreshBotsLive() {
	st := &m.bots
	if st.mode != botModeList {
		return
	}
	if !m.ShowBots && !sidebarLayoutHas(sidebarSectionBots, &m.Settings) {
		return
	}
	selID := ""
	if row, ok := m.selectedBot(); ok {
		selID = row.manifest.ID
	}
	m.fetchBots()
	if selID != "" {
		if row, ok := m.selectedBot(); ok && row.manifest.ID == selID {
			m.fetchBotLogs(selID)
		}
	}
}

// BotsOverlayKey handles one key in the Bots overlay.
func (m *OS) BotsOverlayKey(msg tea.KeyPressMsg) tea.Cmd {
	st := &m.bots
	if st.mode == botModeList && st.confirmDelete {
		switch msg.String() {
		case "y":
			row, ok := m.selectedBot()
			st.confirmDelete = false
			if ok {
				if _, err := m.botVerbCall("delete-bot", map[string]any{"id": row.manifest.ID}); err != nil {
					st.err = err.Error()
				} else {
					m.fetchBots()
				}
			}
		case "n", "esc":
			st.confirmDelete = false
		}
		return nil
	}
	if st.mode == botModeForm {
		return m.botFormKey(msg)
	}
	narrow := m.GetRenderWidth() < botOneColumn
	if narrow && st.detailOpen {
		return m.botDetailKey(msg)
	}
	if !narrow && st.region == botRegionDetail {
		return m.botDetailKey(msg)
	}
	return m.botListKey(msg)
}

func (m *OS) botListKey(msg tea.KeyPressMsg) tea.Cmd {
	st := &m.bots
	key := msg.String()
	narrow := m.GetRenderWidth() < botOneColumn
	switch key {
	case "esc":
		m.CloseBots()
	case "j", "down":
		if st.cursor < len(st.rows)-1 {
			st.cursor++
			m.afterBotSelectionChange()
		}
	case "k", "up":
		if st.cursor > 0 {
			st.cursor--
			m.afterBotSelectionChange()
		}
	case "enter":
		if row, ok := m.selectedBot(); ok {
			if narrow {
				st.detailOpen = true
			} else {
				m.openBotEditForm(row)
			}
		}
	case "tab":
		if !narrow {
			if row, ok := m.selectedBot(); ok && st.logsFor != row.manifest.ID {
				m.fetchBotLogs(row.manifest.ID)
			}
			st.region = botRegionDetail
		}
	case "n":
		m.openBotNewForm()
	case "r":
		m.botRunSelected()
	case "e":
		if row, ok := m.selectedBot(); ok {
			verb := "enable-bot"
			if row.manifest.Enabled {
				verb = "disable-bot"
			}
			if _, err := m.botVerbCall(verb, map[string]any{"id": row.manifest.ID}); err != nil {
				st.err = err.Error()
			} else {
				m.fetchBots()
			}
		}
	case "l":
		if row, ok := m.selectedBot(); ok {
			if narrow {
				if st.logsFor != row.manifest.ID {
					m.fetchBotLogs(row.manifest.ID)
				}
				st.detailOpen = true
			} else {
				if st.logsFor != row.manifest.ID {
					m.fetchBotLogs(row.manifest.ID)
				}
				st.region = botRegionDetail
			}
		}
	case "d":
		if _, ok := m.selectedBot(); ok {
			st.confirmDelete = true
		}
	case "s":
		if row, ok := m.selectedBot(); ok {
			return m.openInEditor(row.soulPath, 0)
		}
	case "m":
		if row, ok := m.selectedBot(); ok {
			return m.openInEditor(row.memoryPath, 0)
		}
	}
	return nil
}

func (m *OS) fetchBotLogs(botID string) {
	raw, err := m.botVerbCall("list-bot-runs", map[string]any{"id": botID, "limit": 50})
	st := &m.bots
	if err != nil {
		st.err = err.Error()
		return
	}
	var res struct {
		Runs []bots.RunRecord `json:"runs"`
	}
	if err := jsonx.Unmarshal(raw, &res); err != nil {
		st.err = err.Error()
		return
	}
	st.logs = res.Runs
	st.logsFor = botID
	st.logsCursor = 0
}

func (m *OS) afterBotSelectionChange() {
	st := &m.bots
	row, ok := m.selectedBot()
	if !ok {
		return
	}
	if row.manifest.ID != st.logsFor {
		st.runsScroll = 0
		m.fetchBotLogs(row.manifest.ID)
	}
}

func (m *OS) botRunSelected() {
	st := &m.bots
	if row, ok := m.selectedBot(); ok {
		if _, err := m.botVerbCall("run-bot", map[string]any{"id": row.manifest.ID}); err != nil {
			st.err = err.Error()
		} else {
			st.err = ""
			m.fetchBots()
		}
	}
}

func (m *OS) botDetailKey(msg tea.KeyPressMsg) tea.Cmd {
	st := &m.bots
	narrow := m.GetRenderWidth() < botOneColumn
	switch msg.String() {
	case "esc":
		if narrow {
			st.detailOpen = false
		} else {
			st.region = botRegionList
		}
	case "tab", "shift+tab":
		if !narrow {
			if st.region == botRegionDetail {
				st.region = botRegionList
			} else {
				st.region = botRegionDetail
			}
		}
	case "j", "down":
		if st.logsCursor < len(st.logs)-1 {
			st.logsCursor++
		}
	case "k", "up":
		if st.logsCursor > 0 {
			st.logsCursor--
		}
	case "enter":
		m.botJumpToRun(st.logsCursor)
	case "e":
		if row, ok := m.selectedBot(); ok {
			m.openBotEditForm(row)
		}
	case "r":
		m.botRunSelected()
	}
	return nil
}

func (m *OS) openBotNewForm() {
	st := &m.bots
	st.form = botForm{argLines: map[string]*textedit.Line{}, picker: newSchedulePicker(nil, time.Now()), pickerOK: true}
	st.form.templateIx = 0
	st.mode = botModeForm
	st.err = ""
	m.rebuildBotFormFields()
}

func (m *OS) openBotEditForm(row botRow) {
	st := &m.bots
	f := &st.form
	*f = botForm{argLines: map[string]*textedit.Line{}, editingID: row.manifest.ID}
	f.nameLine.Set(row.manifest.Name)
	f.taskLine.Set(row.manifest.Task)
	f.agentCurrent = row.manifest.Agent
	f.cwdLine.Set(row.manifest.Cwd)
	man := row.manifest
	if len(man.Triggers) == 1 && man.Triggers[0].Kind != bots.TriggerEvent {
		tr := man.Triggers[0]
		f.picker = newSchedulePicker(&tr, time.Now())
		f.pickerOK = true
	} else {
		f.picker = newSchedulePicker(nil, time.Now())
		f.origTriggers = bots.FormatTriggers(man.Triggers)
	}
	st.mode = botModeForm
	st.err = ""
	m.rebuildBotFormFields()
	for i := range f.fields {
		switch f.fields[i].key {
		case "runtime":
			f.fields[i].choice = indexOf(f.fields[i].options, man.RuntimeMode)
		case "isolation":
			f.fields[i].choice = indexOf(f.fields[i].options, orDefault(man.Isolation, bots.IsolationShared))
		}
	}
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return 0
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func (m *OS) botAgentOptions() []string {
	seen := map[string]int{}
	for _, e := range m.agentEntries(m.BuildSessionTree().Sessions) {
		if e.Harness == "" {
			continue
		}
		seen[e.Harness]++
	}
	type agentInfo struct {
		id   string
		cmd  string
		seen int
	}
	var agents []agentInfo
	byID := map[string]int{}
	add := func(id, cmd string, n int) {
		if i, ok := byID[id]; ok {
			agents[i].seen = n
			if cmd != "" {
				agents[i].cmd = cmd
			}
			return
		}
		byID[id] = len(agents)
		agents = append(agents, agentInfo{id: id, cmd: cmd, seen: n})
	}
	for id, n := range seen {
		add(id, id, n)
	}
	var installed []agentInfo
	if reg, _ := harness.Load(harness.UserDir()); reg != nil {
		for _, id := range reg.IDs() {
			mf := reg.Lookup(id)
			cmd := mf.Command()
			if _, err := exec.LookPath(cmd); err != nil {
				continue
			}
			if _, ok := byID[id]; ok {
				agents[byID[id]].cmd = cmd
			} else {
				installed = append(installed, agentInfo{id: id, cmd: cmd})
			}
		}
	}
	slices.SortStableFunc(agents, func(a, b agentInfo) int {
		if a.seen != b.seen {
			return b.seen - a.seen
		}
		return strings.Compare(a.id, b.id)
	})
	agents = append(agents, installed...)
	var opts []string
	for _, a := range agents {
		for _, s := range []string{a.id, a.cmd} {
			if s == "" || slices.Contains(opts, s) {
				continue
			}
			opts = append(opts, s)
		}
	}
	if len(opts) == 0 {
		return []string{"claude"}
	}
	return opts
}

func (m *OS) rebuildBotFormFields() {
	f := &m.bots.form
	oldAgent := ""
	for _, of := range f.fields {
		if of.key == "agent" && of.kind == botFieldEnum && of.choice >= 0 && of.choice < len(of.options) {
			oldAgent = of.options[of.choice]
		}
	}
	agentOpts := m.botAgentOptions()
	agentChoice := 0
	if f.editing() {
		if f.agentCurrent != "" && !slices.Contains(agentOpts, f.agentCurrent) {
			agentOpts = append([]string{f.agentCurrent}, agentOpts...)
		}
		agentChoice = indexOf(agentOpts, f.agentCurrent)
		if f.agentTouched && oldAgent != "" && slices.Contains(agentOpts, oldAgent) {
			agentChoice = indexOf(agentOpts, oldAgent)
		}
	} else if oldAgent != "" && slices.Contains(agentOpts, oldAgent) {
		agentChoice = indexOf(agentOpts, oldAgent)
	}
	fields := []botField{}
	if !f.editing() {
		opts := []string{"Blank"}
		for _, tpl := range m.bots.templates {
			opts = append(opts, tpl.ID)
		}
		fields = append(fields, botField{label: "Template", key: "template", kind: botFieldEnum, options: opts, choice: f.templateIx})
		if f.templateIx == 0 {
			fields = append(fields, botField{label: "Task", key: "task", kind: botFieldText, line: &f.taskLine})
		}
		if f.templateIx > 0 && f.templateIx-1 < len(m.bots.templates) {
			tpl := m.bots.templates[f.templateIx-1]
			for _, arg := range tpl.Args {
				line, ok := f.argLines[arg.Name]
				if !ok {
					line = &textedit.Line{}
					if arg.Default != "" {
						line.Set(arg.Default)
					}
					f.argLines[arg.Name] = line
				}
				fields = append(fields, botField{label: "Arg " + arg.Name, key: "arg:" + arg.Name, kind: botFieldText, line: line})
			}
		}
		fields = append(fields, botField{label: "ID", key: "id", kind: botFieldText, line: &f.idLine})
	}
	fields = append(fields, botField{label: "Name", key: "name", kind: botFieldText, line: &f.nameLine})
	if f.editing() {
		fields = append(fields, botField{label: "Task", key: "task", kind: botFieldText, line: &f.taskLine})
	}
	fields = append(fields,
		botField{label: "Runtime", key: "runtime", kind: botFieldEnum, options: bots.RuntimeModes, choice: 0},
		botField{label: "Agent", key: "agent", kind: botFieldEnum, options: agentOpts, choice: agentChoice},
		botField{label: "Isolation", key: "isolation", kind: botFieldEnum, options: bots.IsolationModes, choice: 0},
		botField{label: "Cwd", key: "cwd", kind: botFieldText, line: &f.cwdLine},
	)
	schedChoice := 0
	if f.picker != nil {
		schedChoice = f.picker.mode
	}
	fields = append(fields, botField{label: "Schedule", key: "schedule", kind: botFieldEnum, options: scheduleModeNames, choice: schedChoice})
	if f.picker != nil {
		p := f.picker
		switch p.mode {
		case scheduleInterval:
			fields = append(fields,
				botField{label: "Every", key: "schedEvery", kind: botFieldEnum, options: p.chips, choice: p.chipIx},
				botField{label: "Custom every", key: "schedCustom", kind: botFieldText, line: &p.custom},
			)
		case scheduleCron:
			fields = append(fields,
				botField{label: "Days", key: "schedDays", kind: botFieldWeekdays},
				botField{label: "Time", key: "schedTime", kind: botFieldTime},
			)
			if p.rawCustom {
				fields = append(fields, botField{label: "Cron", key: "schedRaw", kind: botFieldText, line: &p.raw})
			}
		case scheduleOnce:
			fields = append(fields,
				botField{label: "Date", key: "schedDate", kind: botFieldCalendar},
				botField{label: "Time", key: "schedTime", kind: botFieldTime},
			)
		}
	}
	old := map[string]int{}
	for _, of := range f.fields {
		old[of.key] = of.choice
	}
	for i := range fields {
		if fields[i].key == "agent" || fields[i].key == "schedule" || fields[i].key == "schedEvery" {
			continue
		}
		if c, ok := old[fields[i].key]; ok && fields[i].kind == botFieldEnum {
			fields[i].choice = c
		}
	}
	f.fields = fields
	if f.cursor >= len(fields) {
		f.cursor = max(len(fields)-1, 0)
	}
}

func (m *OS) botFormKey(msg tea.KeyPressMsg) tea.Cmd {
	st := &m.bots
	f := &st.form
	key := msg.String()
	switch key {
	case "esc":
		st.mode = botModeList
		st.err = ""
		return nil
	case "ctrl+s":
		m.submitBotForm()
		return nil
	}
	if len(f.fields) == 0 {
		return nil
	}
	field := &f.fields[f.cursor]
	if key != "tab" && f.picker != nil {
		wasRaw := f.picker.rawCustom
		handled := false
		if field.kind == botFieldCalendar {
			handled = f.picker.calendarKey(key)
		} else if field.kind == botFieldTime {
			handled = f.picker.timeStepperKey(key)
		}
		if handled {
			if wasRaw && !f.picker.rawCustom {
				idx := f.cursor
				m.rebuildBotFormFields()
				f.cursor = min(idx, max(len(f.fields)-1, 0))
			}
			return nil
		}
	}
	switch key {
	case "tab":
		f.cursor = (f.cursor + 1) % len(f.fields)
		return nil
	case "down":
		f.cursor = min(f.cursor+1, len(f.fields)-1)
		return nil
	case "up":
		f.cursor = max(f.cursor-1, 0)
		return nil
	case "j":
		if field.kind != botFieldText {
			f.cursor = min(f.cursor+1, len(f.fields)-1)
			return nil
		}
	case "k":
		if field.kind != botFieldText {
			f.cursor = max(f.cursor-1, 0)
			return nil
		}
	case "enter":
		if field.kind == botFieldWeekdays {
			if f.picker != nil {
				wasRaw := f.picker.rawCustom
				f.picker.wdToggle()
				if wasRaw && !f.picker.rawCustom {
					idx := f.cursor
					m.rebuildBotFormFields()
					f.cursor = min(idx, max(len(f.fields)-1, 0))
				}
			}
			return nil
		}
		if f.cursor == len(f.fields)-1 {
			m.submitBotForm()
			return nil
		}
		f.cursor++
		return nil
	}
	switch field.kind {
	case botFieldEnum:
		switch key {
		case "h", "left":
			field.choice = (field.choice + len(field.options) - 1) % len(field.options)
			m.botFormEnumChanged(field)
		case "l", "right", " ", "space":
			field.choice = (field.choice + 1) % len(field.options)
			m.botFormEnumChanged(field)
		}
	case botFieldWeekdays:
		if f.picker != nil {
			switch key {
			case "h", "left":
				f.picker.wdMove(-1)
			case "l", "right":
				f.picker.wdMove(1)
			case " ", "space":
				wasRaw := f.picker.rawCustom
				f.picker.wdToggle()
				if wasRaw && !f.picker.rawCustom {
					idx := f.cursor
					m.rebuildBotFormFields()
					f.cursor = min(idx, max(len(f.fields)-1, 0))
				}
			}
		}
	case botFieldText:
		if field.line != nil {
			field.line.Edit(key, msg.Text, textedit.LineOpts{})
		}
	}
	return nil
}

func (m *OS) botFormEnumChanged(field *botField) {
	f := &m.bots.form
	switch field.key {
	case "template":
		f.templateIx = field.choice
		if field.choice > 0 && field.choice-1 < len(m.bots.templates) {
			tpl := m.bots.templates[field.choice-1]
			if tpl.DefaultRuntimeMode != "" {
				for i := range f.fields {
					if f.fields[i].key == "runtime" {
						f.fields[i].choice = indexOf(f.fields[i].options, tpl.DefaultRuntimeMode)
					}
				}
			}
		}
		m.rebuildBotFormFields()
	case "agent":
		f.agentTouched = true
	case "schedule":
		if f.picker != nil {
			f.picker.setMode(field.choice)
			f.pickerOK = true
		}
		m.rebuildBotFormFields()
	case "schedEvery":
		if f.picker != nil {
			f.picker.chipIx = field.choice
		}
	}
}

func (m *OS) submitBotForm() {
	st := &m.bots
	f := &st.form
	byKey := map[string]*botField{}
	for i := range f.fields {
		byKey[f.fields[i].key] = &f.fields[i]
	}
	text := func(key string) string {
		if fld := byKey[key]; fld != nil && fld.line != nil {
			return strings.TrimSpace(fld.line.String())
		}
		return ""
	}
	enum := func(key, def string) string {
		if fld := byKey[key]; fld != nil && len(fld.options) > 0 {
			return fld.options[fld.choice]
		}
		return def
	}
	tr := bots.Trigger{Kind: bots.TriggerManual}
	if f.picker != nil {
		var err error
		tr, err = f.picker.Result()
		if err != nil {
			st.err = err.Error()
			return
		}
	}

	if f.editing() {
		params := map[string]any{"id": f.editingID}
		if v := text("name"); v != "" {
			params["name"] = v
		}
		if fld := byKey["runtime"]; fld != nil {
			params["runtime_mode"] = fld.options[fld.choice]
		}
		params["task"] = text("task")
		if fld := byKey["agent"]; fld != nil && len(fld.options) > 0 && f.agentTouched {
			params["agent"] = fld.options[fld.choice]
		}
		if fld := byKey["isolation"]; fld != nil {
			params["isolation"] = fld.options[fld.choice]
		}
		if v := text("cwd"); v != "" {
			params["cwd"] = v
		}
		if f.pickerOK {
			params["triggers"] = []bots.Trigger{tr}
		}
		if _, err := m.botVerbCall("update-bot", params); err != nil {
			st.err = err.Error()
			return
		}
	} else {
		id := text("id")
		if id == "" {
			st.err = "id is required"
			return
		}
		params := map[string]any{"id": id}
		if f.templateIx > 0 && f.templateIx-1 < len(m.bots.templates) {
			params["template"] = m.bots.templates[f.templateIx-1].ID
			args := map[string]any{}
			for name, line := range f.argLines {
				if v := strings.TrimSpace(line.String()); v != "" {
					args[name] = v
				}
			}
			if len(args) > 0 {
				params["args"] = args
			}
		}
		if v := text("name"); v != "" {
			params["name"] = v
		}
		params["runtime_mode"] = enum("runtime", bots.RuntimeTUI)
		if f.templateIx == 0 {
			if v := text("task"); v != "" {
				params["task"] = v
			}
		}
		params["agent"] = enum("agent", "claude")
		params["isolation"] = enum("isolation", bots.IsolationShared)
		if v := text("cwd"); v != "" {
			params["cwd"] = v
		}
		params["triggers"] = []bots.Trigger{tr}
		if _, err := m.botVerbCall("create-bot", params); err != nil {
			st.err = err.Error()
			return
		}
	}
	st.err = ""
	st.mode = botModeList
	m.fetchBots()
}

func botFieldValue(field botField, f *botForm) string {
	switch field.kind {
	case botFieldEnum:
		if field.key == "schedule" && !f.pickerOK && f.origTriggers != "" {
			return f.origTriggers
		}
		if field.choice >= 0 && field.choice < len(field.options) {
			return field.options[field.choice]
		}
		return ""
	case botFieldWeekdays:
		if f.picker == nil {
			return ""
		}
		return f.picker.weekdaySummary()
	case botFieldCalendar:
		if f.picker == nil {
			return ""
		}
		return f.picker.dateText()
	case botFieldTime:
		if f.picker == nil {
			return ""
		}
		return f.picker.timeText()
	default:
		if field.line != nil {
			return field.line.String()
		}
		return ""
	}
}
