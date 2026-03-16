-- +goose Up
CREATE TABLE crons (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    name        TEXT NOT NULL UNIQUE,
    schedule    TEXT NOT NULL DEFAULT '',
    interval_sec INTEGER NOT NULL DEFAULT 0,
    image       TEXT NOT NULL,
    command     TEXT NOT NULL DEFAULT '',
    environment TEXT NOT NULL DEFAULT 'global',
    timeout_sec INTEGER NOT NULL DEFAULT 0,
    memory_mb   INTEGER NOT NULL,
    cpus        INTEGER NOT NULL,
    pool        TEXT NOT NULL DEFAULT 'dedicated',
    force       BOOLEAN NOT NULL DEFAULT 0,
    last_run_at DATETIME,
    next_run_at DATETIME NOT NULL,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE crons;
