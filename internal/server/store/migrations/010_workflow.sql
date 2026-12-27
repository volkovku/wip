-- +goose Up
CREATE TABLE session_pauses (
    session_id TEXT PRIMARY KEY REFERENCES sessions(session_id),
    reason TEXT
) STRICT;

CREATE TABLE task_blocks (
    session_id TEXT NOT NULL,
    task_id INTEGER NOT NULL,
    reason TEXT NOT NULL CHECK (length(trim(reason)) > 0),
    PRIMARY KEY (session_id, task_id),
    FOREIGN KEY (session_id, task_id) REFERENCES tasks(session_id, task_id)
) STRICT;

CREATE TABLE task_dependencies (
    session_id TEXT NOT NULL,
    revision INTEGER NOT NULL,
    task_id INTEGER NOT NULL,
    prerequisite_id INTEGER NOT NULL CHECK (prerequisite_id <> task_id),
    PRIMARY KEY (session_id, revision, task_id, prerequisite_id),
    FOREIGN KEY (session_id, revision) REFERENCES plans(session_id, revision),
    FOREIGN KEY (session_id, task_id) REFERENCES tasks(session_id, task_id),
    FOREIGN KEY (session_id, prerequisite_id) REFERENCES tasks(session_id, task_id)
) STRICT;
