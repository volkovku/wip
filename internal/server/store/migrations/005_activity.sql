-- +goose Up
ALTER TABLE sessions ADD COLUMN last_activity_at INTEGER NOT NULL DEFAULT 0;

UPDATE sessions SET last_activity_at = max(
    started_at,
    coalesce(finished_at, started_at),
    coalesce((SELECT max(coalesce(finished_at, started_at)) FROM steps
              WHERE steps.session_id = sessions.session_id), started_at),
    coalesce((SELECT max(recorded_at) FROM events
              WHERE events.session_id = sessions.session_id), started_at)
);
