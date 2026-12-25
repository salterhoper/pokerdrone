// Package engine orchestrates per-task autonomous exploration: a planner loop
// plus a pool of worker goroutines, coordinated through the exploration graph.
package engine

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"pokerdrone/agent"
	"pokerdrone/db"
	"pokerdrone/events"
	"pokerdrone/llm"
	"pokerdrone/mcp"
	"pokerdrone/model"
)

const (
	plannerDebounce  = 400 * time.Millisecond
	workerPollEvery  = 2 * time.Second
	maxPlannerRounds = 40 // default safety cap to bound cost/looping
)

// Engine owns all running task managers.
type Engine struct {
	store   *db.Store
	bus     *events.Bus
	reg     *llm.Registry
	ts      *agent.ToolSet
	mcp     *mcp.Manager
	workers int

	mu  sync.Mutex
	mgr map[string]*taskManager
}

func New(store *db.Store, bus *events.Bus, reg *llm.Registry, ts *agent.ToolSet, mcpMgr *mcp.Manager, workers int) *Engine {
	if workers < 1 {
		workers = 1
	}
	return &Engine{store: store, bus: bus, reg: reg, ts: ts, mcp: mcpMgr, workers: workers, mgr: map[string]*taskManager{}}
}

// SyncMCP reconciles the MCP manager with the servers stored in the DB. Call it
// at startup and whenever MCP configuration changes.
func (e *Engine) SyncMCP(ctx context.Context) {
	if e.mcp == nil {
		return
	}
	servers, err := e.store.ListMCPServers(ctx)
	if err != nil {
		log.Printf("engine: list mcp servers: %v", err)
		return
	}
	e.mcp.Sync(ctx, servers)
}

// optsFor builds the per-run agent options for a role: task-level settings merged
// with any enabled agent override for that role.
func (e *Engine) optsFor(role string, autonomous bool, st model.TaskSettings) agent.RunOpts {
	o := agent.RunOpts{
		Autonomous: autonomous,
		Model:      st.Model,
		Skills:     st.Skills,
		MCPServers: st.MCPServers,
	}
	if a, ok := e.store.EnabledAgentForRole(context.Background(), role); ok {
		if a.Model != "" {
			o.Model = a.Model
		}
		o.SystemExtra = a.SystemPrompt
	}
	return o
}

// ResumeAll re-attaches to tasks that were running/pending when the server stopped.
func (e *Engine) ResumeAll(ctx context.Context) {
	tasks, err := e.store.ListResumableTasks(ctx)
	if err != nil {
		log.Printf("engine resume: %v", err)
		return
	}
	for _, t := range tasks {
		if err := e.StartTask(t.ID); err != nil {
			log.Printf("engine resume task %s: %v", t.ID, err)
		}
	}
}

// StartTask begins (or resumes) autonomous work on a task.
func (e *Engine) StartTask(taskID string) error {
	e.mu.Lock()
	if _, ok := e.mgr[taskID]; ok {
		e.mu.Unlock()
		return nil // already running
	}
	task, err := e.store.GetTask(context.Background(), taskID)
	if err != nil {
		e.mu.Unlock()
		return err
	}
	workers := e.workers
	if task.Settings.Workers > 0 {
		workers = task.Settings.Workers
	}
	maxRounds := maxPlannerRounds
	if task.Settings.MaxRounds > 0 {
		maxRounds = task.Settings.MaxRounds
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &taskManager{
		e: e, taskID: taskID, projectID: task.ProjectID, goal: task.Goal,
		autonomous: task.Autonomous, settings: task.Settings,
		workers: workers, maxRounds: maxRounds,
		ctx: ctx, cancel: cancel,
		wakeCh: make(chan struct{}, 1), workCh: make(chan struct{}, workers),
	}
	e.mgr[taskID] = m
	e.mu.Unlock()

	// Ensure MCP servers are connected before the task runs.
	e.SyncMCP(ctx)

	_ = e.store.UpdateTaskStatus(ctx, taskID, model.TaskRunning)
	e.bus.Emit(taskID, "status", "task started", nil)
	go m.run()
	return nil
}

// Workers returns the configured worker-pool size for new tasks.
func (e *Engine) Workers() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.workers
}

// SetWorkers changes the pool size used by tasks started from now on.
func (e *Engine) SetWorkers(n int) {
	if n < 1 {
		n = 1
	}
	e.mu.Lock()
	e.workers = n
	e.mu.Unlock()
}

func (e *Engine) remove(taskID string) {
	e.mu.Lock()
	delete(e.mgr, taskID)
	e.mu.Unlock()
}

func (e *Engine) manager(taskID string) *taskManager {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.mgr[taskID]
}

// Pause halts planning/claiming without tearing down the task.
func (e *Engine) Pause(taskID string) {
	if m := e.manager(taskID); m != nil {
		atomic.StoreInt32(&m.paused, 1)
		_ = e.store.UpdateTaskStatus(context.Background(), taskID, model.TaskPaused)
		e.bus.Emit(taskID, "status", "paused", nil)
	}
}

// Resume continues a paused task, or starts one that is not currently managed.
func (e *Engine) Resume(taskID string) error {
	if m := e.manager(taskID); m != nil {
		atomic.StoreInt32(&m.paused, 0)
		_ = e.store.UpdateTaskStatus(context.Background(), taskID, model.TaskRunning)
		e.bus.Emit(taskID, "status", "resumed", nil)
		m.wake()
		m.signalWorkers()
		return nil
	}
	return e.StartTask(taskID)
}

// Wake nudges the planner for a task (e.g., after an approval decision).
func (e *Engine) Wake(taskID string) {
	if m := e.manager(taskID); m != nil {
		m.wake()
		m.signalWorkers()
	}
}

// Stop cancels a running task.
func (e *Engine) Stop(taskID string) {
	if m := e.manager(taskID); m != nil {
		m.finish(model.TaskPaused, "stopped")
	}
}

// taskManager runs one task's planner loop and worker pool.
type taskManager struct {
	e         *Engine
	taskID    string
	projectID string
	goal      string

	autonomous bool
	settings   model.TaskSettings
	workers    int
	maxRounds  int

	ctx    context.Context
	cancel context.CancelFunc

	wakeCh chan struct{}
	workCh chan struct{}

	paused int32
	active int32 // workers currently executing an intent
	once   sync.Once
}

func (m *taskManager) isPaused() bool { return atomic.LoadInt32(&m.paused) == 1 }

func (m *taskManager) wake() {
	select {
	case m.wakeCh <- struct{}{}:
	default:
	}
}

func (m *taskManager) signalWorkers() {
	for i := 0; i < m.workers; i++ {
		select {
		case m.workCh <- struct{}{}:
		default:
		}
	}
}

func (m *taskManager) run() {
	defer m.e.remove(m.taskID)

	// Phase 1: goals agent extracts scope + seed assets.
	if err := m.e.ts.RunGoals(m.ctx, m.e.reg.Provider(), m.taskID, m.projectID,
		m.e.optsFor("goals", m.autonomous, m.settings)); err != nil {
		m.e.bus.Emit(m.taskID, "log", "goals error: "+err.Error(), nil)
	}

	// Start worker pool.
	var wg sync.WaitGroup
	for i := 0; i < m.workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			m.workerLoop(id)
		}(i)
	}

	// Planner loop runs in this goroutine.
	m.plannerLoop()

	m.cancel()
	wg.Wait()
}

func (m *taskManager) plannerLoop() {
	m.wake() // initial round
	rounds := 0
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-m.wakeCh:
		}
		if m.isPaused() {
			continue
		}
		// Debounce a burst of wakes into one planning round.
		time.Sleep(plannerDebounce)
		drain(m.wakeCh)
		if m.isPaused() || m.ctx.Err() != nil {
			continue
		}

		rounds++
		if rounds > m.maxRounds {
			m.finish(model.TaskDone, "stopped: planner round limit reached")
			return
		}

		before, _ := m.e.store.CountOpenIntents(m.ctx, m.taskID)
		proven, err := m.e.ts.RunPlanner(m.ctx, m.e.reg.Provider(), m.taskID, m.projectID,
			m.e.optsFor("planner", m.autonomous, m.settings))
		if err != nil {
			m.e.bus.Emit(m.taskID, "log", "planner error: "+err.Error(), nil)
		}
		if proven {
			m.finish(model.TaskDone, "goal proven")
			return
		}
		after, _ := m.e.store.CountOpenIntents(m.ctx, m.taskID)
		m.signalWorkers()

		// Convergence: planner added nothing, nothing open, no workers busy.
		if after <= before && after == 0 && atomic.LoadInt32(&m.active) == 0 {
			// Settle briefly in case a worker is mid-write, then confirm.
			time.Sleep(500 * time.Millisecond)
			open, _ := m.e.store.CountOpenIntents(m.ctx, m.taskID)
			if open == 0 && atomic.LoadInt32(&m.active) == 0 && len(m.wakeCh) == 0 {
				if done, _ := m.e.store.HasProof(m.ctx, m.taskID); done {
					m.finish(model.TaskDone, "goal proven")
				} else {
					m.finish(model.TaskDone, "converged: no further in-scope directions")
				}
				return
			}
		}
	}
}

func (m *taskManager) workerLoop(id int) {
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-m.workCh:
		case <-time.After(workerPollEvery):
		}
		if m.isPaused() || m.ctx.Err() != nil {
			continue
		}
		intent, err := m.e.store.ClaimNextIntent(m.ctx, m.taskID)
		if err == db.ErrNotFound {
			continue
		}
		if err != nil {
			m.e.bus.Emit(m.taskID, "log", "claim error: "+err.Error(), nil)
			continue
		}

		atomic.AddInt32(&m.active, 1)
		m.e.bus.Emit(m.taskID, "worker", "claimed intent: "+intent.Title,
			map[string]any{"worker_id": workerID(id), "intent_id": intent.ID})
		proven, werr := m.e.ts.RunWorker(m.ctx, m.e.reg.Provider(), m.taskID, m.projectID, workerID(id), intent,
			m.e.optsFor("worker", m.autonomous, m.settings))
		atomic.AddInt32(&m.active, -1)
		if werr != nil && m.ctx.Err() == nil {
			m.e.bus.Emit(m.taskID, "log", "worker error: "+werr.Error(), nil)
		}
		if proven {
			m.finish(model.TaskDone, "goal proven")
			return
		}
		m.wake() // re-plan after new facts
	}
}

func (m *taskManager) finish(status, reason string) {
	m.once.Do(func() {
		_ = m.e.store.UpdateTaskStatus(context.Background(), m.taskID, status)
		m.e.bus.Emit(m.taskID, "status", reason, map[string]any{"status": status})
		m.cancel()
	})
}

func drain(ch chan struct{}) {
	for {
		select {
		case <-ch:
		default:
			return
		}
	}
}

func workerID(i int) string { return "worker-" + string(rune('A'+i)) }
