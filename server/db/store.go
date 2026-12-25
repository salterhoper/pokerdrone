// Package db is the PostgreSQL persistence layer (pgx v5). It owns both graphs
// and applies the embedded schema idempotently on open.
package db

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pokerdrone/model"
)

//go:embed schema.sql
var schemaSQL string

// ErrNotFound is returned when a lookup matches no row.
var ErrNotFound = errors.New("not found")

// Store wraps a pgx connection pool.
type Store struct {
	pool *pgxpool.Pool
}

// Open connects to PostgreSQL, verifies the connection, and applies the schema.
func Open(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("pgx pool: %w", err)
	}
	// Retry ping briefly so docker-compose startup ordering is forgiving.
	var pingErr error
	for i := 0; i < 30; i++ {
		if pingErr = pool.Ping(ctx); pingErr == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if pingErr != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", pingErr)
	}
	if _, err := pool.Exec(ctx, schemaSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return &Store{pool: pool}, nil
}

// Close releases the pool.
func (s *Store) Close() { s.pool.Close() }

func newID() string { return uuid.NewString() }

func jsonb(m map[string]any) ([]byte, error) {
	if m == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(m)
}

// ---------- Users ----------

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) CreateUser(ctx context.Context, username, hash, role string) (model.User, error) {
	u := model.User{ID: newID(), Username: username, PasswordHash: hash, Role: role}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO users (id, username, password_hash, role) VALUES ($1,$2,$3,$4) RETURNING created_at`,
		u.ID, u.Username, u.PasswordHash, u.Role).Scan(&u.CreatedAt)
	return u, err
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (model.User, error) {
	var u model.User
	err := s.pool.QueryRow(ctx,
		`SELECT id, username, password_hash, role, created_at FROM users WHERE username=$1`, username).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

// ---------- Projects ----------

func (s *Store) CreateProject(ctx context.Context, name string) (model.Project, error) {
	p := model.Project{ID: newID(), Name: name}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO projects (id, name) VALUES ($1,$2) RETURNING created_at`, p.ID, p.Name).
		Scan(&p.CreatedAt)
	return p, err
}

func (s *Store) ListProjects(ctx context.Context) ([]model.Project, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, created_at FROM projects ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Project
	for rows.Next() {
		var p model.Project
		if err := rows.Scan(&p.ID, &p.Name, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetProject(ctx context.Context, id string) (model.Project, error) {
	var p model.Project
	err := s.pool.QueryRow(ctx, `SELECT id, name, created_at FROM projects WHERE id=$1`, id).
		Scan(&p.ID, &p.Name, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// GetOrCreateDefaultProject ensures a single "default" project exists.
func (s *Store) GetOrCreateDefaultProject(ctx context.Context) (model.Project, error) {
	var p model.Project
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, created_at FROM projects WHERE name='default'`).
		Scan(&p.ID, &p.Name, &p.CreatedAt)
	if err == nil {
		return p, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return p, err
	}
	return s.CreateProject(ctx, "default")
}

// ---------- Assets ----------

// InsertAsset upserts by (project_id, type, value) and returns the row.
func (s *Store) InsertAsset(ctx context.Context, projectID, typ, value string, meta map[string]any) (model.Asset, error) {
	a := model.Asset{ID: newID(), ProjectID: projectID, Type: typ, Value: value, Meta: meta}
	mb, err := jsonb(meta)
	if err != nil {
		return a, err
	}
	var raw []byte
	err = s.pool.QueryRow(ctx,
		`INSERT INTO assets (id, project_id, type, value, meta)
		 VALUES ($1,$2,$3,$4,$5)
		 ON CONFLICT (project_id, type, value)
		 DO UPDATE SET meta = assets.meta || EXCLUDED.meta
		 RETURNING id, meta, created_at`,
		a.ID, projectID, typ, value, mb).Scan(&a.ID, &raw, &a.CreatedAt)
	if err != nil {
		return a, err
	}
	_ = json.Unmarshal(raw, &a.Meta)
	return a, nil
}

func scanAsset(rows pgx.Rows) (model.Asset, error) {
	var a model.Asset
	var raw []byte
	if err := rows.Scan(&a.ID, &a.ProjectID, &a.Type, &a.Value, &raw, &a.CreatedAt); err != nil {
		return a, err
	}
	_ = json.Unmarshal(raw, &a.Meta)
	return a, nil
}

func (s *Store) ListAssetsByProject(ctx context.Context, projectID string) ([]model.Asset, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, project_id, type, value, meta, created_at FROM assets WHERE project_id=$1 ORDER BY created_at`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Asset
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListAssetsByTask returns assets anchored to any exploration node in the task.
func (s *Store) ListAssetsByTask(ctx context.Context, taskID string) ([]model.Asset, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT a.id, a.project_id, a.type, a.value, a.meta, a.created_at
		 FROM assets a JOIN anchors an ON an.asset_id = a.id
		 WHERE an.task_id=$1 ORDER BY a.created_at`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Asset
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---------- Tasks ----------

const taskCols = `id, project_id, goal, status, authorized, autonomous, settings, created_at, updated_at`

func scanTask(row pgx.Row) (model.Task, error) {
	var t model.Task
	var raw []byte
	err := row.Scan(&t.ID, &t.ProjectID, &t.Goal, &t.Status, &t.Authorized, &t.Autonomous, &raw, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return t, err
	}
	_ = json.Unmarshal(raw, &t.Settings)
	return t, nil
}

func (s *Store) CreateTask(ctx context.Context, projectID, goal string, authorized, autonomous bool, settings model.TaskSettings) (model.Task, error) {
	t := model.Task{ID: newID(), ProjectID: projectID, Goal: goal, Status: model.TaskPending,
		Authorized: authorized, Autonomous: autonomous, Settings: settings}
	sb, _ := json.Marshal(settings)
	err := s.pool.QueryRow(ctx,
		`INSERT INTO tasks (id, project_id, goal, status, authorized, autonomous, settings)
		 VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING created_at, updated_at`,
		t.ID, projectID, goal, t.Status, authorized, autonomous, sb).Scan(&t.CreatedAt, &t.UpdatedAt)
	return t, err
}

func (s *Store) GetTask(ctx context.Context, id string) (model.Task, error) {
	t, err := scanTask(s.pool.QueryRow(ctx, `SELECT `+taskCols+` FROM tasks WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

func (s *Store) ListTasks(ctx context.Context) ([]model.Task, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+taskCols+` FROM tasks ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// UpdateTaskSettings replaces a task's autonomous flag and settings blob.
func (s *Store) UpdateTaskSettings(ctx context.Context, id string, autonomous bool, settings model.TaskSettings) error {
	sb, _ := json.Marshal(settings)
	ct, err := s.pool.Exec(ctx,
		`UPDATE tasks SET autonomous=$2, settings=$3, updated_at=now() WHERE id=$1`, id, autonomous, sb)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateTaskStatus(ctx context.Context, id, status string) error {
	ct, err := s.pool.Exec(ctx, `UPDATE tasks SET status=$2, updated_at=now() WHERE id=$1`, id, status)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListResumableTasks returns tasks that were mid-flight (running/paused) so the
// engine can re-attach on startup.
func (s *Store) ListResumableTasks(ctx context.Context) ([]model.Task, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+taskCols+` FROM tasks WHERE status IN ('running','pending') ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ---------- Scope ----------

func (s *Store) AddScopeRule(ctx context.Context, taskID, kind, pattern string) (model.ScopeRule, error) {
	r := model.ScopeRule{ID: newID(), TaskID: taskID, Kind: kind, Pattern: pattern}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO task_scope (id, task_id, kind, pattern) VALUES ($1,$2,$3,$4)`,
		r.ID, taskID, kind, pattern)
	return r, err
}

func (s *Store) ListScopeRules(ctx context.Context, taskID string) ([]model.ScopeRule, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, task_id, kind, pattern FROM task_scope WHERE task_id=$1`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ScopeRule
	for rows.Next() {
		var r model.ScopeRule
		if err := rows.Scan(&r.ID, &r.TaskID, &r.Kind, &r.Pattern); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---------- Exploration nodes ----------

func (s *Store) CreateNode(ctx context.Context, taskID, typ, status, title string, content map[string]any) (model.ExplorationNode, error) {
	n := model.ExplorationNode{ID: newID(), TaskID: taskID, Type: typ, Status: status, Title: title, Content: content}
	cb, err := jsonb(content)
	if err != nil {
		return n, err
	}
	err = s.pool.QueryRow(ctx,
		`INSERT INTO exploration_nodes (id, task_id, type, status, title, content)
		 VALUES ($1,$2,$3,$4,$5,$6) RETURNING created_at`,
		n.ID, taskID, typ, status, title, cb).Scan(&n.CreatedAt)
	return n, err
}

func scanNode(row pgx.Row) (model.ExplorationNode, error) {
	var n model.ExplorationNode
	var raw []byte
	err := row.Scan(&n.ID, &n.TaskID, &n.Type, &n.Status, &n.Title, &raw, &n.CreatedAt)
	if err != nil {
		return n, err
	}
	_ = json.Unmarshal(raw, &n.Content)
	return n, nil
}

func (s *Store) GetNode(ctx context.Context, id string) (model.ExplorationNode, error) {
	n, err := scanNode(s.pool.QueryRow(ctx,
		`SELECT id, task_id, type, status, title, content, created_at FROM exploration_nodes WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return n, ErrNotFound
	}
	return n, err
}

func (s *Store) ListNodes(ctx context.Context, taskID string) ([]model.ExplorationNode, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, task_id, type, status, title, content, created_at FROM exploration_nodes WHERE task_id=$1 ORDER BY created_at`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ExplorationNode
	for rows.Next() {
		var n model.ExplorationNode
		var raw []byte
		if err := rows.Scan(&n.ID, &n.TaskID, &n.Type, &n.Status, &n.Title, &raw, &n.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &n.Content)
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) UpdateNodeStatus(ctx context.Context, id, status string) error {
	_, err := s.pool.Exec(ctx, `UPDATE exploration_nodes SET status=$2 WHERE id=$1`, id, status)
	return err
}

// ClaimNextIntent atomically claims one pending intent node for a worker using
// SELECT ... FOR UPDATE SKIP LOCKED. Returns ErrNotFound if none are available.
func (s *Store) ClaimNextIntent(ctx context.Context, taskID string) (model.ExplorationNode, error) {
	var n model.ExplorationNode
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return n, err
	}
	defer tx.Rollback(ctx)

	var id string
	err = tx.QueryRow(ctx,
		`SELECT id FROM exploration_nodes
		 WHERE task_id=$1 AND type='intent' AND status='pending'
		 ORDER BY created_at
		 FOR UPDATE SKIP LOCKED LIMIT 1`, taskID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return n, ErrNotFound
	}
	if err != nil {
		return n, err
	}
	n, err = scanNode(tx.QueryRow(ctx,
		`UPDATE exploration_nodes SET status='claimed' WHERE id=$1
		 RETURNING id, task_id, type, status, title, content, created_at`, id))
	if err != nil {
		return n, err
	}
	return n, tx.Commit(ctx)
}

// CountOpenIntents returns the number of pending or claimed intents in a task.
func (s *Store) CountOpenIntents(ctx context.Context, taskID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM exploration_nodes WHERE task_id=$1 AND type='intent' AND status IN ('pending','claimed')`, taskID).Scan(&n)
	return n, err
}

// HasProof reports whether a finding node with status 'proved' exists.
func (s *Store) HasProof(ctx context.Context, taskID string) (bool, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM exploration_nodes WHERE task_id=$1 AND type='finding' AND status='proved'`, taskID).Scan(&n)
	return n > 0, err
}

// ---------- Edges & anchors ----------

func (s *Store) CreateEdge(ctx context.Context, taskID, src, dst, kind string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO exploration_edges (id, task_id, src, dst, kind) VALUES ($1,$2,$3,$4,$5)`,
		newID(), taskID, src, dst, kind)
	return err
}

func (s *Store) ListEdges(ctx context.Context, taskID string) ([]model.ExplorationEdge, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, task_id, src, dst, kind FROM exploration_edges WHERE task_id=$1`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ExplorationEdge
	for rows.Next() {
		var e model.ExplorationEdge
		if err := rows.Scan(&e.ID, &e.TaskID, &e.Src, &e.Dst, &e.Kind); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CreateAnchor(ctx context.Context, taskID, nodeID, assetID string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO anchors (id, task_id, node_id, asset_id) VALUES ($1,$2,$3,$4)
		 ON CONFLICT (node_id, asset_id) DO NOTHING`,
		newID(), taskID, nodeID, assetID)
	return err
}

// ---------- Worker steps ----------

func (s *Store) NextStepNo(ctx context.Context, taskID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(max(step_no),0)+1 FROM worker_steps WHERE task_id=$1`, taskID).Scan(&n)
	return n, err
}

func (s *Store) AddWorkerStep(ctx context.Context, st model.WorkerStep) (model.WorkerStep, error) {
	st.ID = newID()
	err := s.pool.QueryRow(ctx,
		`INSERT INTO worker_steps (id, task_id, intent_id, worker_id, step_no, tool, input, output)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING created_at`,
		st.ID, st.TaskID, nullable(st.IntentID), st.WorkerID, st.StepNo, st.Tool, st.Input, st.Output).
		Scan(&st.CreatedAt)
	return st, err
}

func (s *Store) ListStepsByTask(ctx context.Context, taskID string) ([]model.WorkerStep, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, task_id, coalesce(intent_id::text,''), worker_id, step_no, tool, input, output, created_at
		 FROM worker_steps WHERE task_id=$1 ORDER BY step_no`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSteps(rows)
}

// SearchSteps finds steps in a task matching a query, optionally excluding one
// intent (so a worker can search peers without seeing itself).
func (s *Store) SearchSteps(ctx context.Context, taskID, query, excludeIntent string) ([]model.WorkerStep, error) {
	like := "%" + strings.ToLower(query) + "%"
	rows, err := s.pool.Query(ctx,
		`SELECT id, task_id, coalesce(intent_id::text,''), worker_id, step_no, tool, input, output, created_at
		 FROM worker_steps
		 WHERE task_id=$1
		   AND (lower(input) LIKE $2 OR lower(output) LIKE $2 OR lower(tool) LIKE $2)
		   AND ($3='' OR intent_id IS NULL OR intent_id::text <> $3)
		 ORDER BY step_no LIMIT 50`, taskID, like, excludeIntent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSteps(rows)
}

func scanSteps(rows pgx.Rows) ([]model.WorkerStep, error) {
	var out []model.WorkerStep
	for rows.Next() {
		var st model.WorkerStep
		if err := rows.Scan(&st.ID, &st.TaskID, &st.IntentID, &st.WorkerID, &st.StepNo, &st.Tool, &st.Input, &st.Output, &st.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// ---------- Approvals ----------

func (s *Store) CreateApproval(ctx context.Context, taskID, intentID, tool, command, reason string) (model.Approval, error) {
	a := model.Approval{ID: newID(), TaskID: taskID, IntentID: intentID, Tool: tool, Command: command, Reason: reason, Status: model.ApprovalPending}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO approvals (id, task_id, intent_id, tool, command, reason, status)
		 VALUES ($1,$2,$3,$4,$5,$6,'pending') RETURNING created_at`,
		a.ID, taskID, nullable(intentID), tool, command, reason).Scan(&a.CreatedAt)
	return a, err
}

func (s *Store) GetApproval(ctx context.Context, id string) (model.Approval, error) {
	var a model.Approval
	err := s.pool.QueryRow(ctx,
		`SELECT id, task_id, coalesce(intent_id::text,''), tool, command, reason, status, created_at, decided_at
		 FROM approvals WHERE id=$1`, id).
		Scan(&a.ID, &a.TaskID, &a.IntentID, &a.Tool, &a.Command, &a.Reason, &a.Status, &a.CreatedAt, &a.DecidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

func (s *Store) ListApprovals(ctx context.Context, taskID, status string) ([]model.Approval, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, task_id, coalesce(intent_id::text,''), tool, command, reason, status, created_at, decided_at
		 FROM approvals WHERE task_id=$1 AND ($2='' OR status=$2) ORDER BY created_at DESC`, taskID, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Approval
	for rows.Next() {
		var a model.Approval
		if err := rows.Scan(&a.ID, &a.TaskID, &a.IntentID, &a.Tool, &a.Command, &a.Reason, &a.Status, &a.CreatedAt, &a.DecidedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) SetApprovalStatus(ctx context.Context, id, status string) error {
	ct, err := s.pool.Exec(ctx,
		`UPDATE approvals SET status=$2, decided_at=now() WHERE id=$1 AND status='pending'`, id, status)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- App config ----------

func (s *Store) SetConfig(ctx context.Context, key string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx,
		`INSERT INTO app_config (key, value, updated_at) VALUES ($1,$2,now())
		 ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=now()`, key, b)
	return err
}

// GetConfig unmarshals the stored value into dst. Returns ErrNotFound if absent.
func (s *Store) GetConfig(ctx context.Context, key string, dst any) error {
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT value FROM app_config WHERE key=$1`, key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

// ---------- Agents ----------

func (s *Store) CreateAgent(ctx context.Context, a model.Agent) (model.Agent, error) {
	a.ID = newID()
	err := s.pool.QueryRow(ctx,
		`INSERT INTO agents (id, role, name, model, system_prompt, enabled)
		 VALUES ($1,$2,$3,$4,$5,$6) RETURNING created_at`,
		a.ID, a.Role, a.Name, a.Model, a.SystemPrompt, a.Enabled).Scan(&a.CreatedAt)
	return a, err
}

func (s *Store) ListAgents(ctx context.Context) ([]model.Agent, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, role, name, model, system_prompt, enabled, created_at FROM agents ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Agent, 0)
	for rows.Next() {
		var a model.Agent
		if err := rows.Scan(&a.ID, &a.Role, &a.Name, &a.Model, &a.SystemPrompt, &a.Enabled, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) UpdateAgent(ctx context.Context, a model.Agent) error {
	ct, err := s.pool.Exec(ctx,
		`UPDATE agents SET role=$2, name=$3, model=$4, system_prompt=$5, enabled=$6 WHERE id=$1`,
		a.ID, a.Role, a.Name, a.Model, a.SystemPrompt, a.Enabled)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteAgent(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM agents WHERE id=$1`, id)
	return err
}

// EnabledAgentForRole returns the first enabled agent override for a role, if any.
func (s *Store) EnabledAgentForRole(ctx context.Context, role string) (model.Agent, bool) {
	var a model.Agent
	err := s.pool.QueryRow(ctx,
		`SELECT id, role, name, model, system_prompt, enabled, created_at
		 FROM agents WHERE role=$1 AND enabled=true ORDER BY created_at LIMIT 1`, role).
		Scan(&a.ID, &a.Role, &a.Name, &a.Model, &a.SystemPrompt, &a.Enabled, &a.CreatedAt)
	if err != nil {
		return a, false
	}
	return a, true
}

// ---------- MCP servers ----------

func (s *Store) CreateMCPServer(ctx context.Context, m model.MCPServer) (model.MCPServer, error) {
	m.ID = newID()
	args, _ := json.Marshal(m.Args)
	hdr, _ := json.Marshal(m.Headers)
	err := s.pool.QueryRow(ctx,
		`INSERT INTO mcp_servers (id, name, transport, url, command, args, headers, enabled)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING created_at`,
		m.ID, m.Name, m.Transport, m.URL, m.Command, args, hdr, m.Enabled).Scan(&m.CreatedAt)
	return m, err
}

func scanMCP(rows pgx.Rows) (model.MCPServer, error) {
	var m model.MCPServer
	var args, hdr []byte
	if err := rows.Scan(&m.ID, &m.Name, &m.Transport, &m.URL, &m.Command, &args, &hdr, &m.Enabled, &m.CreatedAt); err != nil {
		return m, err
	}
	_ = json.Unmarshal(args, &m.Args)
	_ = json.Unmarshal(hdr, &m.Headers)
	return m, nil
}

func (s *Store) ListMCPServers(ctx context.Context) ([]model.MCPServer, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, transport, url, command, args, headers, enabled, created_at FROM mcp_servers ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.MCPServer, 0)
	for rows.Next() {
		m, err := scanMCP(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) UpdateMCPServer(ctx context.Context, m model.MCPServer) error {
	args, _ := json.Marshal(m.Args)
	hdr, _ := json.Marshal(m.Headers)
	ct, err := s.pool.Exec(ctx,
		`UPDATE mcp_servers SET name=$2, transport=$3, url=$4, command=$5, args=$6, headers=$7, enabled=$8 WHERE id=$1`,
		m.ID, m.Name, m.Transport, m.URL, m.Command, args, hdr, m.Enabled)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteMCPServer(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM mcp_servers WHERE id=$1`, id)
	return err
}

// ---------- Skills ----------

func (s *Store) CreateSkill(ctx context.Context, sk model.Skill) (model.Skill, error) {
	sk.ID = newID()
	err := s.pool.QueryRow(ctx,
		`INSERT INTO skills (id, name, description, trigger, content, enabled)
		 VALUES ($1,$2,$3,$4,$5,$6) RETURNING created_at`,
		sk.ID, sk.Name, sk.Description, sk.Trigger, sk.Content, sk.Enabled).Scan(&sk.CreatedAt)
	return sk, err
}

func (s *Store) ListSkills(ctx context.Context) ([]model.Skill, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, description, trigger, content, enabled, created_at FROM skills ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Skill, 0)
	for rows.Next() {
		var sk model.Skill
		if err := rows.Scan(&sk.ID, &sk.Name, &sk.Description, &sk.Trigger, &sk.Content, &sk.Enabled, &sk.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, sk)
	}
	return out, rows.Err()
}

func (s *Store) UpdateSkill(ctx context.Context, sk model.Skill) error {
	ct, err := s.pool.Exec(ctx,
		`UPDATE skills SET name=$2, description=$3, trigger=$4, content=$5, enabled=$6 WHERE id=$1`,
		sk.ID, sk.Name, sk.Description, sk.Trigger, sk.Content, sk.Enabled)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteSkill(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM skills WHERE id=$1`, id)
	return err
}

// ---------- Device tokens (push) ----------

func (s *Store) UpsertDeviceToken(ctx context.Context, token, platform string) error {
	if platform == "" {
		platform = "android"
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO device_tokens (token, platform) VALUES ($1,$2)
		 ON CONFLICT (token) DO UPDATE SET platform=EXCLUDED.platform, updated_at=now()`, token, platform)
	return err
}

func (s *Store) DeleteDeviceToken(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM device_tokens WHERE token=$1`, token)
	return err
}

func (s *Store) ListDeviceTokens(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT token FROM device_tokens`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// nullable turns an empty string into a nil so UUID columns accept NULL.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
