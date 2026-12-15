package session

import (
	"encoding/json"
	"slices"

	"github.com/Gaurav-Gosain/tuios/internal/bots"
)

type botListRow struct {
	bots.BotRecord
	Running   int   `json:"running"`
	NextRunAt int64 `json:"next_run_at"`
}

func botVerbs() map[string]verbEntry {
	idParam := verbParam{Name: "id", Type: "string", Required: true}
	humanNonceParam := verbParam{Name: "human_nonce", Type: "string"}
	botRow := []verbParam{{Name: "bot", Type: "object"}}
	runtimeParam := verbParam{Name: "runtime_mode", Type: "string", Accepted: bots.RuntimeModes}
	isolationParam := verbParam{Name: "isolation", Type: "string", Accepted: bots.IsolationModes}
	overlapParam := verbParam{Name: "overlap", Type: "string", Accepted: bots.OverlapPolicies}
	keepPaneParam := verbParam{Name: "keep_pane", Type: "string", Accepted: bots.KeepPanePolicies}
	createParams := []verbParam{
		idParam,
		{Name: "name", Type: "string"},
		{Name: "description", Type: "string"},
		{Name: "template", Type: "string"},
		{Name: "args", Type: "object"},
		runtimeParam,
		{Name: "agent", Type: "string"},
		{Name: "preset", Type: "string"},
		{Name: "model", Type: "string"},
		{Name: "effort", Type: "string"},
		{Name: "permission_mode", Type: "string"},
		{Name: "cwd", Type: "string"},
		{Name: "session", Type: "string"},
		isolationParam,
		{Name: "base_branch", Type: "string"},
		{Name: "grants", Type: "[]string"},
		{Name: "enabled", Type: "bool"},
		{Name: "schedule", Type: "string"},
		{Name: "triggers", Type: "[]object"},
		{Name: "task", Type: "string"},
		{Name: "env", Type: "object"},
		overlapParam,
		{Name: "timeout", Type: "string"},
		keepPaneParam,
		{Name: "quiet_hours", Type: "string"},
		{Name: "max_concurrent", Type: "int"},
		{Name: "max_consecutive_failures", Type: "int"},
		{Name: "soul", Type: "string"},
		{Name: "memory", Type: "string"},
		humanNonceParam,
	}
	updateParams := []verbParam{
		idParam,
		{Name: "name", Type: "string"},
		{Name: "description", Type: "string"},
		runtimeParam,
		{Name: "agent", Type: "string"},
		{Name: "preset", Type: "string"},
		{Name: "model", Type: "string"},
		{Name: "effort", Type: "string"},
		{Name: "permission_mode", Type: "string"},
		{Name: "cwd", Type: "string"},
		{Name: "session", Type: "string"},
		isolationParam,
		{Name: "base_branch", Type: "string"},
		{Name: "grants", Type: "[]string"},
		{Name: "enabled", Type: "bool"},
		{Name: "schedule", Type: "string"},
		{Name: "triggers", Type: "[]object"},
		{Name: "task", Type: "string"},
		{Name: "env", Type: "object"},
		overlapParam,
		{Name: "timeout", Type: "string"},
		keepPaneParam,
		{Name: "quiet_hours", Type: "string"},
		{Name: "max_concurrent", Type: "int"},
		{Name: "max_consecutive_failures", Type: "int"},
		{Name: "soul", Type: "string"},
		{Name: "memory", Type: "string"},
		humanNonceParam,
	}
	return map[string]verbEntry{
		"list-bots": {
			scope: scopeRead, link: needList,
			returns: []verbParam{{Name: "bots", Type: "[]object"}, {Name: "total", Type: "int"}},
			handler: (*Daemon).verbListBots,
		},
		"get-bot": {
			scope: scopeRead, link: needList,
			params:  []verbParam{idParam},
			returns: []verbParam{{Name: "bot", Type: "object"}, {Name: "soul", Type: "string"}, {Name: "memory", Type: "string"}},
			handler: (*Daemon).verbGetBot,
		},
		"list-bot-templates": {
			scope: scopeRead, link: needList,
			params:  []verbParam{{Name: "category", Type: "string"}},
			returns: []verbParam{{Name: "templates", Type: "[]object"}, {Name: "total", Type: "int"}},
			handler: (*Daemon).verbListBotTemplates,
		},
		"create-bot": {
			scope: scopeDeny, link: needWrite,
			params:  createParams,
			returns: botRow,
			handler: (*Daemon).verbCreateBot,
		},
		"update-bot": {
			scope: scopeDeny, link: needWrite,
			params:  updateParams,
			returns: botRow,
			handler: (*Daemon).verbUpdateBot,
		},
		"delete-bot": {
			scope: scopeDeny, link: needWrite,
			params: []verbParam{idParam, humanNonceParam},
			returns: []verbParam{
				{Name: "id", Type: "string"},
				{Name: "deleted", Type: "bool"},
			},
			handler: (*Daemon).verbDeleteBot,
		},
		"enable-bot": {
			scope: scopeDeny, link: needWrite,
			params:  []verbParam{idParam, humanNonceParam},
			returns: botRow,
			handler: (*Daemon).verbEnableBot,
		},
		"disable-bot": {
			scope: scopeDeny, link: needWrite,
			params:  []verbParam{idParam, humanNonceParam},
			returns: botRow,
			handler: (*Daemon).verbDisableBot,
		},
		"run-bot": {
			scope: scopeLaunch, link: needOpen,
			params: []verbParam{
				idParam,
				{Name: "prompt", Type: "string"},
				{Name: "cwd", Type: "string"},
				humanNonceParam,
			},
			returns: []verbParam{
				{Name: "run_id", Type: "string"},
				{Name: "bot_id", Type: "string"},
				{Name: "session", Type: "string"},
				{Name: "window_id", Type: "string"},
				{Name: "status", Type: "string", Accepted: []string{"running", "skipped", "queued"}},
			},
			handler: (*Daemon).verbRunBot,
		},
		"stop-bot-run": {
			scope: scopeLaunch, link: needOpen,
			params: []verbParam{
				idParam,
				{Name: "run_id", Type: "string"},
				humanNonceParam,
			},
			returns: []verbParam{
				{Name: "bot_id", Type: "string"},
				{Name: "run_id", Type: "string"},
				{Name: "stopped", Type: "bool"},
			},
			handler: (*Daemon).verbStopBotRun,
		},
		"list-bot-runs": {
			scope: scopeRead, link: needList,
			params: []verbParam{
				idParam,
				{Name: "limit", Type: "int", Default: "20"},
			},
			returns: []verbParam{{Name: "runs", Type: "[]object"}, {Name: "total", Type: "int"}},
			handler: (*Daemon).verbListBotRuns,
		},
	}
}

func (d *Daemon) botManagerOrError() (*botManager, *verbError) {
	if d.bots == nil {
		return nil, newVerbError(ErrVerbInternal, "bots are not configured for this daemon (no config path)")
	}
	return d.bots, nil
}

func (d *Daemon) checkBotHumanNonce(nonce string, cs *connState) *verbError {
	if nonce != "" && !d.humanNonceHeld(nonce, cs) {
		return hintedVerbError(ErrVerbNotHuman, "human_nonce is not held by a client attached right now", &VerbHint{
			Param:  "human_nonce",
			Detail: "Nothing was changed. Only a client attached right now can send its nonce, by passing the nonce its attach reply carried. An agent never can.",
		})
	}
	return nil
}

func (m *botManager) botRow(rec bots.BotRecord) botListRow {
	return botListRow{BotRecord: rec, Running: m.runningCount(rec.Manifest.ID), NextRunAt: rec.State.NextRunAt}
}

func botInvalid(msg string) *verbError {
	return newVerbError(ErrVerbInvalidParams, msg)
}

func (d *Daemon) verbListBots(cs *connState, params json.RawMessage) (any, *verbError) {
	m, verr := d.botManagerOrError()
	if verr != nil {
		return nil, verr
	}
	recs, err := m.store.List()
	if err != nil {
		return nil, botInvalid(err.Error())
	}
	rows := make([]botListRow, 0, len(recs))
	for _, rec := range recs {
		rows = append(rows, m.botRow(rec))
	}
	if rows == nil {
		rows = []botListRow{}
	}
	return map[string]any{"bots": rows, "total": len(rows)}, nil
}

func (d *Daemon) verbGetBot(cs *connState, params json.RawMessage) (any, *verbError) {
	m, verr := d.botManagerOrError()
	if verr != nil {
		return nil, verr
	}
	var p struct {
		ID string `json:"id"`
	}
	if verr := decodeParams(params, &p); verr != nil {
		return nil, verr
	}
	if p.ID == "" {
		return nil, invalidParam("id", "id is required")
	}
	rec, err := m.store.Get(p.ID)
	if err != nil {
		return nil, invalidParam("id", err.Error())
	}
	soul, memory, _ := m.store.ReadFiles(p.ID)
	return map[string]any{"bot": m.botRow(*rec), "soul": soul, "memory": memory}, nil
}

func (d *Daemon) verbListBotTemplates(cs *connState, params json.RawMessage) (any, *verbError) {
	var p struct {
		Category string `json:"category"`
	}
	if verr := decodeParams(params, &p); verr != nil {
		return nil, verr
	}
	list, err := bots.CatalogTemplates()
	if err != nil {
		return nil, botInvalid(err.Error())
	}
	out := make([]bots.Template, 0, len(list))
	for _, tpl := range list {
		if p.Category == "" || tpl.Category == p.Category {
			out = append(out, tpl)
		}
	}
	return map[string]any{"templates": out, "total": len(out)}, nil
}

type botWriteParams struct {
	ID                     string            `json:"id"`
	Name                   string            `json:"name"`
	Description            string            `json:"description"`
	Template               string            `json:"template"`
	Args                   map[string]string `json:"args"`
	RuntimeMode            string            `json:"runtime_mode"`
	Agent                  string            `json:"agent"`
	Preset                 string            `json:"preset"`
	Model                  string            `json:"model"`
	Effort                 string            `json:"effort"`
	PermissionMode         string            `json:"permission_mode"`
	Cwd                    string            `json:"cwd"`
	Session                string            `json:"session"`
	Isolation              string            `json:"isolation"`
	BaseBranch             string            `json:"base_branch"`
	Grants                 []string          `json:"grants"`
	Enabled                *bool             `json:"enabled"`
	Schedule               string            `json:"schedule"`
	Triggers               []bots.Trigger    `json:"triggers"`
	Task                   string            `json:"task"`
	Env                    map[string]string `json:"env"`
	Overlap                string            `json:"overlap"`
	Timeout                string            `json:"timeout"`
	KeepPane               string            `json:"keep_pane"`
	QuietHours             string            `json:"quiet_hours"`
	MaxConcurrent          int               `json:"max_concurrent"`
	MaxConsecutiveFailures int               `json:"max_consecutive_failures"`
	Soul                   string            `json:"soul"`
	Memory                 string            `json:"memory"`
	HumanNonce             string            `json:"human_nonce"`
}

func applyBotExtraFields(man *bots.BotManifest, p botWriteParams) {
	if p.PermissionMode != "" {
		man.PermissionMode = p.PermissionMode
	}
	if p.Env != nil {
		man.Env = p.Env
	}
	if p.Overlap != "" {
		man.Overlap = p.Overlap
	}
	if p.Timeout != "" {
		man.Timeout = p.Timeout
	}
	if p.KeepPane != "" {
		man.KeepPane = p.KeepPane
	}
	if p.QuietHours != "" {
		man.QuietHours = p.QuietHours
	}
	if p.MaxConcurrent > 0 {
		man.MaxConcurrent = p.MaxConcurrent
	}
	if p.MaxConsecutiveFailures > 0 {
		man.MaxConsecutiveFailures = p.MaxConsecutiveFailures
	}
	if p.Task != "" {
		man.SetTask(p.Task)
	}
}

func botTriggers(p botWriteParams) ([]bots.Trigger, *verbError) {
	if len(p.Triggers) > 0 {
		return p.Triggers, nil
	}
	if p.Schedule != "" {
		tr, err := bots.ParseScheduleSpec(p.Schedule)
		if err != nil {
			return nil, invalidParam("schedule", err.Error())
		}
		return []bots.Trigger{tr}, nil
	}
	return nil, nil
}

func (d *Daemon) verbCreateBot(cs *connState, params json.RawMessage) (any, *verbError) {
	m, verr := d.botManagerOrError()
	if verr != nil {
		return nil, verr
	}
	var p botWriteParams
	if verr := decodeParams(params, &p); verr != nil {
		return nil, verr
	}
	if verr := d.checkBotHumanNonce(p.HumanNonce, cs); verr != nil {
		return nil, verr
	}
	if p.ID == "" {
		return nil, invalidParam("id", "id is required")
	}
	triggers, verr := botTriggers(p)
	if verr != nil {
		return nil, verr
	}
	var man *bots.BotManifest
	var soul, memory string
	if p.Template != "" {
		tpl, err := bots.LookupTemplate(p.Template)
		if err != nil {
			return nil, invalidParam("template", err.Error())
		}
		mm, s, mem, err := tpl.Instantiate(bots.InstantiationOptions{
			ID: p.ID, Name: p.Name, Description: p.Description, RuntimeMode: p.RuntimeMode,
			Agent: p.Agent, Preset: p.Preset, Model: p.Model, Effort: p.Effort,
			Cwd: p.Cwd, Session: p.Session, Isolation: p.Isolation, BaseBranch: p.BaseBranch,
			Grants: p.Grants, Enabled: p.Enabled, Triggers: triggers, Args: p.Args,
		})
		if err != nil {
			return nil, botInvalid(err.Error())
		}
		man, soul, memory = mm, s, mem
	} else {
		enabled := true
		if p.Enabled != nil {
			enabled = *p.Enabled
		}
		man = &bots.BotManifest{
			ID: p.ID, Name: p.Name, Description: p.Description, Enabled: enabled,
			RuntimeMode: p.RuntimeMode, Agent: p.Agent, Preset: p.Preset, Model: p.Model,
			Effort: p.Effort, PermissionMode: p.PermissionMode,
			Env: p.Env, Grants: p.Grants, Cwd: p.Cwd, Session: p.Session,
			Isolation: p.Isolation, BaseBranch: p.BaseBranch, Overlap: p.Overlap,
			MaxConcurrent: p.MaxConcurrent, QuietHours: p.QuietHours, Timeout: p.Timeout,
			KeepPane: p.KeepPane, MaxConsecutiveFailures: p.MaxConsecutiveFailures,
			Task: p.Task, Triggers: triggers,
		}
	}
	applyBotExtraFields(man, p)
	if p.Soul != "" {
		soul = p.Soul
	}
	if p.Memory != "" {
		memory = p.Memory
	}
	man.NormalizeDefaults()
	if err := man.Validate(); err != nil {
		return nil, botInvalid(err.Error())
	}
	rec, err := m.store.Create(man, soul, memory)
	if err != nil {
		return nil, botInvalid(err.Error())
	}
	m.Reload()
	m.publishBotChanged(p.ID, "created")
	return map[string]any{"bot": m.botRow(*rec)}, nil
}

func (d *Daemon) verbUpdateBot(cs *connState, params json.RawMessage) (any, *verbError) {
	m, verr := d.botManagerOrError()
	if verr != nil {
		return nil, verr
	}
	var raw map[string]json.RawMessage
	if verr := decodeParams(params, &raw); verr != nil {
		return nil, verr
	}
	var p botWriteParams
	if verr := decodeParams(params, &p); verr != nil {
		return nil, verr
	}
	if verr := d.checkBotHumanNonce(p.HumanNonce, cs); verr != nil {
		return nil, verr
	}
	if p.ID == "" {
		return nil, invalidParam("id", "id is required")
	}
	rec, err := m.store.Get(p.ID)
	if err != nil {
		return nil, invalidParam("id", err.Error())
	}
	man := rec.Manifest
	present := func(name string) bool { _, ok := raw[name]; return ok }
	if present("name") {
		man.Name = p.Name
	}
	if present("description") {
		man.Description = p.Description
	}
	if present("runtime_mode") {
		man.RuntimeMode = p.RuntimeMode
	}
	if present("agent") {
		man.Agent = p.Agent
	}
	if present("preset") {
		man.Preset = p.Preset
	}
	if present("model") {
		man.Model = p.Model
	}
	if present("effort") {
		man.Effort = p.Effort
	}
	if present("permission_mode") {
		man.PermissionMode = p.PermissionMode
	}
	if present("cwd") {
		man.Cwd = p.Cwd
	}
	if present("session") {
		man.Session = p.Session
	}
	if present("isolation") {
		man.Isolation = p.Isolation
	}
	if present("base_branch") {
		man.BaseBranch = p.BaseBranch
	}
	if present("grants") {
		man.Grants = p.Grants
	}
	if present("enabled") && p.Enabled != nil {
		man.Enabled = *p.Enabled
	}
	if present("task") {
		man.SetTask(p.Task)
	}
	if present("env") {
		man.Env = p.Env
	}
	if present("overlap") {
		man.Overlap = p.Overlap
	}
	if present("timeout") {
		man.Timeout = p.Timeout
	}
	if present("keep_pane") {
		man.KeepPane = p.KeepPane
	}
	if present("quiet_hours") {
		man.QuietHours = p.QuietHours
	}
	if present("max_concurrent") {
		man.MaxConcurrent = p.MaxConcurrent
	}
	if present("max_consecutive_failures") {
		man.MaxConsecutiveFailures = p.MaxConsecutiveFailures
	}
	if present("triggers") || present("schedule") {
		triggers, verr := botTriggers(p)
		if verr != nil {
			return nil, verr
		}
		man.Triggers = triggers
	}
	var soulPtr, memoryPtr *string
	if present("soul") {
		soulPtr = &p.Soul
	}
	if present("memory") {
		memoryPtr = &p.Memory
	}
	man.NormalizeDefaults()
	if err := man.Validate(); err != nil {
		return nil, botInvalid(err.Error())
	}
	saved, err := m.store.Save(&man, soulPtr, memoryPtr)
	if err != nil {
		return nil, botInvalid(err.Error())
	}
	m.Reload()
	m.publishBotChanged(p.ID, "updated")
	return map[string]any{"bot": m.botRow(*saved)}, nil
}

func (d *Daemon) verbDeleteBot(cs *connState, params json.RawMessage) (any, *verbError) {
	m, verr := d.botManagerOrError()
	if verr != nil {
		return nil, verr
	}
	var p struct {
		ID         string `json:"id"`
		HumanNonce string `json:"human_nonce"`
	}
	if verr := decodeParams(params, &p); verr != nil {
		return nil, verr
	}
	if verr := d.checkBotHumanNonce(p.HumanNonce, cs); verr != nil {
		return nil, verr
	}
	if p.ID == "" {
		return nil, invalidParam("id", "id is required")
	}
	for range 1000 {
		if err := m.StopRun(p.ID, ""); err != nil {
			break
		}
	}
	m.mu.Lock()
	m.pending = slices.DeleteFunc(m.pending, func(r botRunRequest) bool { return r.botID == p.ID })
	m.mu.Unlock()
	if err := m.store.Delete(p.ID); err != nil {
		return nil, botInvalid(err.Error())
	}
	m.Reload()
	m.publishBotChanged(p.ID, "deleted")
	return map[string]any{"id": p.ID, "deleted": true}, nil
}

func (d *Daemon) verbSetBotEnabled(cs *connState, params json.RawMessage, enabled bool) (any, *verbError) {
	m, verr := d.botManagerOrError()
	if verr != nil {
		return nil, verr
	}
	var p struct {
		ID         string `json:"id"`
		HumanNonce string `json:"human_nonce"`
	}
	if verr := decodeParams(params, &p); verr != nil {
		return nil, verr
	}
	if verr := d.checkBotHumanNonce(p.HumanNonce, cs); verr != nil {
		return nil, verr
	}
	if p.ID == "" {
		return nil, invalidParam("id", "id is required")
	}
	rec, err := m.store.Get(p.ID)
	if err != nil {
		return nil, invalidParam("id", err.Error())
	}
	man := rec.Manifest
	man.Enabled = enabled
	if _, err := m.store.Save(&man, nil, nil); err != nil {
		return nil, botInvalid(err.Error())
	}
	if enabled {
		st := rec.State
		st.AutoPaused = false
		st.AutoPauseReason = ""
		_ = m.store.WriteState(p.ID, st)
	}
	m.Reload()
	status := "disabled"
	if enabled {
		status = "enabled"
	}
	m.publishBotChanged(p.ID, status)
	saved, err := m.store.Get(p.ID)
	if err != nil {
		return nil, botInvalid(err.Error())
	}
	return map[string]any{"bot": m.botRow(*saved)}, nil
}

func (d *Daemon) verbEnableBot(cs *connState, params json.RawMessage) (any, *verbError) {
	return d.verbSetBotEnabled(cs, params, true)
}

func (d *Daemon) verbDisableBot(cs *connState, params json.RawMessage) (any, *verbError) {
	return d.verbSetBotEnabled(cs, params, false)
}

func (d *Daemon) verbRunBot(cs *connState, params json.RawMessage) (any, *verbError) {
	m, verr := d.botManagerOrError()
	if verr != nil {
		return nil, verr
	}
	var p struct {
		ID         string `json:"id"`
		Prompt     string `json:"prompt"`
		Cwd        string `json:"cwd"`
		HumanNonce string `json:"human_nonce"`
	}
	if verr := decodeParams(params, &p); verr != nil {
		return nil, verr
	}
	if verr := d.checkBotHumanNonce(p.HumanNonce, cs); verr != nil {
		return nil, verr
	}
	if p.ID == "" {
		return nil, invalidParam("id", "id is required")
	}
	st, verr := m.startRun(botRunRequest{botID: p.ID, trigger: bots.TriggerManual, promptOverride: p.Prompt, cwdOverride: p.Cwd})
	if verr != nil {
		return nil, verr
	}
	return st, nil
}

func (d *Daemon) verbStopBotRun(cs *connState, params json.RawMessage) (any, *verbError) {
	m, verr := d.botManagerOrError()
	if verr != nil {
		return nil, verr
	}
	var p struct {
		ID         string `json:"id"`
		RunID      string `json:"run_id"`
		HumanNonce string `json:"human_nonce"`
	}
	if verr := decodeParams(params, &p); verr != nil {
		return nil, verr
	}
	if verr := d.checkBotHumanNonce(p.HumanNonce, cs); verr != nil {
		return nil, verr
	}
	if p.ID == "" {
		return nil, invalidParam("id", "id is required")
	}
	m.mu.Lock()
	runID := p.RunID
	if runID == "" {
		var latest int64 = -1
		for _, r := range m.runs {
			if r.rec.BotID == p.ID && r.rec.StartedAt >= latest {
				latest = r.rec.StartedAt
				runID = r.rec.RunID
			}
		}
	}
	m.mu.Unlock()
	if err := m.StopRun(p.ID, p.RunID); err != nil {
		return nil, botInvalid(err.Error())
	}
	return map[string]any{"bot_id": p.ID, "run_id": runID, "stopped": true}, nil
}

func (d *Daemon) verbListBotRuns(cs *connState, params json.RawMessage) (any, *verbError) {
	m, verr := d.botManagerOrError()
	if verr != nil {
		return nil, verr
	}
	var p struct {
		ID    string `json:"id"`
		Limit int    `json:"limit"`
	}
	if verr := decodeParams(params, &p); verr != nil {
		return nil, verr
	}
	if p.ID == "" {
		return nil, invalidParam("id", "id is required")
	}
	if _, err := m.store.Get(p.ID); err != nil {
		return nil, invalidParam("id", err.Error())
	}
	limit := p.Limit
	if limit <= 0 {
		limit = 20
	}
	runs, err := m.store.ListRuns(p.ID, limit)
	if err != nil {
		return nil, botInvalid(err.Error())
	}
	if runs == nil {
		runs = []bots.RunRecord{}
	}
	return map[string]any{"runs": runs, "total": len(runs)}, nil
}
