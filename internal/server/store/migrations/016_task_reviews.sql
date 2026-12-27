-- +goose Up
CREATE TABLE review_activity (
    event_id INTEGER PRIMARY KEY,
    session_id TEXT NOT NULL,
    revision INTEGER NOT NULL,
    task_id INTEGER,
    report TEXT NOT NULL CHECK (json_valid(report)),
    FOREIGN KEY (session_id, revision, event_id) REFERENCES events(session_id, revision, event_id),
    FOREIGN KEY (session_id, task_id) REFERENCES tasks(session_id, task_id)
) STRICT;

CREATE INDEX review_activity_scope ON review_activity(session_id, revision, task_id, event_id DESC);
