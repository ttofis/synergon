package store

import "time"

// QueueItem represents a queued container run request.
type QueueItem struct {
	ID          int64     `json:"id"`
	Image       string    `json:"image"`
	Command     string    `json:"command,omitempty"`
	Name        string    `json:"name,omitempty"`
	Environment string    `json:"environment"`
	TimeoutSec  int       `json:"timeout_sec"`
	MemoryMB    int64     `json:"memory_mb"`
	CPUs        int64     `json:"cpus"`
	Pool        string    `json:"pool"`
	CreatedAt   time.Time `json:"created_at"`
}

// EnqueueContainer inserts a run request into the queue and returns its ID.
func (s *Store) EnqueueContainer(image, command, name, environment string, timeoutSec int, memoryMB, cpus int64, pool string) (int64, error) {
	if environment == "" {
		environment = "global"
	}
	if pool == "" {
		pool = "dedicated"
	}
	res, err := s.db.Exec(
		`INSERT INTO queue (image, command, name, environment, timeout_sec, memory_mb, cpus, pool) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		image, command, name, environment, timeoutSec, memoryMB, cpus, pool,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ListQueue returns all queued items ordered by creation time (FIFO).
// If environment is "global" or empty, returns all items.
func (s *Store) ListQueue(environment string) ([]QueueItem, error) {
	query := `SELECT id, image, command, name, environment, timeout_sec, memory_mb, cpus, pool, created_at FROM queue`
	var args []any
	if environment != "" && environment != "global" {
		query += " WHERE environment = ?"
		args = append(args, environment)
	}
	query += " ORDER BY id ASC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []QueueItem
	for rows.Next() {
		var q QueueItem
		if err := rows.Scan(&q.ID, &q.Image, &q.Command, &q.Name, &q.Environment, &q.TimeoutSec, &q.MemoryMB, &q.CPUs, &q.Pool, &q.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, q)
	}
	return items, rows.Err()
}

// PeekQueue returns all queued items in FIFO order (oldest first).
func (s *Store) PeekQueue() ([]QueueItem, error) {
	return s.ListQueue("")
}

// DeleteQueueItem removes a single item from the queue by ID.
// Returns true if a row was deleted.
func (s *Store) DeleteQueueItem(id int64) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM queue WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ClearQueue removes all items from the queue.
// If environment is "global" or empty, clears all items.
// Returns the number of items removed.
func (s *Store) ClearQueue(environment string) (int64, error) {
	query := `DELETE FROM queue`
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
