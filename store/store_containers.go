package store

import "time"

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

// UpdateLogActionID sets the action_id on a container log entry.
func (s *Store) UpdateLogActionID(logID, actionID int64) error {
	_, err := s.db.Exec(`UPDATE container_logs SET action_id = ? WHERE id = ?`, actionID, logID)
	return err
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
// If before > 0, only returns logs with id < before (cursor pagination).
func (s *Store) RecentLogs(limit int, environment string, before int64) ([]ContainerLog, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 1000 {
		limit = 1000
	}

	var conditions []string
	var args []any
	if environment != "" && environment != "global" {
		conditions = append(conditions, "environment = ?")
		args = append(args, environment)
	}
	if before > 0 {
		conditions = append(conditions, "id < ?")
		args = append(args, before)
	}

	query := `SELECT id, action_id, container_id, name, image, command, environment, started_at, finished_at, duration_sec, exit_code, stdout, stderr
	          FROM container_logs`
	if len(conditions) > 0 {
		query += " WHERE " + conditions[0]
		for _, c := range conditions[1:] {
			query += " AND " + c
		}
	}
	query += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit)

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
