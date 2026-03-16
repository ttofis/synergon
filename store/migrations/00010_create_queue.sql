-- +goose Up
CREATE TABLE queue (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    image       TEXT NOT NULL,
    command     TEXT NOT NULL DEFAULT '',
    name        TEXT NOT NULL DEFAULT '',
    environment TEXT NOT NULL DEFAULT 'global',
    timeout_sec INTEGER NOT NULL DEFAULT 0,
    memory_mb   INTEGER NOT NULL,
    cpus        INTEGER NOT NULL,
    pool        TEXT NOT NULL DEFAULT 'dedicated',
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE IF EXISTS queue;
