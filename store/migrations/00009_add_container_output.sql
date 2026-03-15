-- +goose Up
ALTER TABLE container_logs ADD COLUMN stdout TEXT NOT NULL DEFAULT '';
ALTER TABLE container_logs ADD COLUMN stderr TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE container_logs DROP COLUMN stdout;
ALTER TABLE container_logs DROP COLUMN stderr;
