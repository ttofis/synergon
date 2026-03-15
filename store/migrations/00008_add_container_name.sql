-- +goose Up
ALTER TABLE container_logs ADD COLUMN name TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE container_logs DROP COLUMN name;
