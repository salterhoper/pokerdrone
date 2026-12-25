// Package model holds the core domain types shared across the server. They
// mirror PokerDrone's two-graph design: a per-project Asset graph and a
// per-task Exploration graph linked by anchors.
package model

import "time"

// Asset node types (asset graph).
const (
	AssetRootDomain = "root_domain"
	AssetSubdomain  = "subdomain"
	AssetIP         = "ip"
	AssetService    = "service"
	AssetApp        = "app"
	AssetEndpoint   = "endpoint"
)

// Exploration node types (exploration graph).
const (
	NodeGoal    = "goal"
	NodeIntent  = "intent"
	NodeFact    = "fact"
	NodeFinding = "finding"
	NodeHint    = "hint"
)

// Exploration edge kinds.
const (
	EdgeSpawns      = "spawns"
	EdgeDerivedFrom = "derived_from"
	EdgeYields      = "yields"
	EdgeProves      = "proves"
)

// Intent / task lifecycle states.
const (
	IntentPending = "pending"
	IntentClaimed = "claimed"
	IntentDone    = "done"

	TaskPending = "pending"
	TaskRunning = "running"
	TaskPaused  = "paused"
	TaskDone    = "done"
	TaskFailed  = "failed"
)

// Scope rule kinds.
const (
	ScopeAllow = "allow"
	ScopeBlock = "block"
)

// Approval states.
const (
	ApprovalPending  = "pending"
	ApprovalApproved = "approved"
	ApprovalDenied   = "denied"
)

// User is an operator account.
type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
}

// Project groups assets and tasks.
type Project struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// Asset is a node in the per-project asset graph.
type Asset struct {
	ID        string         `json:"id"`
	ProjectID string         `json:"project_id"`
	Type      string         `json:"type"`
	Value     string         `json:"value"`
	Meta      map[string]any `json:"meta,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

// Task is a scoped autonomous exploration run.
type Task struct {
	ID         string       `json:"id"`
	ProjectID  string       `json:"project_id"`
	Goal       string       `json:"goal"`
	Status     string       `json:"status"`
	Authorized bool         `json:"authorized"`
	Autonomous bool         `json:"autonomous"` // when true, scope/destructive gates auto-approve
	Settings   TaskSettings `json:"settings"`
	CreatedAt  time.Time    `json:"created_at"`
	UpdatedAt  time.Time    `json:"updated_at"`
}

// TaskSettings are per-task knobs that override engine defaults.
type TaskSettings struct {
	Workers    int      `json:"workers,omitempty"`     // worker-pool size for this task
	MaxRounds  int      `json:"max_rounds,omitempty"`  // planner round cap (0 = engine default)
	Model      string   `json:"model,omitempty"`       // model override for all roles on this task
	Skills     []string `json:"skills,omitempty"`      // skill names to preload (empty = all enabled)
	MCPServers []string `json:"mcp_servers,omitempty"` // mcp server names to enable (empty = all enabled)
}

// Agent is a configurable role instance the engine runs. role is the base
// behaviour (goals|planner|worker); model and system_prompt optionally override
// the defaults for that role.
type Agent struct {
	ID           string    `json:"id"`
	Role         string    `json:"role"`
	Name         string    `json:"name"`
	Model        string    `json:"model"`         // optional per-agent model override
	SystemPrompt string    `json:"system_prompt"` // optional extra instructions appended to the role prompt
	Enabled      bool      `json:"enabled"`
	CreatedAt    time.Time `json:"created_at"`
}

// MCP transport kinds.
const (
	MCPTransportHTTP  = "http"  // streamable HTTP / JSON-RPC over POST
	MCPTransportStdio = "stdio" // local subprocess, newline-delimited JSON-RPC
)

// MCPServer is a configured Model Context Protocol server whose tools the
// worker agents may call.
type MCPServer struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Transport string            `json:"transport"` // http | stdio
	URL       string            `json:"url"`       // for http
	Command   string            `json:"command"`   // for stdio
	Args      []string          `json:"args"`      // for stdio
	Headers   map[string]string `json:"headers"`   // http auth/session headers
	Enabled   bool              `json:"enabled"`
	CreatedAt time.Time         `json:"created_at"`
}

// Skill is a reusable instruction snippet injected into agent reasoning.
type Skill struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Trigger     string    `json:"trigger"` // optional keyword hint
	Content     string    `json:"content"` // the instructions the agent follows
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
}

// DeviceToken is a registered push target (FCM registration token).
type DeviceToken struct {
	Token     string    `json:"token"`
	Platform  string    `json:"platform"`
	CreatedAt time.Time `json:"created_at"`
}

// ScopeRule gates what the engine may touch and record for a task.
type ScopeRule struct {
	ID      string `json:"id"`
	TaskID  string `json:"task_id"`
	Kind    string `json:"kind"`    // allow | block
	Pattern string `json:"pattern"` // domain/host/CIDR-ish pattern
}

// ExplorationNode is a node in the per-task exploration graph.
type ExplorationNode struct {
	ID        string         `json:"id"`
	TaskID    string         `json:"task_id"`
	Type      string         `json:"type"`
	Status    string         `json:"status"`
	Title     string         `json:"title"`
	Content   map[string]any `json:"content,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

// ExplorationEdge connects two exploration nodes.
type ExplorationEdge struct {
	ID     string `json:"id"`
	TaskID string `json:"task_id"`
	Src    string `json:"src"`
	Dst    string `json:"dst"`
	Kind   string `json:"kind"`
}

// Anchor links an exploration node to an asset (cross-graph reference).
type Anchor struct {
	ID      string `json:"id"`
	TaskID  string `json:"task_id"`
	NodeID  string `json:"node_id"`
	AssetID string `json:"asset_id"`
}

// WorkerStep is one recorded execution step by a worker.
type WorkerStep struct {
	ID        string    `json:"id"`
	TaskID    string    `json:"task_id"`
	IntentID  string    `json:"intent_id"`
	WorkerID  string    `json:"worker_id"`
	StepNo    int       `json:"step_no"`
	Tool      string    `json:"tool"`
	Input     string    `json:"input"`
	Output    string    `json:"output"`
	CreatedAt time.Time `json:"created_at"`
}

// Approval is a human-in-the-loop gate for an out-of-scope or destructive action.
type Approval struct {
	ID        string     `json:"id"`
	TaskID    string     `json:"task_id"`
	IntentID  string     `json:"intent_id"`
	Tool      string     `json:"tool"`
	Command   string     `json:"command"`
	Reason    string     `json:"reason"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	DecidedAt *time.Time `json:"decided_at,omitempty"`
}
