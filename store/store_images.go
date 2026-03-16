package store

import (
	"database/sql"
	"fmt"
	"time"
)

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

// ListImages returns distinct images showing the most recent pull for each.
func (s *Store) ListImages(environment string) ([]ImageSummary, error) {
	q := `SELECT image, digest, environment, pulled_at
	      FROM image_pulls
	      WHERE id IN (
	          SELECT MAX(id) FROM image_pulls GROUP BY image, environment
	      )
	      ORDER BY image, environment`

	rows, err := s.db.Query(q)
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

// IsImageAllowed returns true if the image has been pulled in any environment.
func (s *Store) IsImageAllowed(imageName string) (bool, error) {
	var count int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM image_pulls WHERE image = ?`,
		imageName,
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
