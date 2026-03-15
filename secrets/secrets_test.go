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

	// Run migrations from the store package
	goose.SetBaseFS(os.DirFS("../store/migrations"))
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

	if err := eng.Put("mykey", "myvalue"); err != nil {
		t.Fatalf("Put: %v", err)
	}

	val, err := eng.Get("mykey")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if val != "myvalue" {
		t.Errorf("expected myvalue, got %s", val)
	}
}

func TestPutOverwrites(t *testing.T) {
	eng := testEngine(t)

	eng.Put("key", "v1")
	eng.Put("key", "v2")

	val, _ := eng.Get("key")
	if val != "v2" {
		t.Errorf("expected v2 after overwrite, got %s", val)
	}
}

func TestGetNotFound(t *testing.T) {
	eng := testEngine(t)

	_, err := eng.Get("nonexistent")
	if err != sql.ErrNoRows {
		t.Errorf("expected sql.ErrNoRows, got %v", err)
	}
}

func TestDelete(t *testing.T) {
	eng := testEngine(t)

	eng.Put("key", "val")
	if err := eng.Delete("key"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	_, err := eng.Get("key")
	if err != sql.ErrNoRows {
		t.Errorf("expected not found after delete, got %v", err)
	}
}

func TestList(t *testing.T) {
	eng := testEngine(t)

	eng.Put("b", "1")
	eng.Put("a", "2")
	eng.Put("c", "3")

	names, err := eng.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(names) != 3 {
		t.Fatalf("expected 3 names, got %d", len(names))
	}
	// Should be sorted by name
	if names[0] != "a" || names[1] != "b" || names[2] != "c" {
		t.Errorf("expected [a b c], got %v", names)
	}
}

func TestEncryptedAtRest(t *testing.T) {
	eng := testEngine(t)

	eng.Put("secret", "super-secret-password")

	// Read raw value from DB — it should NOT be plaintext
	var raw string
	err := eng.db.QueryRow(`SELECT value FROM secrets WHERE name = ?`, "secret").Scan(&raw)
	if err != nil {
		t.Fatal(err)
	}
	if raw == "super-secret-password" {
		t.Error("value stored in plaintext — encryption not working")
	}
}

func TestWrongKeyCannotDecrypt(t *testing.T) {
	eng := testEngine(t)
	eng.Put("key", "secret-value")

	// Create a new engine with a different key, same DB
	key2 := make([]byte, 32)
	rand.Read(key2)
	eng2, err := New(eng.db, key2)
	if err != nil {
		t.Fatal(err)
	}

	_, err = eng2.Get("key")
	if err == nil {
		t.Error("expected decryption to fail with wrong key")
	}
}
