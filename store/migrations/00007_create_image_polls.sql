-- +goose Up
CREATE TABLE image_polls (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    image           TEXT NOT NULL,
    environment     TEXT NOT NULL DEFAULT 'global',
    interval_sec    INTEGER NOT NULL DEFAULT 600,
    last_checked_at DATETIME,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX idx_image_polls_image_env ON image_polls (image, environment);

-- +goose Down
DROP TABLE IF EXISTS image_polls;
