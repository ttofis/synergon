-- +goose Up
CREATE TABLE image_pulls (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    image     TEXT NOT NULL,
    digest    TEXT NOT NULL DEFAULT '',
    pulled_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_image_pulls_image ON image_pulls(image);

-- +goose Down
DROP TABLE image_pulls;
