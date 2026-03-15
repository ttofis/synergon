package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"log/slog"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Environment struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type Action struct {
	ID          int64     `json:"id"`
	Action      string    `json:"action"`
	Detail      string    `json:"detail"`
	IP          string    `json:"ip"`
	Environment string    `json:"environment"`
	CreatedAt   time.Time `json:"created_at"`
}

type ContainerLog struct {
	ID          int64      `json:"id"`
	ActionID    int64      `json:"action_id"`
	ContainerID string     `json:"container_id"`
	Name        string     `json:"name,omitempty"`
	Image       string     `json:"image"`
	Command     string     `json:"command"`
	Environment string     `json:"environment"`
	StartedAt   time.Time  `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	DurationSec *float64   `json:"duration_sec,omitempty"`
	ExitCode    *int       `json:"exit_code,omitempty"`
	Stdout      string     `json:"stdout,omitempty"`
	Stderr      string     `json:"stderr,omitempty"`
}

// ContainerOutput holds just the output fields for the dedicated output endpoint.
type ContainerOutput struct {
	ID          int64  `json:"id"`
	ContainerID string `json:"container_id"`
	Stdout      string `json:"stdout"`
	Stderr      string `json:"stderr"`
}

type ImagePull struct {
	ID          int64     `json:"id"`
	Image       string    `json:"image"`
	Digest      string    `json:"digest"`
	Environment string    `json:"environment"`
	PulledAt    time.Time `json:"pulled_at"`
}

type ImagePollConfig struct {
	ID            int64      `json:"id"`
	Image         string     `json:"image"`
	Environment   string     `json:"environment"`
	IntervalSec   int        `json:"interval_sec"`
	LastCheckedAt *time.Time `json:"last_checked_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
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

	goose.SetBaseFS(migrations)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("sqlite3"); err != nil {
		return nil, err
	}
	if err := goose.Up(db, "migrations"); err != nil {
		return nil, err
	}

	return &Store{db: db}, nil
}

// ---------------------------------------------------------------------------
// Environments
// ---------------------------------------------------------------------------

// CreateEnvironment creates a new environment. Names starting with "internal"
// and "global" are reserved and cannot be created via this method.
func (s *Store) CreateEnvironment(name string) error {
	if name == "global" {
		return fmt.Errorf("cannot create reserved environment %q", name)
	}
	if strings.HasPrefix(name, "internal") {
		return fmt.Errorf("environment names starting with %q are reserved", "internal")
	}
	_, err := s.db.Exec(
		`INSERT INTO environments (name, created_at) VALUES (?, ?)`,
		name, time.Now().UTC(),
	)
	return err
}

// DeleteEnvironment deletes an environment and its associated image_pulls.
// Secrets cleanup should be done via the secrets engine. "global" and "internal-*"
// environments cannot be deleted.
func (s *Store) DeleteEnvironment(name string) error {
	if name == "global" {
		return fmt.Errorf("cannot delete the global environment")
	}
	if strings.HasPrefix(name, "internal") {
		return fmt.Errorf("cannot delete reserved environment %q", name)
	}
	// Clean up associated data
	s.db.Exec(`DELETE FROM image_pulls WHERE environment = ?`, name)
	s.db.Exec(`DELETE FROM image_polls WHERE environment = ?`, name)
	_, err := s.db.Exec(`DELETE FROM environments WHERE name = ?`, name)
	return err
}

// ListEnvironments returns all environments. Internal environments are excluded.
func (s *Store) ListEnvironments() ([]Environment, error) {
	rows, err := s.db.Query(
		`SELECT name, created_at FROM environments WHERE name NOT LIKE 'internal%' ORDER BY name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var envs []Environment
	for rows.Next() {
		var e Environment
		if err := rows.Scan(&e.Name, &e.CreatedAt); err != nil {
			return nil, err
		}
		envs = append(envs, e)
	}
	return envs, rows.Err()
}

// EnvironmentExists returns true if the environment exists.
func (s *Store) EnvironmentExists(name string) (bool, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM environments WHERE name = ?`, name).Scan(&count)
	return count > 0, err
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

// InsertAction records an API action and returns its ID.
func (s *Store) InsertAction(action, detail, ip, environment string) (int64, error) {
	if environment == "" {
		environment = "global"
	}
	res, err := s.db.Exec(
		`INSERT INTO actions (action, detail, ip, environment, created_at) VALUES (?, ?, ?, ?, ?)`,
		action, detail, ip, environment, time.Now().UTC(),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// RecentActions returns the last N actions (newest first).
// If environment is "global" or empty, returns actions from all environments.
func (s *Store) RecentActions(limit int, environment string) ([]Action, error) {
	if limit <= 0 {
		limit = 50
	}

	var query string
	var args []any
	if environment == "" || environment == "global" {
		query = `SELECT id, action, detail, ip, environment, created_at FROM actions ORDER BY id DESC LIMIT ?`
		args = []any{limit}
	} else {
		query = `SELECT id, action, detail, ip, environment, created_at FROM actions WHERE environment = ? ORDER BY id DESC LIMIT ?`
		args = []any{environment, limit}
	}

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var actions []Action
	for rows.Next() {
		var a Action
		if err := rows.Scan(&a.ID, &a.Action, &a.Detail, &a.IP, &a.Environment, &a.CreatedAt); err != nil {
			return nil, err
		}
		actions = append(actions, a)
	}
	return actions, rows.Err()
}

// ---------------------------------------------------------------------------
// Container logs
// ---------------------------------------------------------------------------

func (s *Store) InsertLog(actionID int64, containerID, name, image, command, environment string) (int64, error) {
	if environment == "" {
		environment = "global"
	}
	res, err := s.db.Exec(
		`INSERT INTO container_logs (action_id, container_id, name, image, command, environment, started_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		actionID, containerID, name, image, command, environment, time.Now().UTC(),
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

// SaveContainerOutput stores captured stdout/stderr for a container log entry.
func (s *Store) SaveContainerOutput(id int64, stdout, stderr string) error {
	_, err := s.db.Exec(
		`UPDATE container_logs SET stdout = ?, stderr = ? WHERE id = ?`,
		stdout, stderr, id,
	)
	return err
}

// FinishLogByContainerID finishes the most recent unfinished log for a container ID.
// Used during reconciliation when the original logID is not available.
func (s *Store) FinishLogByContainerID(containerID string, exitCode int, finishedAt time.Time, stdout, stderr string) error {
	_, err := s.db.Exec(
		`UPDATE container_logs SET finished_at = ?, exit_code = ?, duration_sec = ROUND((julianday(?) - julianday(started_at)) * 86400, 2), stdout = ?, stderr = ?
		 WHERE container_id = ? AND finished_at IS NULL`,
		finishedAt, exitCode, finishedAt, stdout, stderr, containerID,
	)
	return err
}

// GetLogOutput returns the captured stdout/stderr for a container log entry.
func (s *Store) GetLogOutput(id int64) (*ContainerOutput, error) {
	var o ContainerOutput
	err := s.db.QueryRow(
		`SELECT id, container_id, stdout, stderr FROM container_logs WHERE id = ?`, id,
	).Scan(&o.ID, &o.ContainerID, &o.Stdout, &o.Stderr)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// RecentLogs returns the last N container logs (newest first).
// If environment is "global" or empty, returns logs from all environments.
func (s *Store) RecentLogs(limit int, environment string) ([]ContainerLog, error) {
	if limit <= 0 {
		limit = 50
	}

	var query string
	var args []any
	if environment == "" || environment == "global" {
		query = `SELECT id, action_id, container_id, name, image, command, environment, started_at, finished_at, duration_sec, exit_code, stdout, stderr
		         FROM container_logs ORDER BY id DESC LIMIT ?`
		args = []any{limit}
	} else {
		query = `SELECT id, action_id, container_id, name, image, command, environment, started_at, finished_at, duration_sec, exit_code, stdout, stderr
		         FROM container_logs WHERE environment = ? ORDER BY id DESC LIMIT ?`
		args = []any{environment, limit}
	}

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []ContainerLog
	for rows.Next() {
		var l ContainerLog
		if err := rows.Scan(&l.ID, &l.ActionID, &l.ContainerID, &l.Name, &l.Image, &l.Command,
			&l.Environment, &l.StartedAt, &l.FinishedAt, &l.DurationSec, &l.ExitCode, &l.Stdout, &l.Stderr); err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

// ---------------------------------------------------------------------------
// Image listing
// ---------------------------------------------------------------------------

// ImageSummary represents a unique image within an environment.
type ImageSummary struct {
	Image       string    `json:"image"`
	Digest      string    `json:"digest"`
	Environment string    `json:"environment"`
	PulledAt    time.Time `json:"pulled_at"`
}

// ListImages returns distinct images for an environment, showing the most
// recent pull for each. If environment is "global" or empty, returns images
// from all environments.
func (s *Store) ListImages(environment string) ([]ImageSummary, error) {
	var q string
	var args []any
	if environment == "" || environment == "global" {
		q = `SELECT image, digest, environment, pulled_at
		     FROM image_pulls
		     WHERE id IN (
		         SELECT MAX(id) FROM image_pulls GROUP BY image, environment
		     )
		     ORDER BY image, environment`
	} else {
		q = `SELECT image, digest, environment, pulled_at
		     FROM image_pulls
		     WHERE environment = ? AND id IN (
		         SELECT MAX(id) FROM image_pulls WHERE environment = ? GROUP BY image
		     )
		     ORDER BY image`
		args = []any{environment, environment}
	}

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var images []ImageSummary
	for rows.Next() {
		var img ImageSummary
		if err := rows.Scan(&img.Image, &img.Digest, &img.Environment, &img.PulledAt); err != nil {
			return nil, err
		}
		images = append(images, img)
	}
	return images, rows.Err()
}

// ---------------------------------------------------------------------------
// Image pulls
// ---------------------------------------------------------------------------

// RecordImagePull records a pull within an environment and prunes old entries.
func (s *Store) RecordImagePull(imageName, digest, environment string, keepN int) error {
	if environment == "" {
		environment = "global"
	}
	if _, err := s.db.Exec(
		`INSERT INTO image_pulls (image, digest, environment, pulled_at) VALUES (?, ?, ?, ?)`,
		imageName, digest, environment, time.Now().UTC(),
	); err != nil {
		return err
	}

	_, err := s.db.Exec(`
		DELETE FROM image_pulls WHERE image = ? AND environment = ? AND id NOT IN (
			SELECT id FROM image_pulls WHERE image = ? AND environment = ? ORDER BY id DESC LIMIT ?
		)`, imageName, environment, imageName, environment, keepN)
	return err
}

// ImagePullHistory returns the last N pulls for an image within an environment (newest first).
func (s *Store) ImagePullHistory(imageName string, limit int, environment string) ([]ImagePull, error) {
	if limit <= 0 {
		limit = 7
	}
	if environment == "" {
		environment = "global"
	}
	rows, err := s.db.Query(
		`SELECT id, image, digest, environment, pulled_at FROM image_pulls
		 WHERE image = ? AND environment = ? ORDER BY id DESC LIMIT ?`, imageName, environment, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pulls []ImagePull
	for rows.Next() {
		var p ImagePull
		if err := rows.Scan(&p.ID, &p.Image, &p.Digest, &p.Environment, &p.PulledAt); err != nil {
			return nil, err
		}
		pulls = append(pulls, p)
	}
	return pulls, rows.Err()
}

// IsImageAllowed returns true if the image has been pulled in the given environment
// or in the global environment.
func (s *Store) IsImageAllowed(imageName, environment string) (bool, error) {
	if environment == "" {
		environment = "global"
	}
	var count int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM image_pulls WHERE image = ? AND (environment = ? OR environment = 'global')`,
		imageName, environment,
	).Scan(&count)
	return count > 0, err
}

// PreviousPullDigest returns the digest of the second-most-recent pull for an image
// within an environment.
func (s *Store) PreviousPullDigest(imageName, environment string) (string, error) {
	if environment == "" {
		environment = "global"
	}
	var digest string
	err := s.db.QueryRow(`
		SELECT digest FROM image_pulls
		WHERE image = ? AND environment = ? ORDER BY id DESC LIMIT 1 OFFSET 1
	`, imageName, environment).Scan(&digest)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("no previous version to revert to for %s", imageName)
	}
	return digest, err
}

// ---------------------------------------------------------------------------
// Image polls
// ---------------------------------------------------------------------------

// CreateImagePoll creates a poll configuration for an image+environment pair.
func (s *Store) CreateImagePoll(imageName, environment string, intervalSec int) error {
	if environment == "" {
		environment = "global"
	}
	if intervalSec <= 0 {
		return fmt.Errorf("interval_sec must be > 0")
	}
	_, err := s.db.Exec(
		`INSERT INTO image_polls (image, environment, interval_sec, created_at) VALUES (?, ?, ?, ?)`,
		imageName, environment, intervalSec, time.Now().UTC(),
	)
	return err
}

// UpdateImagePoll updates the poll interval for an image+environment pair.
func (s *Store) UpdateImagePoll(imageName, environment string, intervalSec int) error {
	if environment == "" {
		environment = "global"
	}
	if intervalSec <= 0 {
		return fmt.Errorf("interval_sec must be > 0")
	}
	res, err := s.db.Exec(
		`UPDATE image_polls SET interval_sec = ? WHERE image = ? AND environment = ?`,
		intervalSec, imageName, environment,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("no poll found for %s in %s", imageName, environment)
	}
	return nil
}

// DeleteImagePoll removes a poll configuration.
func (s *Store) DeleteImagePoll(imageName, environment string) error {
	if environment == "" {
		environment = "global"
	}
	res, err := s.db.Exec(
		`DELETE FROM image_polls WHERE image = ? AND environment = ?`,
		imageName, environment,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("no poll found for %s in %s", imageName, environment)
	}
	return nil
}

// DeleteImagePollsByEnvironment removes all polls for an environment.
func (s *Store) DeleteImagePollsByEnvironment(environment string) error {
	_, err := s.db.Exec(`DELETE FROM image_polls WHERE environment = ?`, environment)
	return err
}

// ListImagePolls returns all poll configurations. If environment is "global" or
// empty, returns all. Otherwise filters by environment.
func (s *Store) ListImagePolls(environment string) ([]ImagePollConfig, error) {
	var query string
	var args []any
	if environment == "" || environment == "global" {
		query = `SELECT id, image, environment, interval_sec, last_checked_at, created_at FROM image_polls ORDER BY id`
		args = nil
	} else {
		query = `SELECT id, image, environment, interval_sec, last_checked_at, created_at FROM image_polls WHERE environment = ? ORDER BY id`
		args = []any{environment}
	}

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var polls []ImagePollConfig
	for rows.Next() {
		var p ImagePollConfig
		if err := rows.Scan(&p.ID, &p.Image, &p.Environment, &p.IntervalSec, &p.LastCheckedAt, &p.CreatedAt); err != nil {
			return nil, err
		}
		polls = append(polls, p)
	}
	return polls, rows.Err()
}

// DueImagePolls returns polls that are due for a check: either never checked
// or last_checked_at + interval_sec <= now.
func (s *Store) DueImagePolls() ([]ImagePollConfig, error) {
	rows, err := s.db.Query(`
		SELECT id, image, environment, interval_sec, last_checked_at, created_at
		FROM image_polls
		WHERE last_checked_at IS NULL
		   OR datetime(last_checked_at, '+' || interval_sec || ' seconds') <= datetime('now')
		ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var polls []ImagePollConfig
	for rows.Next() {
		var p ImagePollConfig
		if err := rows.Scan(&p.ID, &p.Image, &p.Environment, &p.IntervalSec, &p.LastCheckedAt, &p.CreatedAt); err != nil {
			return nil, err
		}
		polls = append(polls, p)
	}
	return polls, rows.Err()
}

// TouchImagePoll updates last_checked_at to now.
func (s *Store) TouchImagePoll(id int64) error {
	_, err := s.db.Exec(
		`UPDATE image_polls SET last_checked_at = ? WHERE id = ?`,
		time.Now().UTC(), id,
	)
	return err
}

// ---------------------------------------------------------------------------
// Pruning
// ---------------------------------------------------------------------------

// PruneOlderThan deletes logs older than the given duration.
func (s *Store) PruneOlderThan(d time.Duration) (int64, error) {
	cutoff := time.Now().UTC().Add(-d)
	res, err := s.db.Exec(`DELETE FROM container_logs WHERE started_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	s.db.Exec(`DELETE FROM actions WHERE created_at < ?`, cutoff)
	return res.RowsAffected()
}

// StartPruneLoop runs a background goroutine that prunes logs older than maxAge
// every interval. Cancel the context to stop it.
func (s *Store) StartPruneLoop(ctx context.Context, interval, maxAge time.Duration) {
	if n, err := s.PruneOlderThan(maxAge); err != nil {
		slog.Error("prune failed", "error", err)
	} else if n > 0 {
		slog.Info("pruned old log entries", "count", n)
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
					slog.Error("prune failed", "error", err)
				} else if n > 0 {
					slog.Info("pruned old log entries", "count", n)
				}
			}
		}
	}()
}

// DB returns the underlying database connection for use by other packages.
func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) Close() error {
	return s.db.Close()
}
