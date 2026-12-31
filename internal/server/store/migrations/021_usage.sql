-- +goose Up
CREATE TABLE usage_samples (
    session_id TEXT NOT NULL REFERENCES sessions(session_id) ON DELETE CASCADE,
    -- A session's append-only sequence also bounds exact integer aggregates.
    ordinal INTEGER NOT NULL CHECK (ordinal BETWEEN 1 AND 1000000),
    revision INTEGER NOT NULL,
    actor TEXT NOT NULL,
    worker_id TEXT NOT NULL,
    sample_id TEXT NOT NULL,
    observed_at INTEGER NOT NULL,
    task_id INTEGER,
    step_id INTEGER,
    stage TEXT NOT NULL,
    input_tokens INTEGER CHECK (input_tokens BETWEEN 0 AND 1000000000),
    cached_input_tokens INTEGER CHECK (cached_input_tokens BETWEEN 0 AND input_tokens),
    output_tokens INTEGER CHECK (output_tokens BETWEEN 0 AND 1000000000),
    reason TEXT,
    CHECK ((reason IS NULL AND input_tokens IS NOT NULL AND output_tokens IS NOT NULL)
        OR (reason IS NOT NULL AND input_tokens IS NULL AND cached_input_tokens IS NULL AND output_tokens IS NULL)),
    PRIMARY KEY (session_id, ordinal),
    UNIQUE (session_id, worker_id, sample_id),
    FOREIGN KEY (session_id, revision) REFERENCES plans(session_id, revision),
    FOREIGN KEY (session_id, task_id) REFERENCES tasks(session_id, task_id),
    FOREIGN KEY (session_id, step_id) REFERENCES steps(session_id, step_id)
) STRICT;
