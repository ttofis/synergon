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

// Put stores or updates an encrypted secret.
func (e *Engine) Put(name, value string) error {
	encrypted, err := e.encrypt([]byte(value))
	if err != nil {
		return err
	}
	_, err = e.db.Exec(
		`INSERT INTO secrets (name, value, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(name) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		name, encrypted, time.Now().UTC(),
	)
	return err
}

// Get retrieves and decrypts a secret. Returns sql.ErrNoRows if not found.
func (e *Engine) Get(name string) (string, error) {
	var encrypted string
	err := e.db.QueryRow(`SELECT value FROM secrets WHERE name = ?`, name).Scan(&encrypted)
	if err != nil {
		return "", err
	}
	plaintext, err := e.decrypt(encrypted)
	if err != nil {
		return "", fmt.Errorf("secrets: decrypting %q: %w", name, err)
	}
	return string(plaintext), nil
}

// Delete removes a secret by name.
func (e *Engine) Delete(name string) error {
	_, err := e.db.Exec(`DELETE FROM secrets WHERE name = ?`, name)
	return err
}

// List returns all stored secret names (not values).
func (e *Engine) List() ([]string, error) {
	rows, err := e.db.Query(`SELECT name FROM secrets ORDER BY name`)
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
