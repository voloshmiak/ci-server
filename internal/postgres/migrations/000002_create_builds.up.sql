CREATE TABLE runs
(
    id           UUID        PRIMARY KEY,
    initiator_id UUID        NOT NULL,
    cause        TEXT        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE builds
(
    id           UUID        PRIMARY KEY,
    run_id       UUID        NOT NULL REFERENCES runs (id),
    project_id   UUID        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    project_name TEXT        NOT NULL,
    repo_url     TEXT        NOT NULL,
    branch       TEXT        NOT NULL,
    status       TEXT        NOT NULL CHECK (status IN ('queued', 'running', 'success', 'failed', 'skipped')),
    commit       TEXT        NOT NULL DEFAULT '',
    reason       TEXT        NOT NULL DEFAULT '',
    worker_id    TEXT        NOT NULL DEFAULT '',
    heartbeat_at TIMESTAMPTZ,
    queued_at    TIMESTAMPTZ NOT NULL,
    started_at   TIMESTAMPTZ,
    finished_at  TIMESTAMPTZ
);

CREATE INDEX builds_status_queued_at_idx ON builds (status, queued_at);
CREATE INDEX builds_project_id_idx ON builds (project_id);
CREATE INDEX builds_run_id_idx ON builds (run_id);

CREATE TABLE build_dependencies
(
    build_id   UUID NOT NULL REFERENCES builds (id) ON DELETE CASCADE,
    project_id UUID NOT NULL,
    name       TEXT NOT NULL,
    repo_url   TEXT NOT NULL,
    commit     TEXT NOT NULL,
    PRIMARY KEY (build_id, project_id)
);

CREATE TABLE build_steps
(
    build_id    UUID        NOT NULL REFERENCES builds (id) ON DELETE CASCADE,
    name        TEXT        NOT NULL,
    status      TEXT        NOT NULL,
    started_at  TIMESTAMPTZ,
    duration_ms BIGINT      NOT NULL DEFAULT 0,
    PRIMARY KEY (build_id, name)
);

CREATE TABLE build_logs
(
    build_id UUID    NOT NULL REFERENCES builds (id) ON DELETE CASCADE,
    seq      INTEGER NOT NULL,
    text     TEXT    NOT NULL,
    PRIMARY KEY (build_id, seq)
);

CREATE TABLE build_log_sizes
(
    build_id UUID   PRIMARY KEY REFERENCES builds (id) ON DELETE CASCADE,
    bytes    BIGINT NOT NULL DEFAULT 0
);
