package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"time"
)

// Engine provides encrypted key-value storage backed by a SQL database.
// Secrets are scoped to environments via a composite (environment, name) key.
type Engine struct {
	db  *sql.DB
	gcm cipher.AEAD
}

// New creates a secrets engine using the given database and 32-byte AES key.
func New(db *sql.DB, key []byte) (*Engine, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("secrets: creating cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secrets: creating GCM: %w", err)
	}
	return &Engine{db: db, gcm: gcm}, nil
}

// Put stores or updates an encrypted secret within an environment.
func (e *Engine) Put(environment, name, value string) error {
	encrypted, err := e.encrypt([]byte(value))
	if err != nil {
		return err
	}
	_, err = e.db.Exec(
		`INSERT INTO secrets (environment, name, value, updated_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT(environment, name) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		environment, name, encrypted, time.Now().UTC(),
	)
	return err
}

// Get retrieves and decrypts a secret. Returns sql.ErrNoRows if not found.
func (e *Engine) Get(environment, name string) (string, error) {
	var encrypted string
	err := e.db.QueryRow(
		`SELECT value FROM secrets WHERE environment = ? AND name = ?`,
		environment, name,
	).Scan(&encrypted)
	if err != nil {
		return "", err
	}
	plaintext, err := e.decrypt(encrypted)
	if err != nil {
		return "", fmt.Errorf("secrets: decrypting %q/%q: %w", environment, name, err)
	}
	return string(plaintext), nil
}

// Delete removes a secret by environment and name.
func (e *Engine) Delete(environment, name string) error {
	_, err := e.db.Exec(
		`DELETE FROM secrets WHERE environment = ? AND name = ?`,
		environment, name,
	)
	return err
}

// List returns all secret names within an environment (not values).
func (e *Engine) List(environment string) ([]string, error) {
	rows, err := e.db.Query(
		`SELECT name FROM secrets WHERE environment = ? ORDER BY name`,
		environment,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

// DeleteByEnvironment removes all secrets in an environment.
func (e *Engine) DeleteByEnvironment(environment string) error {
	_, err := e.db.Exec(`DELETE FROM secrets WHERE environment = ?`, environment)
	return err
}

// GetAll retrieves and decrypts all secrets in an environment as key-value pairs.
func (e *Engine) GetAll(environment string) (map[string]string, error) {
	rows, err := e.db.Query(
		`SELECT name, value FROM secrets WHERE environment = ? ORDER BY name`,
		environment,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]string)
	for rows.Next() {
		var name, encrypted string
		if err := rows.Scan(&name, &encrypted); err != nil {
			return nil, err
		}
		plaintext, err := e.decrypt(encrypted)
		if err != nil {
			return nil, fmt.Errorf("secrets: decrypting %q/%q: %w", environment, name, err)
		}
		result[name] = string(plaintext)
	}
	return result, rows.Err()
}

func (e *Engine) encrypt(plaintext []byte) (string, error) {
	nonce := make([]byte, e.gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("secrets: generating nonce: %w", err)
	}
	ciphertext := e.gcm.Seal(nonce, nonce, plaintext, nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

func (e *Engine) decrypt(encoded string) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("secrets: base64 decode: %w", err)
	}
	nonceSize := e.gcm.NonceSize()
	if len(data) < nonceSize {
		return nil, fmt.Errorf("secrets: ciphertext too short")
	}
	return e.gcm.Open(nil, data[:nonceSize], data[nonceSize:], nil)
}
