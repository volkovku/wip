-- +goose Up
CREATE TABLE command_invocations (
    invocation_id INTEGER PRIMARY KEY,
    session_id TEXT NOT NULL REFERENCES sessions(session_id),
    command TEXT NOT NULL,
    actor_id TEXT,
    task_id INTEGER,
    step_id INTEGER,
    started_at INTEGER NOT NULL,
    finished_at INTEGER CHECK (finished_at >= started_at),
    duration_ms INTEGER CHECK (duration_ms >= 0),
    origin TEXT NOT NULL CHECK (origin IN ('server', 'client')),
    outcome TEXT NOT NULL CHECK (outcome IN ('running', 'succeeded', 'rejected', 'failed', 'interrupted')),
    error_code TEXT,
    response_bytes INTEGER CHECK (response_bytes >= 0),
    retrospective INTEGER NOT NULL DEFAULT 0 CHECK (retrospective IN (0, 1)),
    after_finish INTEGER NOT NULL DEFAULT 0 CHECK (after_finish IN (0, 1)),
    CHECK ((outcome = 'running') = (finished_at IS NULL)),
    FOREIGN KEY (session_id, step_id) REFERENCES steps(session_id, step_id)
) STRICT;

CREATE UNIQUE INDEX invocations_by_session ON command_invocations(session_id, invocation_id);
CREATE INDEX invocations_by_task ON command_invocations(session_id, task_id, invocation_id);

CREATE TABLE events (
    event_id INTEGER PRIMARY KEY,
    session_id TEXT NOT NULL REFERENCES sessions(session_id),
    invocation_id INTEGER NOT NULL,
    actor_id TEXT,
    task_id INTEGER,
    step_id INTEGER,
    recorded_at INTEGER NOT NULL,
    kind TEXT NOT NULL,
    FOREIGN KEY (session_id, invocation_id) REFERENCES command_invocations(session_id, invocation_id),
    FOREIGN KEY (session_id, step_id) REFERENCES steps(session_id, step_id)
) STRICT;

CREATE INDEX events_by_session ON events(session_id, event_id);

-- +goose StatementBegin
CREATE TRIGGER events_no_update BEFORE UPDATE ON events
BEGIN
    SELECT RAISE(ABORT, 'events are append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER events_no_delete BEFORE DELETE ON events
BEGIN
    SELECT RAISE(ABORT, 'events are append-only');
END;
-- +goose StatementEnd
