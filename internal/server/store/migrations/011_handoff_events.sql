-- +goose Up
ALTER TABLE events ADD COLUMN handoff_id INTEGER REFERENCES task_handoffs(handoff_id);
CREATE UNIQUE INDEX events_by_handoff ON events(handoff_id) WHERE handoff_id IS NOT NULL;
