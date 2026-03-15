-- +goose Up
CREATE TABLE environments (
    name       TEXT PRIMARY KEY,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO environments (name) VALUES ('global');
INSERT INTO environments (name) VALUES ('internal-registries');

-- +goose Down
DROP TABLE environments;
