package store

import (
	"fmt"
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

func mustAction(t *testing.T, s *Store, action string) int64 {
	t.Helper()
	id, err := s.InsertAction(action, "test", "127.0.0.1")
	if err != nil {
		t.Fatalf("InsertAction: %v", err)
	}
	return id
}

func TestInsertAndFinish(t *testing.T) {
	s := tempStore(t)
	actionID := mustAction(t, s, "containers.run")

	id, err := s.InsertLog(actionID, "abc123", "alpine:latest", "[echo hello]")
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
	if l.ActionID != actionID {
		t.Errorf("expected action_id %d, got %d", actionID, l.ActionID)
	}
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
	a := mustAction(t, s, "containers.run")

	s.InsertLog(a, "first", "img:1", "cmd1")
	s.InsertLog(a, "second", "img:2", "cmd2")
	s.InsertLog(a, "third", "img:3", "cmd3")

	logs, err := s.RecentLogs(2)
	if err != nil {
		t.Fatalf("RecentLogs: %v", err)
	}
	if len(logs) != 2 {
		t.Fatalf("expected 2 logs, got %d", len(logs))
	}
	if logs[0].ContainerID != "third" {
		t.Errorf("expected third first, got %s", logs[0].ContainerID)
	}
	if logs[1].ContainerID != "second" {
		t.Errorf("expected second next, got %s", logs[1].ContainerID)
	}
}

func TestRecentLogsDefaultLimit(t *testing.T) {
	s := tempStore(t)

	logs, err := s.RecentLogs(0)
	if err != nil {
		t.Fatalf("RecentLogs: %v", err)
	}
	if logs != nil {
		t.Errorf("expected nil, got %v", logs)
	}
}

func TestRecordImagePull(t *testing.T) {
	s := tempStore(t)

	// Record a pull
	err := s.RecordImagePull("alpine:latest", "sha256:aaa", 7)
	if err != nil {
		t.Fatalf("RecordImagePull: %v", err)
	}

	// Verify it's recorded
	pulls, err := s.ImagePullHistory("alpine:latest", 10)
	if err != nil {
		t.Fatalf("ImagePullHistory: %v", err)
	}
	if len(pulls) != 1 {
		t.Fatalf("expected 1 pull, got %d", len(pulls))
	}
	if pulls[0].Image != "alpine:latest" {
		t.Errorf("expected alpine:latest, got %s", pulls[0].Image)
	}
	if pulls[0].Digest != "sha256:aaa" {
		t.Errorf("expected sha256:aaa, got %s", pulls[0].Digest)
	}
}

func TestRecordImagePullPrunes(t *testing.T) {
	s := tempStore(t)

	// Record 5 pulls with keepN=3
	for i := range 5 {
		err := s.RecordImagePull("alpine:latest", fmt.Sprintf("sha256:%d", i), 3)
		if err != nil {
			t.Fatalf("RecordImagePull(%d): %v", i, err)
		}
	}

	pulls, err := s.ImagePullHistory("alpine:latest", 10)
	if err != nil {
		t.Fatalf("ImagePullHistory: %v", err)
	}
	if len(pulls) != 3 {
		t.Fatalf("expected 3 pulls after pruning, got %d", len(pulls))
	}
	// Newest first
	if pulls[0].Digest != "sha256:4" {
		t.Errorf("expected newest digest sha256:4, got %s", pulls[0].Digest)
	}
}

func TestImagePullHistoryDefaultLimit(t *testing.T) {
	s := tempStore(t)

	// No pulls recorded — should return nil
	pulls, err := s.ImagePullHistory("nonexistent", 0)
	if err != nil {
		t.Fatalf("ImagePullHistory: %v", err)
	}
	if pulls != nil {
		t.Errorf("expected nil, got %v", pulls)
	}
}

func TestIsImageAllowed(t *testing.T) {
	s := tempStore(t)

	// Not pulled yet
	allowed, err := s.IsImageAllowed("alpine:latest")
	if err != nil {
		t.Fatalf("IsImageAllowed: %v", err)
	}
	if allowed {
		t.Error("expected not allowed before any pull")
	}

	// Pull it
	s.RecordImagePull("alpine:latest", "sha256:aaa", 7)

	allowed, err = s.IsImageAllowed("alpine:latest")
	if err != nil {
		t.Fatalf("IsImageAllowed: %v", err)
	}
	if !allowed {
		t.Error("expected allowed after pull")
	}

	// Different image should still be disallowed
	allowed, err = s.IsImageAllowed("ubuntu:latest")
	if err != nil {
		t.Fatalf("IsImageAllowed: %v", err)
	}
	if allowed {
		t.Error("expected ubuntu not allowed")
	}
}

func TestPreviousPullDigest(t *testing.T) {
	s := tempStore(t)

	// No pulls — should error
	_, err := s.PreviousPullDigest("alpine:latest")
	if err == nil {
		t.Fatal("expected error when no previous pull exists")
	}

	// One pull — still no previous
	s.RecordImagePull("alpine:latest", "sha256:aaa", 7)
	_, err = s.PreviousPullDigest("alpine:latest")
	if err == nil {
		t.Fatal("expected error with only one pull")
	}

	// Two pulls — previous should be the first one
	s.RecordImagePull("alpine:latest", "sha256:bbb", 7)
	digest, err := s.PreviousPullDigest("alpine:latest")
	if err != nil {
		t.Fatalf("PreviousPullDigest: %v", err)
	}
	if digest != "sha256:aaa" {
		t.Errorf("expected sha256:aaa, got %s", digest)
	}
}

func TestPruneOlderThan(t *testing.T) {
	s := tempStore(t)
	a := mustAction(t, s, "containers.run")

	// Insert a log then backdate it via direct SQL
	id, _ := s.InsertLog(a, "old-container", "alpine:latest", "echo hi")
	s.db.Exec(`UPDATE container_logs SET started_at = datetime('now', '-10 days') WHERE id = ?`, id)

	// Insert a recent log
	s.InsertLog(a, "new-container", "alpine:latest", "echo hi")

	// Prune anything older than 7 days
	n, err := s.PruneOlderThan(7 * 24 * time.Hour)
	if err != nil {
		t.Fatalf("PruneOlderThan: %v", err)
	}
	if n != 1 {
		t.Errorf("expected 1 pruned, got %d", n)
	}

	// Only the new log should remain
	logs, _ := s.RecentLogs(10)
	if len(logs) != 1 {
		t.Fatalf("expected 1 log remaining, got %d", len(logs))
	}
	if logs[0].ContainerID != "new-container" {
		t.Errorf("expected new-container, got %s", logs[0].ContainerID)
	}
}

func TestInsertActionAndRecentActions(t *testing.T) {
	s := tempStore(t)

	id, err := s.InsertAction("images.pull", "alpine:latest", "10.0.0.1")
	if err != nil {
		t.Fatalf("InsertAction: %v", err)
	}
	if id <= 0 {
		t.Fatalf("expected positive ID, got %d", id)
	}

	actions, err := s.RecentActions(10)
	if err != nil {
		t.Fatalf("RecentActions: %v", err)
	}
	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if actions[0].Action != "images.pull" {
		t.Errorf("expected images.pull, got %s", actions[0].Action)
	}
	if actions[0].IP != "10.0.0.1" {
		t.Errorf("expected 10.0.0.1, got %s", actions[0].IP)
	}
}
