-- +goose Up
CREATE TABLE sessions (
    session_id TEXT PRIMARY KEY NOT NULL,
    project_id TEXT NOT NULL REFERENCES projects(project_id),
    issue_kind TEXT NOT NULL CHECK (issue_kind IN ('prompt', 'url', 'file')),
    issue_value TEXT NOT NULL,
    branch TEXT NOT NULL,
    working_tree TEXT NOT NULL,
    -- Timestamps are signed microseconds since the Unix epoch (UTC).
    started_at INTEGER NOT NULL,
    finished_at INTEGER CHECK (finished_at >= started_at)
) STRICT;
