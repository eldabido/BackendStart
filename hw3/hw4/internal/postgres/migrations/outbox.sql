-- +migrate Up
CREATE TABLE task_outbox (
    task_id UUID PRIMARY KEY REFERENCES tasks(id),
    payload BYTEA NOT NULL,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ
);

-- +migrate Down
DROP TABLE task_outbox;