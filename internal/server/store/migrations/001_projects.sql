-- +goose Up
CREATE TABLE projects (
    project_id TEXT PRIMARY KEY NOT NULL CHECK (length(trim(project_id)) > 0)
) STRICT;
