-- +goose Up
CREATE TABLE container_logs (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    action_id    INTEGER NOT NULL REFERENCES actions(id),
    container_id TEXT NOT NULL,
    image        TEXT NOT NULL,
    command      TEXT NOT NULL DEFAULT '',
    started_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    finished_at  DATETIME,
    duration_sec REAL,
    exit_code    INTEGER
);
CREATE INDEX idx_container_logs_container_id ON container_logs(container_id);
CREATE INDEX idx_container_logs_action_id ON container_logs(action_id);

-- +goose Down
DROP TABLE container_logs;
