package store

import "time"

type Action struct {
	ID          int64     `json:"id"`
	Action      string    `json:"action"`
	Detail      string    `json:"detail"`
	IP          string    `json:"ip"`
	Environment string    `json:"environment"`
	CreatedAt   time.Time `json:"created_at"`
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
