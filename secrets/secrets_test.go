package secrets

import (
	"crypto/rand"
	"database/sql"
	"os"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/pressly/goose/v3"
)

func testEngine(t *testing.T) *Engine {
	t.Helper()
	f, err := os.CreateTemp("", "secrets-test-*.db")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	t.Cleanup(func() { os.Remove(f.Name()) })

	db, err := sql.Open("sqlite3", f.Name()+"?_journal_mode=WAL")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	goose.SetBaseFS(os.DirFS("../store/migrations"))
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(db, "."); err != nil {
		t.Fatal(err)
	}

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}

	eng, err := New(db, key)
	if err != nil {
		t.Fatal(err)
	}
	return eng
}

func TestPutAndGet(t *testing.T) {
	eng := testEngine(t)

	if err := eng.Put("global", "mykey", "myvalue"); err != nil {
		t.Fatalf("Put: %v", err)
	}

	val, err := eng.Get("global", "mykey")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if val != "myvalue" {
		t.Errorf("expected myvalue, got %s", val)
	}
}

func TestPutOverwrites(t *testing.T) {
	eng := testEngine(t)

	eng.Put("global", "key", "v1")
	eng.Put("global", "key", "v2")

	val, _ := eng.Get("global", "key")
	if val != "v2" {
		t.Errorf("expected v2 after overwrite, got %s", val)
	}
}

func TestGetNotFound(t *testing.T) {
	eng := testEngine(t)

	_, err := eng.Get("global", "nonexistent")
	if err != sql.ErrNoRows {
		t.Errorf("expected sql.ErrNoRows, got %v", err)
	}
}

func TestDelete(t *testing.T) {
	eng := testEngine(t)

	eng.Put("global", "key", "val")
	if err := eng.Delete("global", "key"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	_, err := eng.Get("global", "key")
	if err != sql.ErrNoRows {
		t.Errorf("expected not found after delete, got %v", err)
	}
}

func TestList(t *testing.T) {
	eng := testEngine(t)

	eng.Put("global", "b", "1")
	eng.Put("global", "a", "2")
	eng.Put("global", "c", "3")

	names, err := eng.List("global")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(names) != 3 {
		t.Fatalf("expected 3 names, got %d", len(names))
	}
	if names[0] != "a" || names[1] != "b" || names[2] != "c" {
		t.Errorf("expected [a b c], got %v", names)
	}
}

func TestEnvironmentIsolation(t *testing.T) {
	eng := testEngine(t)

	// Create a test environment
	eng.db.Exec(`INSERT INTO environments (name) VALUES ('staging')`)

	eng.Put("global", "key", "global-val")
	eng.Put("staging", "key", "staging-val")

	gVal, _ := eng.Get("global", "key")
	sVal, _ := eng.Get("staging", "key")

	if gVal != "global-val" {
		t.Errorf("expected global-val, got %s", gVal)
	}
	if sVal != "staging-val" {
		t.Errorf("expected staging-val, got %s", sVal)
	}

	// List should only return keys from the specified environment
	gNames, _ := eng.List("global")
	sNames, _ := eng.List("staging")
	if len(gNames) != 1 || len(sNames) != 1 {
		t.Errorf("expected 1 key per env, got global=%d staging=%d", len(gNames), len(sNames))
	}
}

func TestDeleteByEnvironment(t *testing.T) {
	eng := testEngine(t)

	eng.db.Exec(`INSERT INTO environments (name) VALUES ('staging')`)

	eng.Put("staging", "a", "1")
	eng.Put("staging", "b", "2")
	eng.Put("global", "c", "3")

	if err := eng.DeleteByEnvironment("staging"); err != nil {
		t.Fatalf("DeleteByEnvironment: %v", err)
	}

	names, _ := eng.List("staging")
	if len(names) != 0 {
		t.Errorf("expected 0 staging secrets, got %d", len(names))
	}

	// Global should be unaffected
	gNames, _ := eng.List("global")
	if len(gNames) != 1 {
		t.Errorf("expected 1 global secret, got %d", len(gNames))
	}
}

func TestGetAll(t *testing.T) {
	eng := testEngine(t)

	eng.Put("global", "A", "1")
	eng.Put("global", "B", "2")

	all, err := eng.GetAll("global")
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2, got %d", len(all))
	}
	if all["A"] != "1" || all["B"] != "2" {
		t.Errorf("unexpected values: %v", all)
	}
}

func TestEncryptedAtRest(t *testing.T) {
	eng := testEngine(t)

	eng.Put("global", "secret", "super-secret-password")

	var raw string
	err := eng.db.QueryRow(
		`SELECT value FROM secrets WHERE environment = ? AND name = ?`, "global", "secret",
	).Scan(&raw)
	if err != nil {
		t.Fatal(err)
	}
	if raw == "super-secret-password" {
		t.Error("value stored in plaintext — encryption not working")
	}
}

func TestWrongKeyCannotDecrypt(t *testing.T) {
	eng := testEngine(t)
	eng.Put("global", "key", "secret-value")

	key2 := make([]byte, 32)
	rand.Read(key2)
	eng2, err := New(eng.db, key2)
	if err != nil {
		t.Fatal(err)
	}

	_, err = eng2.Get("global", "key")
	if err == nil {
		t.Error("expected decryption to fail with wrong key")
	}
}
