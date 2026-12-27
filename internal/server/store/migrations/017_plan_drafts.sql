-- +goose Up
CREATE TABLE plan_drafts (
    session_id TEXT NOT NULL,
    revision INTEGER NOT NULL,
    base_revision INTEGER NOT NULL CHECK (base_revision < revision),
    PRIMARY KEY (session_id, revision),
    FOREIGN KEY (session_id, revision) REFERENCES plans(session_id, revision),
    FOREIGN KEY (session_id, base_revision) REFERENCES plans(session_id, revision)
) STRICT;

-- A proposal can refer to tasks that only enter the workflow on approval.
-- The graph validator checks both endpoints against the saved definition.
ALTER TABLE task_dependencies RENAME TO previous_dependencies;
CREATE TABLE task_dependencies (
    session_id TEXT NOT NULL,
    revision INTEGER NOT NULL,
    task_id INTEGER NOT NULL,
    prerequisite_id INTEGER NOT NULL CHECK (prerequisite_id <> task_id),
    PRIMARY KEY (session_id, revision, task_id, prerequisite_id),
    FOREIGN KEY (session_id, revision) REFERENCES plans(session_id, revision)
) STRICT;
INSERT INTO task_dependencies SELECT * FROM previous_dependencies;
DROP TABLE previous_dependencies;
