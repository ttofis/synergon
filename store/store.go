package store

import (
	"database/sql"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type ContainerLog struct {
	ID          int64     `json:"id"`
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
		CREATE TABLE IF NOT EXISTS container_logs (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			container_id TEXT NOT NULL,
			image        TEXT NOT NULL,
			command      TEXT NOT NULL DEFAULT '',
			started_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			finished_at  DATETIME,
			duration_sec REAL,
			exit_code    INTEGER
		);
		CREATE INDEX IF NOT EXISTS idx_container_logs_container_id ON container_logs(container_id);
	`); err != nil {
		return nil, err
	}

	return &Store{db: db}, nil
}

func (s *Store) InsertLog(containerID, image, command string) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO container_logs (container_id, image, command, started_at) VALUES (?, ?, ?, ?)`,
		containerID, image, command, time.Now().UTC(),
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
		`SELECT id, container_id, image, command, started_at, finished_at, duration_sec, exit_code
		 FROM container_logs ORDER BY id DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []ContainerLog
	for rows.Next() {
		var l ContainerLog
		if err := rows.Scan(&l.ID, &l.ContainerID, &l.Image, &l.Command,
			&l.StartedAt, &l.FinishedAt, &l.DurationSec, &l.ExitCode); err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

func (s *Store) Close() error {
	return s.db.Close()
}
