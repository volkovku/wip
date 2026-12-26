-- +goose Up
CREATE TABLE tasks (
    session_id TEXT NOT NULL REFERENCES sessions(session_id),
    task_id INTEGER NOT NULL CHECK (task_id > 0),
    state TEXT NOT NULL CHECK (state IN ('open', 'closed')),
    PRIMARY KEY (session_id, task_id)
) STRICT;
