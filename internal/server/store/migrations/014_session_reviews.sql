-- +goose Up
CREATE TABLE session_reviews (
    event_id INTEGER PRIMARY KEY,
    session_id TEXT NOT NULL,
    revision INTEGER NOT NULL,
    report TEXT NOT NULL CHECK (json_valid(report)),
    FOREIGN KEY (session_id, revision, event_id) REFERENCES events(session_id, revision, event_id)
) STRICT;

CREATE INDEX reviews_by_scope ON session_reviews(session_id, revision, event_id DESC);
