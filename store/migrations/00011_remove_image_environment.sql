-- +goose Up

-- Recreate image_pulls without environment column
CREATE TABLE image_pulls_new (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    image     TEXT NOT NULL,
    digest    TEXT NOT NULL DEFAULT '',
    pulled_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO image_pulls_new (image, digest, pulled_at)
    SELECT image, digest, pulled_at FROM image_pulls
    WHERE id IN (SELECT MAX(id) FROM image_pulls GROUP BY image, digest)
    ORDER BY id;

DROP TABLE image_pulls;
ALTER TABLE image_pulls_new RENAME TO image_pulls;
CREATE INDEX idx_image_pulls_image ON image_pulls(image);

-- Recreate image_polls without environment column
CREATE TABLE image_polls_new (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    image           TEXT NOT NULL,
    interval_sec    INTEGER NOT NULL DEFAULT 600,
    last_checked_at DATETIME,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO image_polls_new (image, interval_sec, last_checked_at, created_at)
    SELECT image, interval_sec, last_checked_at, created_at FROM image_polls
    WHERE id IN (SELECT MIN(id) FROM image_polls GROUP BY image);

DROP TABLE image_polls;
ALTER TABLE image_polls_new RENAME TO image_polls;
CREATE UNIQUE INDEX idx_image_polls_image ON image_polls(image);

-- +goose Down

ALTER TABLE image_pulls ADD COLUMN environment TEXT NOT NULL DEFAULT 'global';
DROP INDEX IF EXISTS idx_image_pulls_image;
CREATE INDEX idx_image_pulls_image_env ON image_pulls(image, environment);

ALTER TABLE image_polls ADD COLUMN environment TEXT NOT NULL DEFAULT 'global';
DROP INDEX IF EXISTS idx_image_polls_image;
CREATE UNIQUE INDEX idx_image_polls_image_env ON image_polls(image, environment);
