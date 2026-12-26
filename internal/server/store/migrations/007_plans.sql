-- +goose Up
CREATE TABLE plans (
    session_id TEXT NOT NULL REFERENCES sessions(session_id),
    revision INTEGER NOT NULL CHECK (revision > 0),
    definition TEXT NOT NULL,
    PRIMARY KEY (session_id, revision)
) STRICT;

ALTER TABLE events ADD COLUMN revision INTEGER CHECK (revision > 0);

CREATE TABLE retired_tasks (
    session_id TEXT NOT NULL,
    task_id INTEGER NOT NULL,
    PRIMARY KEY (session_id, task_id),
    FOREIGN KEY (session_id, task_id) REFERENCES tasks(session_id, task_id)
) STRICT;
