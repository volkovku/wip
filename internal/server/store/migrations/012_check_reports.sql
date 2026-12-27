-- +goose Up
CREATE UNIQUE INDEX events_by_scope ON events(session_id, revision, event_id);

CREATE TABLE check_reports (
    event_id INTEGER PRIMARY KEY,
    session_id TEXT NOT NULL,
    revision INTEGER NOT NULL,
    task_id INTEGER,
    name_key TEXT NOT NULL,
    report TEXT NOT NULL CHECK (json_valid(report)),
    FOREIGN KEY (session_id, revision, event_id) REFERENCES events(session_id, revision, event_id),
    FOREIGN KEY (session_id, revision) REFERENCES plans(session_id, revision),
    FOREIGN KEY (session_id, task_id) REFERENCES tasks(session_id, task_id)
) STRICT;

CREATE INDEX checks_by_scope ON check_reports(session_id, revision, task_id, name_key, event_id DESC);
