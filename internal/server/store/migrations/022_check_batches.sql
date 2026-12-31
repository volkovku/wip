-- +goose Up
CREATE TABLE check_batches (
    session_id TEXT NOT NULL REFERENCES sessions(session_id) ON DELETE CASCADE,
    key_hash BLOB NOT NULL CHECK (length(key_hash) = 32),
    input_hash BLOB NOT NULL CHECK (length(input_hash) = 32),
    result TEXT NOT NULL CHECK (json_valid(result) AND length(CAST(result AS BLOB)) <= 16384),
    PRIMARY KEY (session_id, key_hash)
) STRICT;
