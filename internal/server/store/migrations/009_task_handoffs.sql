-- +goose Up
CREATE TABLE task_handoffs (
    handoff_id INTEGER PRIMARY KEY,
    session_id TEXT NOT NULL,
    task_id INTEGER NOT NULL,
    reporter TEXT NOT NULL,
    done TEXT NOT NULL CHECK (json_type(done) = 'array'),
    remaining TEXT NOT NULL CHECK (json_type(remaining) = 'array'),
    decisions TEXT NOT NULL CHECK (json_type(decisions) = 'array'),
    uncertainties TEXT NOT NULL CHECK (json_type(uncertainties) = 'array'),
    FOREIGN KEY (session_id, task_id) REFERENCES tasks(session_id, task_id)
) STRICT;

CREATE INDEX handoffs_by_task ON task_handoffs(session_id, task_id, handoff_id);
