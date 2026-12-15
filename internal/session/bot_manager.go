package session

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Gaurav-Gosain/tuios/internal/agentproto"
	"github.com/Gaurav-Gosain/tuios/internal/bots"
	"github.com/Gaurav-Gosain/tuios/internal/errfmt"
	"github.com/Gaurav-Gosain/tuios/internal/hooks"
	"github.com/Gaurav-Gosain/tuios/internal/jsonx"
	"github.com/Gaurav-Gosain/tuios/internal/worktree"
)

type botManagerConfig struct {
	Enabled       bool
	MaxConcurrent int
	QuietHours    string
}

type botRunRequest struct {
	botID          string
	trigger        string
	promptOverride string
	cwdOverride    string
	runID          string
	worktreePath   string
	branch         string
	note           string
}

type botRunStart struct {
	RunID    string `json:"run_id"`
	BotID    string `json:"bot_id"`
	Session  string `json:"session"`
	WindowID string `json:"window_id"`
	Status   string `json:"status"`
}

type botRun struct {
	rec        bots.RunRecord
	manifest   bots.BotManifest
	timer      *time.Timer
	sawWorking bool
	done       bool
}

const (
	maxBufferedEventWindows    = 32
	maxBufferedEventsPerWindow = 32
)

type botManager struct {
	d     *Daemon
	store *bots.Store
	cfg   botManagerConfig

	mu            sync.Mutex
	runs          map[string]*botRun
	byWindow      map[string]string
	pending       []botRunRequest
	pendingEvents map[string][]streamEvent
	pendingOrder  []string
	started       bool

	wg       sync.WaitGroup
	done     chan struct{}
	stopOnce sync.Once
	sub      *eventSub
	now      func() time.Time

	startAgent func(d *Daemon, cs *connState, params json.RawMessage) (any, *verbError)
}

func newBotManager(d *Daemon, store *bots.Store, cfg botManagerConfig) *botManager {
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = 3
	}
	m := &botManager{
		d: d, store: store, cfg: cfg,
		runs: map[string]*botRun{}, byWindow: map[string]string{},
		pendingEvents: map[string][]streamEvent{},
		done:          make(chan struct{}), now: time.Now,
		startAgent: (*Daemon).verbStartAgent,
	}
	if d.attention != nil {
		d.attention.botOf = m.BotForWindow
	}
	return m
}

func (m *botManager) start() {
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.started = true
	m.mu.Unlock()
	m.sub = m.d.events.subscribe(eventFilter{}, 256)
	m.wg.Add(2)
	go func() { defer m.wg.Done(); m.schedulerLoop() }()
	go func() { defer m.wg.Done(); m.eventLoop() }()
}

func (m *botManager) stop() {
	m.stopOnce.Do(func() {
		close(m.done)
		if m.sub != nil {
			m.sub.close()
		}
		m.mu.Lock()
		runs := make([]*botRun, 0, len(m.runs))
		for _, r := range m.runs {
			runs = append(runs, r)
		}
		m.pending = nil
		m.mu.Unlock()
		for _, r := range runs {
			m.finish(r, bots.RunStatusStopped, "stopped by request")
		}
		m.wg.Wait()
	})
}

func (m *botManager) schedulerLoop() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-m.done:
			return
		case <-m.d.ctx.Done():
			return
		case <-t.C:
			m.tick()
		}
	}
}

func (m *botManager) eventLoop() {
	for {
		select {
		case <-m.done:
			return
		case <-m.d.ctx.Done():
			return
		case ev := <-m.sub.ch:
			m.handleEvent(ev)
		}
	}
}

func (m *botManager) tick() {
	if !m.cfg.Enabled {
		return
	}
	recs, err := m.store.List()
	if err != nil {
		return
	}
	now := m.now()
	for _, rec := range recs {
		man := rec.Manifest
		if !man.Enabled || rec.State.AutoPaused {
			continue
		}
		st := rec.State
		if st.NextRunAt == 0 {
			next := bots.ComputeNextRun(man, st, now)
			if next == 0 {
				continue
			}
			st.NextRunAt = next
			_ = m.store.WriteState(man.ID, st)
		}
		if st.NextRunAt > now.UnixNano() {
			continue
		}
		if m.isPending(man.ID) {
			continue
		}
		kind := scheduledKind(man)
		if kind == "" {
			continue
		}
		if _, verr := m.startRun(botRunRequest{botID: man.ID, trigger: kind}); verr != nil {
			log.Printf("[bots] scheduled run for %q: %v", man.ID, verr)
		}
	}
}

func scheduledKind(man bots.BotManifest) string {
	for _, tr := range man.Triggers {
		switch tr.Kind {
		case bots.TriggerInterval, bots.TriggerCron, bots.TriggerOnce:
			return tr.Kind
		}
	}
	return ""
}

func (m *botManager) Reload() {
	recs, err := m.store.List()
	if err != nil {
		return
	}
	now := m.now()
	for _, rec := range recs {
		st := rec.State
		st.NextRunAt = bots.ComputeNextRun(rec.Manifest, st, now)
		_ = m.store.WriteState(rec.Manifest.ID, st)
	}
}

func (m *botManager) BotForWindow(window string) (string, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	runID := m.byWindow[window]
	if runID == "" {
		return "", ""
	}
	if r := m.runs[runID]; r != nil {
		return r.rec.BotID, r.rec.RunID
	}
	return "", ""
}

func (m *botManager) activeForBot(botID string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, r := range m.runs {
		if r.rec.BotID == botID {
			n++
		}
	}
	return n
}

func (m *botManager) isPending(botID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.ContainsFunc(m.pending, func(r botRunRequest) bool { return r.botID == botID })
}

func (m *botManager) runningCount(botID string) int { return m.activeForBot(botID) }

func (m *botManager) newRunID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "run-" + hex.EncodeToString(b[:])
	}
	return "run-" + strconv.FormatInt(m.now().UnixNano(), 16)
}

func composeBotPrompt(soul, memory, task, botID, runID, trigger string, now time.Time) string {
	return soul + "\n\n---\n" + memory + "\n\n---\n" + task +
		"\n\n---\nRun context: bot " + botID + " run " + runID + " triggered by " + trigger +
		" at " + now.Format(time.RFC3339) + "."
}

func (m *botManager) launchParams(rec bots.BotRecord, req botRunRequest, runID string) (json.RawMessage, error) {
	man := rec.Manifest
	soul, memory, _ := m.store.ReadFiles(man.ID)
	task := man.Task
	if req.promptOverride != "" {
		task = req.promptOverride
	}
	now := m.now()
	prompt := composeBotPrompt(soul, memory, task, man.ID, runID, req.trigger, now)
	session := man.Session
	if session == "" {
		session = "bots"
	}
	cwd := man.Cwd
	if req.cwdOverride != "" {
		cwd = req.cwdOverride
	}
	if req.worktreePath != "" {
		cwd = req.worktreePath
	}
	env := maps.Clone(man.Env)
	if env == nil {
		env = map[string]string{}
	}
	params := map[string]any{
		"session":  session,
		"prompt":   prompt,
		"cwd":      cwd,
		"no_wait":  true,
		"name":     "bot-" + man.ID,
		"env":      env,
		"add_dirs": []string{m.store.BotDir(man.ID)},
	}
	if man.Agent != "" {
		params["agent"] = man.Agent
	}
	if man.Preset != "" {
		params["preset"] = man.Preset
	}
	if man.Model != "" {
		params["model"] = man.Model
	}
	if man.Effort != "" {
		params["effort"] = man.Effort
	}
	if man.PermissionMode != "" {
		params["permission_mode"] = man.PermissionMode
	}
	if len(man.Args) > 0 {
		params["args"] = man.Args
	}
	if len(man.Grants) > 0 {
		params["grants"] = man.Grants
	}
	switch man.RuntimeMode {
	case bots.RuntimeACP:
		params["protocol"] = agentproto.ProtocolACP
	case bots.RuntimeCodex:
		params["protocol"] = agentproto.ProtocolCodex
	}
	return jsonx.Marshal(params)
}

func (m *botManager) startRun(req botRunRequest) (botRunStart, *verbError) {
	if !m.cfg.Enabled {
		return botRunStart{}, newVerbError(ErrVerbForbidden, "bots are disabled on this daemon ([bots] enabled = false)")
	}
	rec, err := m.store.Get(req.botID)
	if err != nil {
		return botRunStart{}, invalidParam("id", err.Error())
	}
	man := rec.Manifest
	manual := req.trigger == bots.TriggerManual
	now := m.now()
	if !manual {
		if !man.Enabled || rec.State.AutoPaused {
			return botRunStart{BotID: man.ID, Status: "skipped"}, nil
		}
		if bots.InQuietHours(now, man.QuietHours) || bots.InQuietHours(now, m.cfg.QuietHours) {
			return botRunStart{BotID: man.ID, Status: "skipped"}, nil
		}
	} else if rec.State.AutoPaused {
		st := rec.State
		st.AutoPaused = false
		st.AutoPauseReason = ""
		_ = m.store.WriteState(man.ID, st)
	}

	runID := req.runID
	if runID == "" {
		runID = m.newRunID()
	}

	m.mu.Lock()
	activeBot, total := 0, len(m.runs)
	for _, r := range m.runs {
		if r.rec.BotID == man.ID {
			activeBot++
		}
	}
	m.mu.Unlock()
	perBotCap := man.MaxConcurrent
	if perBotCap <= 0 {
		perBotCap = bots.DefaultMaxConcurrent
	}
	overPer := activeBot >= perBotCap
	overGlobal := total >= m.cfg.MaxConcurrent
	if overPer || overGlobal {
		switch {
		case overGlobal && man.Overlap != bots.OverlapSkip:
			m.enqueue(req, runID)
			return botRunStart{RunID: runID, BotID: man.ID, Status: "queued"}, nil
		case overGlobal:
			return botRunStart{BotID: man.ID, Status: "skipped"}, nil
		case man.Overlap == bots.OverlapQueue:
			m.enqueue(req, runID)
			return botRunStart{RunID: runID, BotID: man.ID, Status: "queued"}, nil
		case man.Overlap == bots.OverlapAllow:
		default:
			return botRunStart{BotID: man.ID, Status: "skipped"}, nil
		}
	}

	if man.Isolation == bots.IsolationWorktree && req.worktreePath == "" {
		cwd := man.Cwd
		if req.cwdOverride != "" {
			cwd = req.cwdOverride
		}
		dir := cwd
		if dir == "" {
			dir = "."
		}
		root, rerr := worktree.Root(dir)
		if rerr != nil {
			req.note = "isolation worktree requested but " + dir + " is not a repository; ran shared"
		} else {
			branch := "bot/" + man.ID + "/" + strings.TrimPrefix(runID, "run-")
			path, perr := worktree.PathFor(m.d.worktreeTemplate(), root, branch)
			switch {
			case perr != nil:
				req.note = "isolation worktree requested but placing one failed; ran shared: " + perr.Error()
			default:
				if _, aerr := worktree.Add(root, path, branch, man.BaseBranch); aerr != nil {
					req.note = "isolation worktree requested but creating one failed; ran shared: " + aerr.Error()
				} else {
					req.worktreePath = path
					req.branch = branch
				}
			}
		}
	}

	params, err := m.launchParams(*rec, req, runID)
	if err != nil {
		return botRunStart{}, newVerbError(ErrVerbInternal, err.Error())
	}
	cs := &connState{botEnv: map[string]string{"TUIOS_BOT_ID": man.ID, "TUIOS_BOT_RUN_ID": runID}}
	res, verr := m.startAgent(m.d, cs, params)
	if verr != nil && strings.Contains(verr.Message, "add_dirs") {
		var mp map[string]any
		if jsonx.Unmarshal(params, &mp) == nil {
			delete(mp, "add_dirs")
			if raw, merr := jsonx.Marshal(mp); merr == nil {
				res, verr = m.startAgent(m.d, cs, raw)
			}
		}
	}
	if verr != nil {
		m.recordFailedStart(*rec, req, runID, verr.Message)
		return botRunStart{}, verr
	}
	out, _ := res.(map[string]any)
	windowID, _ := out["window_id"].(string)
	session, _ := out["session"].(string)
	if session == "" {
		session = man.Session
	}
	if session == "" {
		session = "bots"
	}

	soul, memory, _ := m.store.ReadFiles(man.ID)
	taskText := man.Task
	if req.promptOverride != "" {
		taskText = req.promptOverride
	}
	rr := bots.RunRecord{
		RunID: runID, BotID: man.ID, Trigger: req.trigger, RuntimeMode: man.RuntimeMode,
		Status: bots.RunStatusRunning, StartedAt: now.UnixNano(),
		Session: session, WindowID: windowID, Worktree: req.worktreePath, Branch: req.branch,
		Prompt:  composeBotPrompt(soul, memory, taskText, man.ID, runID, req.trigger, now),
		Summary: req.note,
	}
	run := &botRun{rec: rr, manifest: man}
	run.timer = time.AfterFunc(man.TimeoutDuration(), func() { m.timeoutRun(runID) })
	m.mu.Lock()
	m.runs[runID] = run
	if windowID != "" {
		m.byWindow[windowID] = runID
	}
	m.mu.Unlock()
	_ = m.store.RecordRun(rr)
	st, _ := m.store.ReadState(man.ID)
	st.NextRunAt = bots.ComputeNextRun(man, bots.BotState{LastRunAt: now.UnixNano(), AutoPaused: st.AutoPaused}, now)
	_ = m.store.WriteState(man.ID, st)
	m.publishBotRun(rr, bots.RunStatusRunning)
	m.fireHook(hooks.AfterBotRunStarted, run, bots.RunStatusRunning)
	if windowID != "" {
		for _, ev := range m.drainBufferedEvents(windowID) {
			m.handleRunEvent(run, ev)
		}
	}
	return botRunStart{RunID: runID, BotID: man.ID, Session: session, WindowID: windowID, Status: "running"}, nil
}

func (m *botManager) enqueue(req botRunRequest, runID string) {
	req.runID = runID
	m.mu.Lock()
	m.pending = append(m.pending, req)
	m.mu.Unlock()
}

func (m *botManager) recordFailedStart(rec bots.BotRecord, req botRunRequest, runID, msg string) {
	now := m.now()
	rr := bots.RunRecord{
		RunID: runID, BotID: rec.Manifest.ID, Trigger: req.trigger, RuntimeMode: rec.Manifest.RuntimeMode,
		Status: bots.RunStatusErrored, StartedAt: now.UnixNano(), EndedAt: now.UnixNano(),
		Worktree: req.worktreePath, Branch: req.branch, Error: msg,
	}
	_ = m.store.RecordRun(rr)
	run := &botRun{rec: rr, manifest: rec.Manifest}
	paused := m.applyFinishState(run, bots.RunStatusErrored, msg, false)
	m.publishBotRun(rr, bots.RunStatusErrored)
	m.fireHook(hooks.AfterBotRunFailed, run, bots.RunStatusErrored)
	if paused {
		m.publishBotRun(rr, "paused")
		m.fireHook(hooks.AfterBotPaused, run, bots.RunStatusErrored)
	}
}

func (m *botManager) applyFinishState(run *botRun, status, _ string, _ bool) bool {
	st, _ := m.store.ReadState(run.rec.BotID)
	now := m.now()
	st.LastRunAt = now.UnixNano()
	st.LastRunID = run.rec.RunID
	st.LastStatus = status
	paused := false
	switch status {
	case bots.RunStatusDone:
		st.LastSuccessAt = now.UnixNano()
		st.ConsecutiveFailures = 0
	case bots.RunStatusErrored, bots.RunStatusTimeout:
		st.ConsecutiveFailures++
		maxF := run.manifest.MaxConsecutiveFailures
		if maxF <= 0 {
			maxF = bots.DefaultMaxConsecutiveFailures
		}
		if st.ConsecutiveFailures >= maxF {
			st.AutoPaused = true
			st.AutoPauseReason = fmt.Sprintf("%d consecutive failures", st.ConsecutiveFailures)
			paused = true
		}
	}
	st.NextRunAt = bots.ComputeNextRun(run.manifest, st, now)
	_ = m.store.WriteState(run.rec.BotID, st)
	return paused
}

func (m *botManager) timeoutRun(runID string) {
	m.mu.Lock()
	run := m.runs[runID]
	m.mu.Unlock()
	if run == nil {
		return
	}
	m.finish(run, bots.RunStatusTimeout, "timed out after "+run.manifest.TimeoutDuration().String())
}

func (m *botManager) finish(run *botRun, status, summary string) {
	m.mu.Lock()
	if run.done {
		m.mu.Unlock()
		return
	}
	run.done = true
	if run.timer != nil {
		run.timer.Stop()
	}
	delete(m.runs, run.rec.RunID)
	if run.rec.WindowID != "" {
		delete(m.byWindow, run.rec.WindowID)
		m.dropBufferedEventsLocked(run.rec.WindowID)
	}
	m.mu.Unlock()

	now := m.now()
	run.rec.EndedAt = now.UnixNano()
	run.rec.Status = status
	if status == bots.RunStatusErrored || status == bots.RunStatusTimeout {
		run.rec.Error = summary
	} else if summary != "" {
		if run.rec.Summary != "" {
			run.rec.Summary += "; " + summary
		} else {
			run.rec.Summary = summary
		}
	}
	_ = m.store.RecordRun(run.rec)
	paused := m.applyFinishState(run, status, summary, true)
	m.publishBotRun(run.rec, status)
	switch status {
	case bots.RunStatusDone:
		m.fireHook(hooks.AfterBotRunFinished, run, status)
	case bots.RunStatusErrored, bots.RunStatusTimeout, bots.RunStatusStopped:
		m.fireHook(hooks.AfterBotRunFailed, run, status)
	}
	if paused {
		m.publishBotRun(run.rec, "paused")
		m.fireHook(hooks.AfterBotPaused, run, status)
	}
	if m.shouldClosePane(run, status) {
		m.closeRunWindow(run)
	}
	m.drainPending()
}

func (m *botManager) shouldClosePane(run *botRun, status string) bool {
	switch run.manifest.KeepPane {
	case bots.KeepPaneAlways:
		return false
	case bots.KeepPaneNever:
		return true
	default:
		return status != bots.RunStatusErrored && status != bots.RunStatusTimeout
	}
}

func (m *botManager) closeRunWindow(run *botRun) {
	if run.rec.WindowID == "" || run.rec.Session == "" {
		return
	}
	sess := m.d.manager.GetSession(run.rec.Session)
	if sess == nil {
		return
	}
	_, _ = m.d.executeDaemonCommandEnv(sess, "CloseWindow", []string{run.rec.WindowID},
		NewWindowOptions{closeAskedBy: "bot " + run.rec.BotID + " (close-window)"},
		func(ptyID string) { m.d.notifyPTYClosed(sess.ID, ptyID) })
}

func (m *botManager) drainPending() {
	m.mu.Lock()
	if len(m.pending) == 0 || len(m.runs) >= m.cfg.MaxConcurrent {
		m.mu.Unlock()
		return
	}
	req := m.pending[0]
	m.pending = m.pending[1:]
	m.mu.Unlock()
	go func() {
		if _, verr := m.startRun(req); verr != nil {
			log.Printf("[bots] queued run for %q: %v", req.botID, verr)
		}
	}()
}

func (m *botManager) StopRun(botID, runID string) error {
	m.mu.Lock()
	var run *botRun
	if runID != "" {
		run = m.runs[runID]
	} else {
		var latest int64 = -1
		for _, r := range m.runs {
			if r.rec.BotID == botID && r.rec.StartedAt >= latest {
				latest = r.rec.StartedAt
				run = r
			}
		}
	}
	m.mu.Unlock()
	if run == nil || run.rec.BotID != botID {
		return errfmt.Errorf("no active run for bot %s", botID)
	}
	m.finish(run, bots.RunStatusStopped, "stopped by request")
	return nil
}

func isLifecycleEvent(ev streamEvent) bool {
	switch ev.Type {
	case EventAgentState, EventWindowClosed, EventWindowExit:
		return true
	}
	return false
}

func (m *botManager) bufferEventLocked(ev streamEvent) {
	if m.pendingEvents == nil {
		m.pendingEvents = map[string][]streamEvent{}
	}
	if _, ok := m.pendingEvents[ev.Window]; !ok {
		if len(m.pendingOrder) >= maxBufferedEventWindows && len(m.pendingOrder) > 0 {
			oldest := m.pendingOrder[0]
			m.pendingOrder = m.pendingOrder[1:]
			delete(m.pendingEvents, oldest)
		}
		m.pendingOrder = append(m.pendingOrder, ev.Window)
	}
	buf := append(m.pendingEvents[ev.Window], ev)
	if len(buf) > maxBufferedEventsPerWindow {
		buf = append([]streamEvent(nil), buf[len(buf)-maxBufferedEventsPerWindow:]...)
	}
	m.pendingEvents[ev.Window] = buf
}

func (m *botManager) dropBufferedEventsLocked(window string) {
	if _, ok := m.pendingEvents[window]; !ok {
		return
	}
	delete(m.pendingEvents, window)
	m.pendingOrder = slices.DeleteFunc(m.pendingOrder, func(w string) bool { return w == window })
}

func (m *botManager) drainBufferedEvents(window string) []streamEvent {
	m.mu.Lock()
	defer m.mu.Unlock()
	evs := m.pendingEvents[window]
	m.dropBufferedEventsLocked(window)
	return evs
}

func (m *botManager) handleRunEvent(run *botRun, ev streamEvent) bool {
	switch ev.Type {
	case EventAgentState:
		st := ev.State
		switch {
		case st == "errored" || AgentState(st) == AgentStateErrored:
			m.finish(run, bots.RunStatusErrored, firstNonEmpty(ev.Body, ev.Title, "agent errored"))
			return true
		case st == "working" || st == "needs_input":
			m.mu.Lock()
			run.sawWorking = true
			m.mu.Unlock()
		case agentStateFinishes(AgentState(st)):
			m.mu.Lock()
			saw := run.sawWorking
			m.mu.Unlock()
			if saw {
				m.finish(run, bots.RunStatusDone, firstNonEmpty(ev.Body, ev.Title))
				return true
			}
		}
	case EventWindowClosed, EventWindowExit:
		m.mu.Lock()
		saw := run.sawWorking
		m.mu.Unlock()
		if saw {
			m.finish(run, bots.RunStatusDone, "")
		} else {
			m.finish(run, bots.RunStatusErrored, "pane closed before the agent started")
		}
		return true
	}
	return false
}

func (m *botManager) handleEvent(ev streamEvent) {
	if ev.Window != "" {
		m.mu.Lock()
		var run *botRun
		if rid := m.byWindow[ev.Window]; rid != "" {
			run = m.runs[rid]
		}
		if run == nil && isLifecycleEvent(ev) {
			m.bufferEventLocked(ev)
		}
		m.mu.Unlock()
		if run != nil && m.handleRunEvent(run, ev) {
			return
		}
	}
	if ev.Type == EventBotRun || ev.Type == EventBotChanged {
		return
	}
	recs, err := m.store.List()
	if err != nil {
		return
	}
	hay := ev.Session + ev.Window + ev.Title + ev.Body
	for _, rec := range recs {
		for _, tr := range rec.Manifest.Triggers {
			if tr.Kind != bots.TriggerEvent {
				continue
			}
			if !slices.Contains(tr.On, ev.Type) {
				continue
			}
			if tr.Filter != "" && !strings.Contains(hay, tr.Filter) {
				continue
			}
			_, _ = m.startRun(botRunRequest{botID: rec.Manifest.ID, trigger: "event:" + ev.Type})
		}
	}
}

func (m *botManager) publishBotRun(rec bots.RunRecord, status string) {
	body := rec.Summary
	if rec.Error != "" {
		body = rec.Error
	}
	m.d.events.publish(streamEvent{
		Type: EventBotRun, Session: rec.Session, Window: rec.WindowID,
		BotID: rec.BotID, BotRunID: rec.RunID, BotStatus: status, Body: body,
	})
}

func (m *botManager) publishBotChanged(botID, status string) {
	m.d.events.publish(streamEvent{Type: EventBotChanged, BotID: botID, BotStatus: status})
}

func (m *botManager) fireHook(event hooks.Event, run *botRun, outcome string) {
	if m.d.hooks == nil {
		return
	}
	repo := run.rec.Worktree
	if repo == "" {
		repo = run.manifest.Cwd
	}
	m.d.hooks.Fire(event, hooks.Context{
		SessionID: run.rec.Session, WindowID: run.rec.WindowID,
		BotID: run.rec.BotID, BotRunID: run.rec.RunID, BotOutcome: outcome, BotRepo: repo,
	})
}
