package run

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/burhon97/senior-kit/cli/internal/detect"
	"github.com/burhon97/senior-kit/cli/internal/hook"
	"github.com/burhon97/senior-kit/cli/internal/state"
)

// TaskStatus is where one task of a run stands.
type TaskStatus string

// Task statuses. Every status but merged keeps the task's branch and
// worktree, so nothing is lost.
const (
	StatusRunning  TaskStatus = "running"
	StatusPaused   TaskStatus = "paused"         // a usage limit was reached; resumes after the reset
	StatusDecision TaskStatus = "needs-decision" // the agents need the user; rerun with --decide
	StatusMerged   TaskStatus = "merged"
	StatusConflict TaskStatus = "conflict"      // does not apply on top of earlier merges
	StatusChecks   TaskStatus = "checks-failed" // merged result failed the checks; rolled back
	StatusFailed   TaskStatus = "failed"
)

// TaskRun is one task's progress.
type TaskRun struct {
	Task
	Status    TaskStatus `json:"status"`
	Message   string     `json:"message,omitempty"`
	Session   string     `json:"session,omitempty"`
	Branch    string     `json:"branch"`
	Dir       string     `json:"dir"`
	Port      int        `json:"port,omitempty"`
	ResetsAt  time.Time  `json:"resetsAt,omitzero"`
	Cost      Cost       `json:"cost,omitzero"` // measured share of the limits
	StartedAt time.Time  `json:"startedAt,omitzero"`
	EndedAt   time.Time  `json:"endedAt,omitzero"`
	Tokens    int64      `json:"tokens,omitempty"`       // tokens its session used (input, output, cache writes)
	PeakRAM   uint64     `json:"peakRamBytes,omitempty"` // the most memory its processes used at once
}

// Capacity is how many tasks may run at once: the smaller of what the
// AI usage left and what the computer can take.
type Capacity struct {
	AI        int           `json:"ai"`        // tasks the usage left can finish
	AIKnown   bool          `json:"aiKnown"`   // the AI tool reported the usage
	Machine   LocalCapacity `json:"machine"`   // what the computer can run
	Effective int           `json:"effective"` // what runs: the smallest limit, and --max
}

// Report is what a run shows: the plan, the limits, and each task.
type Report struct {
	Root       string            `json:"root"`
	Branch     string            `json:"branch"`
	Agent      string            `json:"agent"` // claude or codex
	Tier       Tier              `json:"plan"`
	TierSource string            `json:"planSource"` // flag, saved, detected, or unknown
	Usage      Usage             `json:"usage"`
	Max        int               `json:"maxParallel"`
	Ready      []Task            `json:"ready"`
	Estimates  map[string]Cost   `json:"estimates,omitempty"`
	Selection  Selection         `json:"selection"`
	Tasks      []*TaskRun        `json:"tasks,omitempty"`
	Allowed    []string          `json:"allowedTools"`
	Worktrees  string            `json:"worktrees"`
	Decisions  map[string]string `json:"decisions,omitempty"`
	PID        int               `json:"pid,omitempty"`
	Active     bool              `json:"active"`
	Finished   bool              `json:"finished,omitempty"`
	Updated    time.Time         `json:"updated,omitzero"`
	Capacity   Capacity          `json:"capacity"`
	Tokens     int64             `json:"tokens,omitempty"` // all tasks of this run
}

// Options configure a run.
type Options struct {
	Dir       string
	Max       int  // the most tasks at once; 0 means DefaultMax
	Tier      Tier // from --plan; empty to detect
	Decisions map[string]string
	Wait      bool // wait for usage resets instead of stopping
	Claude    Claude
	// Agent runs the tasks: Claude Code or Codex; nil uses Claude.
	Agent     Agent
	CacheDir  string // worktrees, logs, status; default the user cache dir
	ConfigDir string // the cost history; default the user config dir
	Home      string
	Progress  io.Writer
	Now       func() time.Time
	Sleep     func(context.Context, time.Duration) error
	Verify    func(ctx context.Context, root string) hook.Result
	// Thresholds keep the computer usable; zero fields use DefaultThresholds.
	Thresholds Thresholds
	// Machine samples the computer (tests replace it).
	Machine func(ctx context.Context) Machine
	// Tick is how often the computer and the agents are measured; default 15s.
	Tick time.Duration
}

// DefaultMax bounds parallel tasks even with plenty of usage: more sessions
// mean more merge conflicts and more load on the machine.
const DefaultMax = 4

func (o *Options) defaults() error {
	if o.Max <= 0 {
		o.Max = DefaultMax
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Tick <= 0 {
		o.Tick = 15 * time.Second
	}
	if o.Sleep == nil {
		o.Sleep = func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		}
	}
	if o.Verify == nil {
		o.Verify = func(ctx context.Context, root string) hook.Result { return hook.Verify(ctx, root, hook.Options{}) }
	}
	if o.Progress == nil {
		o.Progress = io.Discard
	}
	var err error
	if o.Home == "" {
		if o.Home, err = os.UserHomeDir(); err != nil {
			return err
		}
	}
	if o.CacheDir == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		o.CacheDir = filepath.Join(dir, "seniorkit")
	}
	if o.ConfigDir == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		o.ConfigDir = filepath.Join(dir, "seniorkit")
	}
	if o.Agent == nil {
		o.Agent = o.Claude
	}
	return nil
}

// runner holds one run's state.
type runner struct {
	opts    Options
	repo    repo
	st      *state.State
	scopes  []detect.Workspace
	base    string
	hist    *History
	report  *Report
	runs    map[string]*TaskRun
	workers map[string]*worker
	usage   Usage

	machine     Machine
	overhead    Overhead
	critical    int       // consecutive samples under critical memory pressure
	waitMachine time.Time // since when tasks wait only for the computer
	started     int       // workers started so far
}

type worker struct {
	run      *TaskRun
	sess     *Session
	start    Usage
	conc     float64 // time-weighted count of tasks running alongside
	dur      float64
	last     Event
	lastTick time.Time
	slot     int

	seq       int // start order: the newest has the least work to redo
	pgid      int // the process group of Claude Code and what it started
	peakRSS   uint64
	curRSS    uint64  // memory its processes use now
	curCPU    float64 // cores they use now
	cpuSum    float64
	cpuN      int
	msgs      map[string]bool // assistant message ids already counted
	relieving bool            // stopped to relieve the computer
}

type workerEvent struct {
	id  string
	ev  Event
	end bool
	err error
}

func newRunner(ctx context.Context, opts Options) (*runner, error) {
	if err := opts.defaults(); err != nil {
		return nil, err
	}
	rp, err := openRepo(ctx, opts.Dir)
	if err != nil {
		return nil, err
	}
	if c, ok := opts.Agent.(Codex); ok && c.Writable == nil {
		c.Writable = codexWritable(ctx, rp, opts.Home)
		opts.Agent = c
	}
	st, err := state.Load(rp.Root)
	if err != nil {
		return nil, err
	}
	if len(st.Packs) == 0 {
		return nil, fmt.Errorf("no %s in %s: run /seniorkit:init first", state.Path, rp.Root)
	}
	scopes := st.Workspaces
	if len(scopes) == 0 {
		scopes = []detect.Workspace{{Facets: st.Facets}}
	}
	sum := sha256.Sum256([]byte(rp.Root))
	base := filepath.Join(opts.CacheDir, "runs", filepath.Base(rp.Root)+"-"+hex.EncodeToString(sum[:4]))
	r := &runner{opts: opts, repo: rp, st: st, scopes: scopes, base: base,
		hist: LoadHistory(filepath.Join(opts.ConfigDir, "run-history.json")),
		runs: map[string]*TaskRun{}, workers: map[string]*worker{}}
	tier, source := r.tier()
	r.report = &Report{Root: rp.Root, Branch: rp.Branch, Agent: r.opts.Agent.Name(), Tier: tier, TierSource: source, Max: opts.Max,
		Allowed: allowedTools(scopes), Worktrees: filepath.Join(base, "worktrees"), Decisions: opts.Decisions}
	if r.opts.Machine == nil {
		r.opts.Machine = func(ctx context.Context) Machine { return SampleMachine(ctx, base) }
	}
	r.overhead = r.hist.Overhead
	if r.overhead.Measured == 0 {
		r.overhead.RAM, r.overhead.CPU = defaultOverhead.RAM, defaultOverhead.CPU
	}
	// A worktree is a copy of the checkout with its dependencies installed.
	r.overhead.Disk = defaultOverhead.Disk
	if size, ok := checkoutSize(rp.Root, 5*time.Second); ok && size > 0 {
		r.overhead.Disk = size + size/10
	}
	if prev, err := LoadReport(base); err == nil {
		for _, t := range prev.Tasks {
			if t.Status == StatusRunning {
				t.Status, t.Message = StatusPaused, "the previous run stopped while it was running"
			}
			if t.Status != StatusMerged {
				r.runs[t.ID] = t
			}
		}
	}
	return r, nil
}

func (r *runner) tier() (Tier, string) {
	saved := &r.hist.Tier
	if r.opts.Agent.Name() == "codex" {
		saved = &r.hist.CodexTier
	}
	switch {
	case r.opts.Tier != "":
		if r.opts.Tier != *saved {
			*saved = r.opts.Tier
			_ = r.hist.Save(r.historyPath())
		}
		return r.opts.Tier, "flag"
	case *saved != "":
		return *saved, "saved"
	}
	if t := r.opts.Agent.DetectTier(r.opts.Home); t != TierUnknown {
		return t, "detected"
	}
	return TierUnknown, "unknown"
}

// agentName is how users know the agent.
func agentName(a Agent) string {
	if a.Name() == "codex" {
		return "Codex"
	}
	return "Claude Code"
}

// agentReady checks what the agent needs before tasks start: Codex runs
// SeniorKit's build as a skill that `seniorkit setup` installs.
func (r *runner) agentReady() error {
	if r.opts.Agent.Name() != "codex" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(r.opts.Home, ".agents", "skills", "seniorkit-build", "SKILL.md")); err != nil {
		return errors.New("Codex does not have SeniorKit's skills yet: run `seniorkit setup` in a terminal first")
	}
	return nil
}

// codexWritable lists what Codex's sandbox must let a task write besides its
// worktree: the repository's git folder (a worktree commits there) and the
// package and build caches, so installs and builds work.
func codexWritable(ctx context.Context, rp repo, home string) []string {
	var dirs []string
	if out, err := git(ctx, rp.Root, "rev-parse", "--path-format=absolute", "--git-common-dir"); err == nil {
		dirs = append(dirs, strings.TrimSpace(out))
	}
	cache, _ := os.UserCacheDir()
	for _, d := range []string{cache, filepath.Join(home, ".npm"), filepath.Join(home, ".cache"), filepath.Join(home, ".yarn"),
		filepath.Join(home, ".bun"), filepath.Join(home, ".local", "share", "pnpm"), filepath.Join(home, "Library", "pnpm"),
		filepath.Join(home, "go", "pkg"), os.Getenv("GOMODCACHE"), os.Getenv("GOCACHE")} {
		if d == "" || slices.Contains(dirs, d) {
			continue
		}
		if info, err := os.Stat(d); err == nil && info.IsDir() { //nolint:gosec // G703: the user's own cache folders, only checked to exist
			dirs = append(dirs, d)
		}
	}
	return dirs
}

func (r *runner) historyPath() string { return filepath.Join(r.opts.ConfigDir, "run-history.json") }

func (r *runner) estimate(t Task) Cost { return r.hist.Estimate(r.report.Tier, t.Size) }

// reserve takes from the snapshot the part of each running agent's expected
// footprint it has not used yet: an agent that just started has not loaded
// its dev server or checks, and its memory must not invite another agent.
func (r *runner) reserve(m Machine) Machine {
	for _, w := range r.workers {
		if m.AvailRAM > 0 && w.curRSS < r.overhead.RAM {
			m.AvailRAM -= min(m.AvailRAM, r.overhead.RAM-w.curRSS)
		}
		if w.curCPU < r.overhead.CPU {
			if m.CPUBusy >= 0 {
				m.CPUBusy += r.overhead.CPU - w.curCPU
			}
			if m.Load1 >= 0 {
				m.Load1 += r.overhead.CPU - w.curCPU
			}
		}
	}
	return m
}

// sampleMachine returns a fresh snapshot of the computer, at most every 10s.
func (r *runner) sampleMachine(ctx context.Context, force bool) Machine {
	if force || r.machine.At.IsZero() || r.opts.Now().Sub(r.machine.At) > 10*time.Second {
		r.machine = r.opts.Machine(ctx)
		r.machine.At = r.opts.Now()
	}
	return r.machine
}

func (r *runner) thresholds(m Machine) Thresholds {
	th, o := DefaultThresholds(m), r.opts.Thresholds
	if o.MaxCPU > 0 {
		th.MaxCPU = o.MaxCPU
	}
	if o.MinFreeRAM > 0 {
		th.MinFreeRAM = o.MinFreeRAM
	}
	if o.MinFreeDisk > 0 {
		th.MinFreeDisk = o.MinFreeDisk
	}
	return th
}

var machineReasons = map[string]string{
	"memory":          "not enough free memory",
	"memory pressure": "memory pressure is high",
	"cpu":             "the CPU is busy",
	"disk":            "not enough free disk space for another worktree",
}

// selectNow picks the tasks to start: within the usage left, and within
// the smaller of --max, the computer's capacity, and, when Claude Code does
// not report usage, a conservative two.
func (r *runner) selectNow(ctx context.Context, cands, running []Task, cost Cost) Selection {
	aiLimit := Limit{Max: r.opts.Max}
	if !r.usage.Known && unknownCap < aiLimit.Max {
		aiLimit = Limit{Max: unknownCap, Why: agentName(r.opts.Agent) + " did not report your usage, so at most 2 run at once"}
	}
	ai := Select(cands, running, cost, r.usage, r.estimate, aiLimit)
	m := r.sampleMachine(ctx, false)
	local := LocalCap(r.reserve(m), len(running), r.thresholds(m), r.overhead)
	local.Machine = m
	limit := aiLimit
	if local.Agents < limit.Max {
		why, ok := machineReasons[local.LimitedBy]
		if local.LimitedBy == "unknown" || !ok {
			why = "SeniorKit cannot read all of this computer's resources, so at most 2 run at once"
		} else {
			why = "your computer needs the room (" + why + "); it starts when resources free up"
		}
		limit = Limit{Max: local.Agents, Why: why}
	}
	sel := Select(cands, running, cost, r.usage, r.estimate, limit)
	r.report.Capacity = Capacity{AI: len(running) + len(ai.Start), AIKnown: r.usage.Known, Machine: local,
		Effective: len(running) + len(sel.Start)}
	return sel
}

// Preview shows what a run would start now, without starting anything.
// It probes the AI tool once for the current usage.
func Preview(ctx context.Context, opts Options) (*Report, error) {
	r, err := newRunner(ctx, opts)
	if err != nil {
		return nil, err
	}
	tasks, err := LoadPlan(r.repo.Root)
	if err != nil {
		return nil, err
	}
	if u, err := r.opts.Agent.Probe(ctx); err == nil {
		r.usage = u
	}
	r.report.Usage = r.usage
	cands := r.candidates(tasks)
	if cands == nil {
		cands = []Task{}
	}
	r.report.Ready = cands
	r.report.Estimates = map[string]Cost{}
	for _, t := range cands {
		r.report.Estimates[t.ID] = r.estimate(t)
	}
	r.report.Selection = r.selectNow(ctx, cands, nil, Cost{})
	r.report.Tasks = r.sortedRuns()
	if prev, err := LoadReport(r.base); err == nil && prev.PID != 0 && alive(prev.PID) && prev.Active {
		r.report.PID, r.report.Active = prev.PID, true
	}
	return r.report, nil
}

// candidates are the tasks a run may start: paused tasks whose limit has
// reset, tasks waiting on a decision the user has now given, and ready tasks
// not yet tried. Failed, conflicting, and checks-failed tasks wait for the user.
func (r *runner) candidates(tasks []Task) []Task {
	now := r.opts.Now()
	var out []Task
	for _, t := range Ready(tasks) {
		run, seen := r.runs[t.ID]
		switch {
		case !seen:
			out = append(out, t)
		case run.Status == StatusPaused && !now.Before(run.ResetsAt):
			out = append(out, t)
		case run.Status == StatusDecision && r.opts.Decisions[t.ID] != "":
			out = append(out, t)
		}
	}
	return out
}

// Run builds the plan's ready tasks in parallel until nothing more can start.
func Run(ctx context.Context, opts Options) (*Report, error) {
	r, err := newRunner(ctx, opts)
	if err != nil {
		return nil, err
	}
	if _, err := exec.LookPath(r.opts.Agent.Binary()); err != nil {
		return nil, fmt.Errorf("%s not found on PATH: install %s", r.opts.Agent.Binary(), agentName(r.opts.Agent))
	}
	if err := r.agentReady(); err != nil {
		return nil, err
	}
	if ok, err := r.repo.clean(ctx); err != nil || !ok {
		return nil, errors.New("the checkout has uncommitted changes: save them as a checkpoint first, so every task starts from a saved state")
	}
	unlock, err := r.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	r.report.PID, r.report.Active = os.Getpid(), true
	defer func() {
		r.report.Active = false
		r.save()
	}()
	if u, err := r.opts.Agent.Probe(ctx); err == nil {
		r.usage = u
	}
	return r.report, r.loop(ctx)
}

func (r *runner) loop(ctx context.Context) error {
	events := make(chan workerEvent, 256)
	tick := time.NewTicker(r.opts.Tick)
	defer tick.Stop()
	for {
		tasks, err := LoadPlan(r.repo.Root)
		if err != nil {
			return err
		}
		r.startTasks(ctx, tasks, events)
		r.report.Usage = r.usage
		r.save()
		if len(r.workers) == 0 {
			wait, until := r.waitForReset()
			if !wait || !r.opts.Wait {
				r.report.Finished = true
				return nil
			}
			if r.waitMachine.IsZero() {
				fmt.Fprintf(r.opts.Progress, "waiting for the usage limit to reset at %s\n", until.Local().Format("15:04"))
			}
			if err := r.opts.Sleep(ctx, until.Sub(r.opts.Now())+time.Minute); err != nil {
				return err
			}
			if u, err := r.opts.Agent.Probe(ctx); err == nil {
				r.usage = u
			}
			continue
		}
		select {
		case <-ctx.Done():
			r.stopAll()
			return ctx.Err()
		case <-tick.C:
			r.accrue()
			r.watchMachine(ctx)
		case we := <-events:
			r.accrue()
			r.handle(ctx, we)
		}
	}
}

// waitForReset reports whether tasks are waiting only for usage, and when
// the limit that blocks them resets.
func (r *runner) waitForReset() (bool, time.Time) {
	now := r.opts.Now()
	var until time.Time
	later := func(t time.Time) {
		if t.After(now) && (until.IsZero() || t.Before(until)) {
			until = t
		}
	}
	for _, t := range r.runs {
		if t.Status == StatusPaused {
			later(t.ResetsAt)
		}
	}
	machineWait := false
	for _, reason := range r.report.Selection.Waiting {
		if strings.Contains(reason, "computer") {
			machineWait = true
		}
		if !strings.Contains(reason, "usage") {
			continue
		}
		// The weekly window blocks when it is full; otherwise the five-hour one.
		if r.usage.SevenDay >= 1-ReserveSevenDay-0.01 {
			later(r.usage.SevenDayResets)
		} else {
			later(r.usage.FiveHourResets)
		}
	}
	// Waiting only for the computer: look again in a minute, for up to 30
	// minutes, then stop and say why.
	if machineWait && until.IsZero() {
		if r.waitMachine.IsZero() {
			r.waitMachine = now
		}
		if now.Sub(r.waitMachine) < 30*time.Minute {
			until = now.Add(time.Minute)
		}
	} else {
		r.waitMachine = time.Time{}
	}
	if until.IsZero() {
		return false, until
	}
	return true, until
}

func (r *runner) startTasks(ctx context.Context, tasks []Task, events chan<- workerEvent) {
	var running []Task
	var cost Cost
	for _, w := range r.workers {
		running = append(running, w.run.Task)
		c := r.estimate(w.run.Task)
		cost.FiveHour += c.FiveHour
		cost.SevenDay += c.SevenDay
	}
	cands := r.candidates(tasks)
	r.report.Ready = cands
	r.report.Selection = r.selectNow(ctx, cands, running, cost)
	for _, t := range r.report.Selection.Start {
		if err := r.start(ctx, t, events); err != nil {
			r.finish(t.ID, StatusFailed, "could not start: "+err.Error())
		}
	}
}

func (r *runner) start(ctx context.Context, t Task, events chan<- workerEvent) error {
	run := r.runs[t.ID]
	if run == nil {
		run = &TaskRun{Task: t, Branch: "seniorkit/run/" + t.ID, Dir: filepath.Join(r.base, "worktrees", t.ID)}
		r.runs[t.ID] = run
	}
	_, statErr := os.Stat(filepath.Join(run.Dir, ".git"))
	fresh := statErr != nil
	if err := r.repo.ignoreScratch(ctx, ScratchDir); err != nil {
		return err
	}
	if err := r.repo.addWorktree(ctx, run.Dir, run.Branch); err != nil {
		return err
	}
	dirs := []string{"."}
	for _, w := range r.scopes {
		if w.Dir != "" {
			dirs = append(dirs, w.Dir)
		}
	}
	if err := r.repo.copyLocalEnv(ctx, dirs, run.Dir); err != nil {
		return err
	}
	logPath := filepath.Join(r.base, "logs", t.ID+".log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return err
	}
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // G304: SeniorKit's own log
	if err != nil {
		return err
	}
	if fresh {
		fmt.Fprintf(r.opts.Progress, "%s: installing dependencies in its worktree\n", t.ID)
		if err := install(ctx, r.scopes, run.Dir, log); err != nil {
			_ = log.Close()
			return err
		}
	}
	slot := r.freeSlot()
	port := 3101 + slot
	// A paused or waiting task continues its own session, so the agents keep
	// what they already know.
	resume, prompt := "", buildPrompt(r.opts.Agent, t, r.opts.Decisions[t.ID], port)
	switch {
	case run.Status == StatusPaused && run.Session != "":
		resume, prompt = run.Session, fmt.Sprintf("Continue the task where you stopped: the usage limit has reset. Do not ask to start again. Use port %d.", port)
	case run.Status == StatusDecision && run.Session != "":
		resume, prompt = run.Session, "The user decided: "+r.opts.Decisions[t.ID]+"\nContinue the task with this decision."
	}
	sess, err := r.opts.Agent.Start(ctx, SessionSpec{Dir: run.Dir, Prompt: prompt, Resume: resume, Allowed: withPort(r.report.Allowed, port),
		Env: []string{"PORT=" + strconv.Itoa(port), "SENIORKIT_RUN=1"}, Log: log})
	if err != nil {
		_ = log.Close()
		return err
	}
	now := r.opts.Now()
	run.Status, run.Message, run.Port, run.StartedAt, run.EndedAt = StatusRunning, "", port, now, time.Time{}
	r.started++
	w := &worker{run: run, sess: sess, start: r.usage, lastTick: now, slot: slot, msgs: map[string]bool{}, seq: r.started}
	if sess.cmd.Process != nil {
		w.pgid = sess.cmd.Process.Pid // its own process group (setProcessGroup)
	}
	r.workers[t.ID] = w
	fmt.Fprintf(r.opts.Progress, "%s %s: started (port %d)\n", t.ID, t.Title, port)
	go func() {
		defer func() { _ = log.Close() }()
		for ev := range sess.Events {
			events <- workerEvent{id: t.ID, ev: ev}
		}
		events <- workerEvent{id: t.ID, end: true, err: sess.Wait()}
	}()
	return nil
}

func (r *runner) freeSlot() int {
	used := map[int]bool{}
	for _, w := range r.workers {
		used[w.slot] = true
	}
	for i := 0; ; i++ {
		if !used[i] {
			return i
		}
	}
}

// accrue adds elapsed time to each worker's concurrency, used to split the
// measured usage between tasks that ran together.
func (r *runner) accrue() {
	now := r.opts.Now()
	n := float64(len(r.workers))
	for _, w := range r.workers {
		dt := now.Sub(w.lastTick).Seconds()
		if dt > 0 {
			w.conc += n * dt
			w.dur += dt
		}
		w.lastTick = now
	}
}

func (r *runner) handle(ctx context.Context, we workerEvent) {
	w := r.workers[we.id]
	if w == nil {
		return
	}
	if !we.end {
		if we.ev.SessionID != "" {
			w.run.Session = we.ev.SessionID
		}
		if u := we.ev.Usage; u != nil && !u.At.Before(r.usage.At) {
			r.usage = *u
		}
		if we.ev.Tokens > 0 && (we.ev.MsgID == "" || !w.msgs[we.ev.MsgID]) {
			w.msgs[we.ev.MsgID] = true
			w.run.Tokens += we.ev.Tokens
			r.report.Tokens += we.ev.Tokens
		}
		if we.ev.Done {
			w.last = we.ev
		}
		return
	}
	delete(r.workers, we.id)
	r.learnOverhead(w)
	run, last := w.run, w.last
	switch {
	case w.relieving:
		run.ResetsAt = time.Time{}
		r.finish(run.ID, StatusPaused, "paused to keep your computer responsive; it continues in the same session when memory frees up")
		return
	case last.LimitHit || (r.usage.Rejected && (!last.Done || last.IsError)):
		run.ResetsAt = r.resetTime()
		r.finish(run.ID, StatusPaused, "the usage limit was reached; it continues after "+run.ResetsAt.Local().Format("Jan 2 15:04"))
		return
	case !last.Done || last.IsError:
		msg := strings.TrimSpace(last.Text)
		if msg == "" {
			msg = "the session ended without a result"
			if we.err != nil {
				msg += " (" + we.err.Error() + ")"
			}
			msg += "; see " + filepath.Join(r.base, "logs", run.ID+".log")
		}
		r.finish(run.ID, StatusFailed, short(msg))
		return
	}
	if q := needsDecision(last.Text); q != "" {
		r.finish(run.ID, StatusDecision, q)
		return
	}
	r.merge(ctx, w)
}

// watchMachine measures each agent's processes and the computer. Under
// critical memory pressure for two samples in a row (30 seconds) it pauses
// the newest agent, which has the least work to redo; it never stops the
// last one, so progress continues.
func (r *runner) watchMachine(ctx context.Context) {
	pgids := make([]int, 0, len(r.workers))
	for _, w := range r.workers {
		if w.pgid > 0 {
			pgids = append(pgids, w.pgid)
		}
	}
	use := groupUsage(ctx, pgids)
	for _, w := range r.workers {
		if u, ok := use[w.pgid]; ok {
			w.curRSS, w.curCPU = u.RSS, u.CPU
			w.peakRSS = max(w.peakRSS, u.RSS)
			w.run.PeakRAM = w.peakRSS
			w.cpuSum += u.CPU
			w.cpuN++
		}
	}
	m := r.sampleMachine(ctx, true)
	th := r.thresholds(m)
	if m.Pressure == PressureCritical || (m.AvailRAM > 0 && m.AvailRAM < th.MinFreeRAM/2) {
		r.critical++
	} else {
		r.critical = 0
	}
	if r.critical < 2 || len(r.workers) < 2 {
		return
	}
	var newest *worker
	for _, w := range r.workers {
		if !w.relieving && (newest == nil || w.seq > newest.seq) {
			newest = w
		}
	}
	if newest == nil {
		return
	}
	fmt.Fprintf(r.opts.Progress, "%s %s: pausing, the computer is low on memory\n", newest.run.ID, newest.run.Title)
	newest.relieving = true
	r.critical = 0
	_ = newest.sess.cmd.Cancel()
}

// learnOverhead records what one agent really took, so the next runs size
// the machine's capacity from this user's projects.
func (r *runner) learnOverhead(w *worker) {
	if w.cpuN == 0 {
		return
	}
	disk := r.overhead.Disk
	r.overhead = r.overhead.learn(w.peakRSS, w.cpuSum/float64(w.cpuN))
	r.overhead.Disk = disk
	r.hist.Overhead = Overhead{RAM: r.overhead.RAM, CPU: r.overhead.CPU, Measured: r.overhead.Measured}
	_ = r.hist.Save(r.historyPath())
}

func (r *runner) resetTime() time.Time {
	t := r.usage.FiveHourResets
	if r.usage.SevenDay >= 1 || (r.usage.Rejected && r.usage.SevenDayResets.After(t) && r.usage.FiveHour < 1) {
		t = r.usage.SevenDayResets
	}
	if t.IsZero() || t.Before(r.opts.Now()) {
		t = r.opts.Now().Add(time.Hour)
	}
	return t
}

// merge integrates a finished task into the user's branch, checks the
// result, and records what the task cost.
func (r *runner) merge(ctx context.Context, w *worker) {
	run := w.run
	if n, err := r.repo.ahead(ctx, run.Branch); err != nil || n == 0 {
		r.finish(run.ID, StatusFailed, "it finished without saving a checkpoint: "+short(w.last.Text))
		return
	}
	if !ticked(run.Dir, run.ID) {
		r.finish(run.ID, StatusFailed, "it saved work but did not tick the task, so its Done when checks may not pass: "+short(w.last.Text))
		return
	}
	if ok, _ := r.repo.clean(ctx); !ok {
		r.finish(run.ID, StatusConflict, "your checkout has uncommitted changes, so it was not merged; save or undo them and run again")
		return
	}
	before, err := r.repo.head(ctx)
	if err != nil {
		r.finish(run.ID, StatusFailed, err.Error())
		return
	}
	if err := r.repo.integrate(ctx, run.Dir, run.Branch); err != nil {
		status := StatusFailed
		if errors.Is(err, errConflict) {
			status = StatusConflict
		}
		r.finish(run.ID, status, err.Error()+"; its work is on branch "+run.Branch)
		return
	}
	after, _ := r.repo.head(ctx)
	if res := hook.ScanRange(ctx, r.repo.Root, before, after); res.Blocked {
		_ = r.repo.resetTo(ctx, before)
		r.finish(run.ID, StatusChecks, "it was not merged because it adds what looks like a secret; its work is on branch "+run.Branch+": "+short(res.Reason))
		return
	}
	if touchesDependencies(r.repo.changedFiles(ctx, before, after)) {
		_ = install(ctx, r.scopes, r.repo.Root, io.Discard)
	}
	if res := r.opts.Verify(ctx, r.repo.Root); res.Blocked {
		_ = r.repo.resetTo(ctx, before)
		r.finish(run.ID, StatusChecks, "merged with the other tasks, the checks fail, so it was rolled back; its work is on branch "+run.Branch+": "+short(res.Reason))
		return
	}
	r.recordCost(w)
	r.repo.removeWorktree(ctx, run.Dir, run.Branch)
	r.finish(run.ID, StatusMerged, "")
}

func (r *runner) recordCost(w *worker) {
	end := r.usage
	if !w.start.Known || !end.Known {
		return
	}
	share := 1.0 // 1 / the average number of tasks running alongside
	if w.dur > 0 && w.conc > 0 {
		share = w.dur / w.conc
	}
	var c Cost
	if end.FiveHourResets.Equal(w.start.FiveHourResets) {
		c.FiveHour = max(0, end.FiveHour-w.start.FiveHour) * share
	}
	if end.SevenDayResets.Equal(w.start.SevenDayResets) {
		c.SevenDay = max(0, end.SevenDay-w.start.SevenDay) * share
	}
	w.run.Cost = c
	if c.FiveHour > 0 {
		r.hist.Record(r.report.Tier, w.run.Size, c)
		_ = r.hist.Save(r.historyPath())
	}
}

func (r *runner) finish(id string, s TaskStatus, msg string) {
	run := r.runs[id]
	run.Status, run.Message, run.EndedAt = s, msg, r.opts.Now()
	label := map[TaskStatus]string{StatusMerged: "merged", StatusPaused: "paused", StatusDecision: "needs your decision",
		StatusConflict: "not merged", StatusChecks: "checks failed", StatusFailed: "failed"}[s]
	line := fmt.Sprintf("%s %s: %s", id, run.Title, label)
	if msg != "" {
		line += " (" + msg + ")"
	}
	fmt.Fprintln(r.opts.Progress, line)
	r.save()
}

func (r *runner) stopAll() {
	for id, w := range r.workers {
		w.run.Status, w.run.Message = StatusPaused, "stopped by the user; it continues on the next run"
		_ = w.sess.cmd.Cancel()
		delete(r.workers, id)
	}
	r.save()
}

func ticked(dir, id string) bool {
	tasks, err := LoadPlan(dir)
	if err != nil {
		return false
	}
	i := slices.IndexFunc(tasks, func(t Task) bool { return t.ID == id })
	return i >= 0 && tasks[i].Done
}

func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 300 {
		s = s[:297] + "..."
	}
	return s
}

func (r *runner) sortedRuns() []*TaskRun {
	out := make([]*TaskRun, 0, len(r.runs))
	for _, t := range r.runs {
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b *TaskRun) int { return a.num - b.num })
	return out
}

func (r *runner) save() {
	r.report.Tasks = r.sortedRuns()
	r.report.Updated = r.opts.Now()
	data, err := json.MarshalIndent(r.report, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(r.base, 0o700); err != nil {
		return
	}
	tmp := filepath.Join(r.base, "status.json.tmp")
	if os.WriteFile(tmp, append(data, '\n'), 0o600) == nil {
		_ = os.Rename(tmp, filepath.Join(r.base, "status.json"))
	}
}

func (r *runner) lock() (func(), error) {
	if err := os.MkdirAll(r.base, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(r.base, "run.lock")
	if data, err := os.ReadFile(path); err == nil { //nolint:gosec // G304: SeniorKit's own lock file
		if pid, _ := strconv.Atoi(strings.TrimSpace(string(data))); pid != os.Getpid() && alive(pid) {
			return nil, fmt.Errorf("a run is already going (process %d); see `seniorkit run --status`", pid)
		}
	}
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return nil, err
	}
	return func() { _ = os.Remove(path) }, nil
}

// LoadReport reads the last run's status for the project whose run
// directory is base.
func LoadReport(base string) (*Report, error) {
	data, err := os.ReadFile(filepath.Join(base, "status.json")) //nolint:gosec // G304: SeniorKit's own status file
	if err != nil {
		return nil, err
	}
	var rep Report
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, err
	}
	for _, t := range rep.Tasks {
		t.num, _ = strconv.Atoi(strings.TrimPrefix(t.ID, "T-"))
	}
	return &rep, nil
}

// StatusOf returns the last run's status for the project in dir.
func StatusOf(ctx context.Context, opts Options) (*Report, error) {
	r, err := newRunner(ctx, opts)
	if err != nil {
		return nil, err
	}
	rep, err := LoadReport(r.base)
	if err != nil {
		return nil, errors.New("no run yet in this project")
	}
	rep.Active = rep.Active && alive(rep.PID)
	return rep, nil
}

// ScratchDir is where unattended agents keep logs and scratch files, inside
// their worktree; the repository's local exclude file ignores it.
const ScratchDir = ".seniorkit-tmp"

// buildPrompt starts /seniorkit:build for one task, unattended.
func buildPrompt(a Agent, t Task, decision string, port int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", a.BuildCommand(t.ID))
	b.WriteString("This task runs unattended, in its own git worktree, in parallel with other tasks; `seniorkit run` started it and merges it when you finish. ")
	b.WriteString("The user already agreed to start it: do not ask to start, and do not ask questions you can answer from the plan, docs/business.md, or the code.\n")
	if decision != "" {
		fmt.Fprintf(&b, "Decisions the user made up front: %s\n", decision)
	}
	if port > 0 {
		fmt.Fprintf(&b, "PORT=%d is already set in your environment, so start any dev server with the plain command (for example `npm run dev`, in the background) without putting `PORT=` in front: the unattended permissions only allow commands that start with the tool's name. Test the app at http://localhost:%d and stop every process you started before you finish.\n", port, port)
	}
	if a.Name() == "codex" {
		fmt.Fprintf(&b, "You run in Codex's sandbox: you can write this folder, git, and the package caches, and use the network. "+
			"Start a dev server in the background with its output in `%s/` (for example `npm run dev > %s/dev.log 2>&1 &`, then note its process id), "+
			"write logs and scratch files only under `%s/` in this folder (git ignores it), stop what you started by its process id (`kill <pid>`), never with `pkill`, which could stop the user's own programs, "+
			"and pass these rules on to every agent you spawn, including qa-engineer.\n", ScratchDir, ScratchDir, ScratchDir)
	} else {
		fmt.Fprintf(&b, "Unattended commands are allowed only when each one starts with an allowed tool, so: run one simple command per Bash call (no loops, `;` chains, or `&`), "+
			"keep a dev server running with the Bash tool's background option, write logs and scratch files only under `%s/` in this folder (git ignores it) and never in /tmp, stop what you started by its process id (`kill <pid>`), never with `pkill`, which could stop the user's own programs, "+
			"and pass these command rules on to every agent you brief, including qa-engineer.\n", ScratchDir)
	}
	b.WriteString("Never push, and change only this task's files. ")
	b.WriteString("If a decision only the user can make is still open (a business rule, a new package or paid service, an account or key), stop without guessing and end your reply with one line: `NEEDS-DECISION: <the question, with your recommended answer>`.")
	return b.String()
}

// withPort also allows the runtime commands prefixed with this session's
// PORT, the form agents often write to start a dev server.
func withPort(tools []string, port int) []string {
	out := slices.Clone(tools)
	for _, t := range tools {
		cmd, ok := strings.CutPrefix(t, "Bash(")
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(cmd, ":")
		switch name {
		case "npm", "npx", "pnpm", "yarn", "bun", "node", "go", "python", "python3", "uv", "poetry", "pdm", "pipenv":
			out = append(out, fmt.Sprintf("Bash(PORT=%d %s:*)", port, name))
		}
	}
	return out
}

// allowedTools are the tools the unattended sessions may use without a
// prompt: editing files, the agents, the package manager and the project's
// checks, local git without push, and fetching docs. The SeniorKit hooks
// still block secrets and failing checks on every commit.
func allowedTools(scopes []detect.Workspace) []string {
	tools := []string{"Read", "Glob", "Grep", "Edit", "Write", "Skill", "Agent", "Task", "TodoWrite", "WebSearch", "WebFetch",
		"Bash(seniorkit:*)", "Bash(git status:*)", "Bash(git diff:*)", "Bash(git log:*)", "Bash(git show:*)",
		"Bash(git rev-parse:*)", "Bash(git add:*)", "Bash(git commit:*)", "Bash(git revert:*)",
		"Bash(ls:*)", "Bash(cat:*)", "Bash(mkdir:*)", "Bash(curl:*)", "Bash(lsof:*)", "Bash(kill:*)", "Bash(sleep:*)",
		// Read-only helpers agents pipe into; nothing here writes or deletes.
		"Bash(head:*)", "Bash(tail:*)", "Bash(grep:*)", "Bash(wc:*)", "Bash(sort:*)", "Bash(uniq:*)", "Bash(echo:*)",
		"Bash(printf:*)", "Bash(diff:*)", "Bash(pwd:*)", "Bash(which:*)", "Bash(test:*)"}
	add := func(t ...string) {
		for _, x := range t {
			if !slices.Contains(tools, x) {
				tools = append(tools, x)
			}
		}
	}
	for _, w := range scopes {
		f := w.Facets
		switch {
		case f.Has("language", "typescript"):
			add("Bash(npm:*)", "Bash(npx:*)", "Bash(node:*)")
			for _, pm := range []string{"pnpm", "yarn", "bun"} {
				if f.Has("package_manager", pm) {
					add("Bash(" + pm + ":*)")
				}
			}
		case f.Has("language", "go"):
			add("Bash(go:*)", "Bash(gofmt:*)")
			if f.Has("lint", "golangci-lint") {
				add("Bash(golangci-lint:*)")
			}
		case f.Has("language", "python"):
			add("Bash(python:*)", "Bash(python3:*)", "Bash(pytest:*)")
			for _, pm := range []string{"uv", "poetry", "pdm", "pipenv", "pip"} {
				if f.Has("package_manager", pm) {
					add("Bash(" + pm + ":*)")
				}
			}
			for _, l := range []string{"ruff", "mypy"} {
				if f.Has("lint", l) {
					add("Bash(" + l + ":*)")
				}
			}
		}
	}
	return tools
}
