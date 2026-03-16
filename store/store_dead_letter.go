package store

import "time"

// DeadLetterItem represents a queue item that was moved to the dead-letter queue.
type DeadLetterItem struct {
	ID             int64     `json:"id"`
	QueueID        int64     `json:"queue_id"`
	Image          string    `json:"image"`
	Command        string    `json:"command,omitempty"`
	Name           string    `json:"name,omitempty"`
	Environment    string    `json:"environment"`
	TimeoutSec     int       `json:"timeout_sec"`
	MemoryMB       int64     `json:"memory_mb"`
	CPUs           int64     `json:"cpus"`
	Pool           string    `json:"pool"`
	Reason         string    `json:"reason"`
	QueuedAt       time.Time `json:"queued_at"`
	DeadLetteredAt time.Time `json:"dead_lettered_at"`
}

// InsertDeadLetter moves a queue item to the dead-letter queue with the given reason.
func (s *Store) InsertDeadLetter(item QueueItem, reason string) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO dead_letter_queue (queue_id, image, command, name, environment, timeout_sec, memory_mb, cpus, pool, reason, queued_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.Image, item.Command, item.Name, item.Environment,
		item.TimeoutSec, item.MemoryMB, item.CPUs, item.Pool, reason, item.CreatedAt,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ListDeadLetters returns all dead-letter items, optionally filtered by environment.
func (s *Store) ListDeadLetters(environment string) ([]DeadLetterItem, error) {
	query := `SELECT id, queue_id, image, command, name, environment, timeout_sec, memory_mb, cpus, pool, reason, queued_at, dead_lettered_at FROM dead_letter_queue`
	var args []any
	if environment != "" && environment != "global" {
		query += " WHERE environment = ?"
		args = append(args, environment)
	}
	query += " ORDER BY id DESC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []DeadLetterItem
	for rows.Next() {
		var d DeadLetterItem
		if err := rows.Scan(&d.ID, &d.QueueID, &d.Image, &d.Command, &d.Name, &d.Environment,
			&d.TimeoutSec, &d.MemoryMB, &d.CPUs, &d.Pool, &d.Reason, &d.QueuedAt, &d.DeadLetteredAt); err != nil {
			return nil, err
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

// DeleteDeadLetter removes a single dead-letter item by ID.
func (s *Store) DeleteDeadLetter(id int64) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM dead_letter_queue WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ClearDeadLetters removes all dead-letter items, optionally filtered by environment.
func (s *Store) ClearDeadLetters(environment string) (int64, error) {
	query := `DELETE FROM dead_letter_queue`
	var args []any
	if environment != "" && environment != "global" {
		query += " WHERE environment = ?"
		args = append(args, environment)
	}
	res, err := s.db.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
