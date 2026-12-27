-- +goose Up
ALTER TABLE events ADD COLUMN reason TEXT;
CREATE INDEX plan_decisions ON events(session_id, revision, event_id)
    WHERE kind IN ('plan-approved', 'plan-rejected');
