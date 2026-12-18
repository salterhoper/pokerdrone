-- Pocket Autopilot schema. Applied idempotently on every server start.

CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY,
    username      TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'admin',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS projects (
    id         UUID PRIMARY KEY,
    name       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Asset graph (per project).
CREATE TABLE IF NOT EXISTS assets (
    id         UUID PRIMARY KEY,
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    type       TEXT NOT NULL,
    value      TEXT NOT NULL,
    meta       JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, type, value)
);
CREATE INDEX IF NOT EXISTS idx_assets_project ON assets(project_id);

CREATE TABLE IF NOT EXISTS tasks (
    id         UUID PRIMARY KEY,
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    goal       TEXT NOT NULL,
    status     TEXT NOT NULL DEFAULT 'pending',
    authorized BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_tasks_project ON tasks(project_id);

CREATE TABLE IF NOT EXISTS task_scope (
    id      UUID PRIMARY KEY,
    task_id UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    kind    TEXT NOT NULL,   -- allow | block
    pattern TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_scope_task ON task_scope(task_id);

-- Exploration graph (per task).
CREATE TABLE IF NOT EXISTS exploration_nodes (
    id         UUID PRIMARY KEY,
    task_id    UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    type       TEXT NOT NULL,   -- goal | intent | fact | finding | hint
    status     TEXT NOT NULL DEFAULT 'pending',
    title      TEXT NOT NULL DEFAULT '',
    content    JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_nodes_task ON exploration_nodes(task_id);
CREATE INDEX IF NOT EXISTS idx_nodes_task_type_status ON exploration_nodes(task_id, type, status);

CREATE TABLE IF NOT EXISTS exploration_edges (
    id      UUID PRIMARY KEY,
    task_id UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    src     UUID NOT NULL,
    dst     UUID NOT NULL,
    kind    TEXT NOT NULL    -- spawns | derived_from | yields | proves
);
CREATE INDEX IF NOT EXISTS idx_edges_task ON exploration_edges(task_id);

CREATE TABLE IF NOT EXISTS anchors (
    id       UUID PRIMARY KEY,
    task_id  UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    node_id  UUID NOT NULL REFERENCES exploration_nodes(id) ON DELETE CASCADE,
    asset_id UUID NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    UNIQUE (node_id, asset_id)
);

CREATE TABLE IF NOT EXISTS worker_steps (
    id         UUID PRIMARY KEY,
    task_id    UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    intent_id  UUID,
    worker_id  TEXT NOT NULL,
    step_no    INT NOT NULL,
    tool       TEXT NOT NULL,
    input      TEXT NOT NULL DEFAULT '',
    output     TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_steps_task ON worker_steps(task_id);
CREATE INDEX IF NOT EXISTS idx_steps_intent ON worker_steps(intent_id);

CREATE TABLE IF NOT EXISTS approvals (
    id         UUID PRIMARY KEY,
    task_id    UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    intent_id  UUID,
    tool       TEXT NOT NULL,
    command    TEXT NOT NULL,
    reason     TEXT NOT NULL DEFAULT '',
    status     TEXT NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_approvals_task ON approvals(task_id);
CREATE INDEX IF NOT EXISTS idx_approvals_status ON approvals(task_id, status);

-- Key/value app config (e.g. active LLM provider, worker count overrides).
CREATE TABLE IF NOT EXISTS app_config (
    key        TEXT PRIMARY KEY,
    value      JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
