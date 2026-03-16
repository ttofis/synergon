package store

import (
	"database/sql"
	"time"
)

// CronJob represents a scheduled container run.
type CronJob struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	Schedule    string       `json:"schedule,omitempty"`
	IntervalSec int          `json:"interval_sec,omitempty"`
	Image       string       `json:"image"`
	Command     string       `json:"command,omitempty"`
	Environment string       `json:"environment"`
	TimeoutSec  int          `json:"timeout_sec"`
	MemoryMB    int64        `json:"memory_mb"`
	CPUs        int64        `json:"cpus"`
	Pool        string       `json:"pool"`
	Force       bool         `json:"force"`
	LastRunAt   sql.NullTime `json:"last_run_at"`
	NextRunAt   time.Time    `json:"next_run_at"`
	CreatedAt   time.Time    `json:"created_at"`
}

const cronColumns = `id, name, schedule, interval_sec, image, command, environment, timeout_sec, memory_mb, cpus, pool, force, last_run_at, next_run_at, created_at`

func scanCron(scanner interface{ Scan(...any) error }) (CronJob, error) {
	var j CronJob
	err := scanner.Scan(&j.ID, &j.Name, &j.Schedule, &j.IntervalSec, &j.Image, &j.Command, &j.Environment, &j.TimeoutSec, &j.MemoryMB, &j.CPUs, &j.Pool, &j.Force, &j.LastRunAt, &j.NextRunAt, &j.CreatedAt)
	return j, err
}

// CreateCron inserts a new cron job and returns its ID.
func (s *Store) CreateCron(name, schedule string, intervalSec int, image, command, environment string, timeoutSec int, memoryMB, cpus int64, pool string, force bool, nextRunAt time.Time) (int64, error) {
	if environment == "" {
		environment = "global"
	}
	if pool == "" {
		pool = "dedicated"
	}
	res, err := s.db.Exec(
		`INSERT INTO crons (name, schedule, interval_sec, image, command, environment, timeout_sec, memory_mb, cpus, pool, force, next_run_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		name, schedule, intervalSec, image, command, environment, timeoutSec, memoryMB, cpus, pool, force, nextRunAt.UTC(),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ListCrons returns all cron jobs ordered by next_run_at (soonest first).
func (s *Store) ListCrons() ([]CronJob, error) {
	rows, err := s.db.Query(`SELECT ` + cronColumns + ` FROM crons ORDER BY next_run_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var jobs []CronJob
	for rows.Next() {
		j, err := scanCron(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

// GetCron returns a cron job by name.
func (s *Store) GetCron(name string) (*CronJob, error) {
	j, err := scanCron(s.db.QueryRow(`SELECT `+cronColumns+` FROM crons WHERE name = ?`, name))
	if err != nil {
		return nil, err
	}
	return &j, nil
}

// DeleteCron removes a cron job by name. Returns true if a row was deleted.
func (s *Store) DeleteCron(name string) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM crons WHERE name = ?`, name)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// DueCrons returns all cron jobs whose next_run_at is at or before the given time.
func (s *Store) DueCrons(now time.Time) ([]CronJob, error) {
	rows, err := s.db.Query(`SELECT `+cronColumns+` FROM crons WHERE next_run_at <= ? ORDER BY next_run_at ASC`, now.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var jobs []CronJob
	for rows.Next() {
		j, err := scanCron(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

// UpdateCronNextRun sets the next_run_at for a cron job by name.
func (s *Store) UpdateCronNextRun(name string, nextRunAt time.Time) (bool, error) {
	res, err := s.db.Exec(`UPDATE crons SET next_run_at = ? WHERE name = ?`, nextRunAt.UTC(), name)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// MarkCronRan updates last_run_at and next_run_at after a cron fires.
func (s *Store) MarkCronRan(name string, ranAt, nextRunAt time.Time) error {
	_, err := s.db.Exec(`UPDATE crons SET last_run_at = ?, next_run_at = ? WHERE name = ?`, ranAt.UTC(), nextRunAt.UTC(), name)
	return err
}
