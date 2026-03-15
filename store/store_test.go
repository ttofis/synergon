package store

import (
	"os"
	"testing"
	"time"
)

func tempStore(t *testing.T) *Store {
	t.Helper()
	f, err := os.CreateTemp("", "launcher-test-*.db")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	t.Cleanup(func() { os.Remove(f.Name()) })

	s, err := New(f.Name())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestInsertAndFinish(t *testing.T) {
	s := tempStore(t)

	id, err := s.InsertLog("abc123", "alpine:latest", "[echo hello]")
	if err != nil {
		t.Fatalf("InsertLog: %v", err)
	}
	if id <= 0 {
		t.Fatalf("expected positive ID, got %d", id)
	}

	err = s.FinishLog(id, 0, time.Now().UTC(), 1.5)
	if err != nil {
		t.Fatalf("FinishLog: %v", err)
	}

	logs, err := s.RecentLogs(10)
	if err != nil {
		t.Fatalf("RecentLogs: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("expected 1 log, got %d", len(logs))
	}

	l := logs[0]
	if l.ContainerID != "abc123" {
		t.Errorf("expected container_id abc123, got %s", l.ContainerID)
	}
	if l.Image != "alpine:latest" {
		t.Errorf("expected image alpine:latest, got %s", l.Image)
	}
	if l.ExitCode == nil || *l.ExitCode != 0 {
		t.Errorf("expected exit_code 0, got %v", l.ExitCode)
	}
	if l.DurationSec == nil || *l.DurationSec != 1.5 {
		t.Errorf("expected duration 1.5, got %v", l.DurationSec)
	}
}

func TestRecentLogsOrder(t *testing.T) {
	s := tempStore(t)

	s.InsertLog("first", "img:1", "cmd1")
	s.InsertLog("second", "img:2", "cmd2")
	s.InsertLog("third", "img:3", "cmd3")

	logs, err := s.RecentLogs(2)
	if err != nil {
		t.Fatalf("RecentLogs: %v", err)
	}
	if len(logs) != 2 {
		t.Fatalf("expected 2 logs, got %d", len(logs))
	}
	// Most recent first
	if logs[0].ContainerID != "third" {
		t.Errorf("expected third first, got %s", logs[0].ContainerID)
	}
	if logs[1].ContainerID != "second" {
		t.Errorf("expected second next, got %s", logs[1].ContainerID)
	}
}

func TestRecentLogsDefaultLimit(t *testing.T) {
	s := tempStore(t)

	// Should not panic with 0 limit
	logs, err := s.RecentLogs(0)
	if err != nil {
		t.Fatalf("RecentLogs: %v", err)
	}
	if logs != nil {
		t.Errorf("expected nil, got %v", logs)
	}
}
