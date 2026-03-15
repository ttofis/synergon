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
// If before > 0, only returns actions with id < before (cursor pagination).
func (s *Store) RecentActions(limit int, environment string, before int64) ([]Action, error) {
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

	query := `SELECT id, action, detail, ip, environment, created_at FROM actions`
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
