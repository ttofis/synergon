package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Action struct {
	ID        int64     `json:"id"`
	Action    string    `json:"action"`
	Detail    string    `json:"detail"`
	IP        string    `json:"ip"`
	CreatedAt time.Time `json:"created_at"`
}

type ContainerLog struct {
	ID          int64     `json:"id"`
	ActionID    int64     `json:"action_id"`
	ContainerID string    `json:"container_id"`
	Image       string    `json:"image"`
	Command     string    `json:"command"`
	StartedAt   time.Time `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	DurationSec *float64  `json:"duration_sec,omitempty"`
	ExitCode    *int      `json:"exit_code,omitempty"`
}

type Store struct {
	db *sql.DB
}

func New(path string) (*Store, error) {
	db, err := sql.Open("sqlite3", path+"?_journal_mode=WAL")
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		return nil, err
	}

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS actions (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			action     TEXT NOT NULL,
			detail     TEXT NOT NULL DEFAULT '',
			ip         TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS container_logs (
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
		CREATE INDEX IF NOT EXISTS idx_container_logs_container_id ON container_logs(container_id);
		CREATE INDEX IF NOT EXISTS idx_container_logs_action_id ON container_logs(action_id);

		CREATE TABLE IF NOT EXISTS image_pulls (
			id        INTEGER PRIMARY KEY AUTOINCREMENT,
			image     TEXT NOT NULL,
			digest    TEXT NOT NULL DEFAULT '',
			pulled_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE INDEX IF NOT EXISTS idx_image_pulls_image ON image_pulls(image);
	`); err != nil {
		return nil, err
	}

	return &Store{db: db}, nil
}

// InsertAction records an API action and returns its ID.
func (s *Store) InsertAction(action, detail, ip string) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO actions (action, detail, ip, created_at) VALUES (?, ?, ?, ?)`,
		action, detail, ip, time.Now().UTC(),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) InsertLog(actionID int64, containerID, image, command string) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO container_logs (action_id, container_id, image, command, started_at) VALUES (?, ?, ?, ?, ?)`,
		actionID, containerID, image, command, time.Now().UTC(),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) FinishLog(id int64, exitCode int, finishedAt time.Time, durationSec float64) error {
	_, err := s.db.Exec(
		`UPDATE container_logs SET finished_at = ?, exit_code = ?, duration_sec = ? WHERE id = ?`,
		finishedAt, exitCode, durationSec, id,
	)
	return err
}

func (s *Store) RecentLogs(limit int) ([]ContainerLog, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, action_id, container_id, image, command, started_at, finished_at, duration_sec, exit_code
		 FROM container_logs ORDER BY id DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []ContainerLog
	for rows.Next() {
		var l ContainerLog
		if err := rows.Scan(&l.ID, &l.ActionID, &l.ContainerID, &l.Image, &l.Command,
			&l.StartedAt, &l.FinishedAt, &l.DurationSec, &l.ExitCode); err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

// ImagePull represents a recorded image pull.
type ImagePull struct {
	ID       int64     `json:"id"`
	Image    string    `json:"image"`
	Digest   string    `json:"digest"`
	PulledAt time.Time `json:"pulled_at"`
}

// RecordImagePull records a pull and prunes old entries beyond the keep limit.
func (s *Store) RecordImagePull(imageName, digest string, keepN int) error {
	if _, err := s.db.Exec(
		`INSERT INTO image_pulls (image, digest, pulled_at) VALUES (?, ?, ?)`,
		imageName, digest, time.Now().UTC(),
	); err != nil {
		return err
	}

	// Delete all but the keepN most recent pulls for this image
	_, err := s.db.Exec(`
		DELETE FROM image_pulls WHERE image = ? AND id NOT IN (
			SELECT id FROM image_pulls WHERE image = ? ORDER BY id DESC LIMIT ?
		)`, imageName, imageName, keepN)
	return err
}

// ImagePullHistory returns the last N pulls for an image (newest first).
func (s *Store) ImagePullHistory(imageName string, limit int) ([]ImagePull, error) {
	if limit <= 0 {
		limit = 7
	}
	rows, err := s.db.Query(
		`SELECT id, image, digest, pulled_at FROM image_pulls
		 WHERE image = ? ORDER BY id DESC LIMIT ?`, imageName, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pulls []ImagePull
	for rows.Next() {
		var p ImagePull
		if err := rows.Scan(&p.ID, &p.Image, &p.Digest, &p.PulledAt); err != nil {
			return nil, err
		}
		pulls = append(pulls, p)
	}
	return pulls, rows.Err()
}

// IsImageAllowed returns true if the image has been pulled at least once.
func (s *Store) IsImageAllowed(imageName string) (bool, error) {
	var count int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM image_pulls WHERE image = ?`, imageName,
	).Scan(&count)
	return count > 0, err
}

// PreviousPullDigest returns the digest of the second-most-recent pull for an image.
func (s *Store) PreviousPullDigest(imageName string) (string, error) {
	var digest string
	err := s.db.QueryRow(`
		SELECT digest FROM image_pulls
		WHERE image = ? ORDER BY id DESC LIMIT 1 OFFSET 1
	`, imageName).Scan(&digest)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("no previous version to revert to for %s", imageName)
	}
	return digest, err
}

// RecentActions returns the last N actions (newest first).
func (s *Store) RecentActions(limit int) ([]Action, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, action, detail, ip, created_at FROM actions ORDER BY id DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var actions []Action
	for rows.Next() {
		var a Action
		if err := rows.Scan(&a.ID, &a.Action, &a.Detail, &a.IP, &a.CreatedAt); err != nil {
			return nil, err
		}
		actions = append(actions, a)
	}
	return actions, rows.Err()
}

// PruneOlderThan deletes logs older than the given duration.
func (s *Store) PruneOlderThan(d time.Duration) (int64, error) {
	cutoff := time.Now().UTC().Add(-d)
	res, err := s.db.Exec(`DELETE FROM container_logs WHERE started_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	// Clean up old actions
	s.db.Exec(`DELETE FROM actions WHERE created_at < ?`, cutoff)
	return res.RowsAffected()
}

// StartPruneLoop runs a background goroutine that prunes logs older than maxAge
// every interval. Cancel the context to stop it.
func (s *Store) StartPruneLoop(ctx context.Context, interval, maxAge time.Duration) {
	// Run once immediately on startup
	if n, err := s.PruneOlderThan(maxAge); err != nil {
		fmt.Printf("prune error: %v\n", err)
	} else if n > 0 {
		fmt.Printf("pruned %d old log entries\n", n)
	}

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if n, err := s.PruneOlderThan(maxAge); err != nil {
					fmt.Printf("prune error: %v\n", err)
				} else if n > 0 {
					fmt.Printf("pruned %d old log entries\n", n)
				}
			}
		}
	}()
}

func (s *Store) Close() error {
	return s.db.Close()
}
