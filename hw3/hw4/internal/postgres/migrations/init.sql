-- +migrate Up
CREATE TABLE users (
    id UUID PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash BYTEA NOT NULL
);

CREATE TABLE tasks (
    id UUID PRIMARY KEY,
    status TEXT NOT NULL,
    result TEXT NOT NULL DEFAULT ''
);

-- +migrate Down
DROP TABLE tasks;
DROP TABLE users;
