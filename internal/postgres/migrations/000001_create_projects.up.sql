CREATE TABLE products
(
    id         UUID        PRIMARY KEY,
    name       TEXT        NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE projects
(
    id                UUID        PRIMARY KEY,
    name              TEXT        NOT NULL UNIQUE,
    repo_url          TEXT        NOT NULL,
    branch            TEXT        NOT NULL,
    product_id        UUID        REFERENCES products (id),
    last_seen_commit  TEXT        NOT NULL DEFAULT '',
    last_poll_error   TEXT        NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE project_dependencies
(
    project_id    UUID NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    depends_on_id UUID NOT NULL REFERENCES projects (id) ON DELETE RESTRICT,
    PRIMARY KEY (project_id, depends_on_id)
);
