package store

import (
	"fmt"
	"strings"
	"time"
)

type Environment struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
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
