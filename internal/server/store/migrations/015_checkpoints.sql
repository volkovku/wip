-- +goose Up
CREATE TABLE checkpoints (
    event_id INTEGER PRIMARY KEY,
    session_id TEXT NOT NULL,
    revision INTEGER NOT NULL,
    report TEXT NOT NULL CHECK (json_valid(report)),
    FOREIGN KEY (session_id, revision, event_id) REFERENCES events(session_id, revision, event_id)
) STRICT;

CREATE INDEX checkpoints_by_session ON checkpoints(session_id, event_id DESC);
