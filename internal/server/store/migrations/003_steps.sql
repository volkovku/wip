-- +goose Up
CREATE TABLE steps (
    step_id INTEGER PRIMARY KEY,
    session_id TEXT NOT NULL REFERENCES sessions(session_id),
    task_id INTEGER,
    name TEXT NOT NULL CHECK (length(trim(name)) > 0),
    started_at INTEGER NOT NULL,
    finished_at INTEGER CHECK (finished_at >= started_at),
    outcome TEXT CHECK (outcome IN ('succeeded', 'failed', 'cancelled', 'interrupted')),
    finish_observed INTEGER NOT NULL DEFAULT 0 CHECK (finish_observed IN (0, 1)),
    CHECK ((outcome IS NULL) = (finished_at IS NULL)),
    CHECK (finish_observed = 0 OR outcome IS 'interrupted'),
    UNIQUE (session_id, step_id)
) STRICT;
