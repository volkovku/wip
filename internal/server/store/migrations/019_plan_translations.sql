-- +goose Up
CREATE TABLE plan_translations (
    session_id TEXT NOT NULL REFERENCES sessions(session_id) ON DELETE CASCADE,
    revision INTEGER NOT NULL CHECK (revision > 0),
    source_hash BLOB NOT NULL,
    source_language TEXT NOT NULL,
    target_language TEXT NOT NULL,
    provider TEXT NOT NULL,
    model TEXT NOT NULL,
    format INTEGER NOT NULL,
    parts TEXT NOT NULL,
    checksum BLOB NOT NULL,
    PRIMARY KEY (session_id, revision, source_hash, source_language, target_language, provider, model, format)
) STRICT;
