-- +goose Up
-- History stays append-only until its owner is removed. SQLite checks the
-- foreign keys at the end of the outer DELETE, after the cleanup trigger.
DROP TRIGGER events_no_delete;
-- +goose StatementBegin
CREATE TRIGGER events_no_delete BEFORE DELETE ON events
WHEN EXISTS (SELECT 1 FROM sessions WHERE session_id = OLD.session_id)
BEGIN
    SELECT RAISE(ABORT, 'events are append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER delete_session_records AFTER DELETE ON sessions
BEGIN
    DELETE FROM review_activity WHERE session_id = OLD.session_id;
    DELETE FROM checkpoints WHERE session_id = OLD.session_id;
    DELETE FROM session_reviews WHERE session_id = OLD.session_id;
    DELETE FROM check_reports WHERE session_id = OLD.session_id;
    DELETE FROM events WHERE session_id = OLD.session_id;
    DELETE FROM command_invocations WHERE session_id = OLD.session_id;
    DELETE FROM steps WHERE session_id = OLD.session_id;
    DELETE FROM task_handoffs WHERE session_id = OLD.session_id;
    DELETE FROM task_blocks WHERE session_id = OLD.session_id;
    DELETE FROM retired_tasks WHERE session_id = OLD.session_id;
    DELETE FROM task_dependencies WHERE session_id = OLD.session_id;
    DELETE FROM tasks WHERE session_id = OLD.session_id;
    DELETE FROM plan_drafts WHERE session_id = OLD.session_id;
    DELETE FROM plans WHERE session_id = OLD.session_id;
    DELETE FROM session_pauses WHERE session_id = OLD.session_id;
    DELETE FROM projects WHERE project_id = OLD.project_id
        AND NOT EXISTS (SELECT 1 FROM sessions WHERE project_id = OLD.project_id);
END;
-- +goose StatementEnd
