-- +goose Up

-- Scope image pulls to environments
ALTER TABLE image_pulls ADD COLUMN environment TEXT NOT NULL DEFAULT 'global' REFERENCES environments(name);
CREATE INDEX idx_image_pulls_image_env ON image_pulls(image, environment);

-- Track which environment a container ran in
ALTER TABLE container_logs ADD COLUMN environment TEXT NOT NULL DEFAULT 'global';

-- Track which environment an action occurred in
ALTER TABLE actions ADD COLUMN environment TEXT NOT NULL DEFAULT 'global';

-- Recreate secrets with composite primary key (environment, name)
CREATE TABLE secrets_new (
    environment TEXT NOT NULL DEFAULT 'global',
    name        TEXT NOT NULL,
    value       TEXT NOT NULL,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (environment, name)
);

INSERT INTO secrets_new (environment, name, value, updated_at)
    SELECT
        CASE WHEN name LIKE 'registry:%' THEN 'internal-registries' ELSE 'global' END,
        name, value, updated_at
    FROM secrets;

DROP TABLE secrets;
ALTER TABLE secrets_new RENAME TO secrets;

-- +goose Down
ALTER TABLE image_pulls DROP COLUMN environment;
ALTER TABLE container_logs DROP COLUMN environment;
ALTER TABLE actions DROP COLUMN environment;

CREATE TABLE secrets_old (
    name       TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO secrets_old (name, value, updated_at) SELECT name, value, updated_at FROM secrets;
DROP TABLE secrets;
ALTER TABLE secrets_old RENAME TO secrets;
