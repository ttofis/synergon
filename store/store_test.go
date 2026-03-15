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
	id, err := s.InsertAction(action, "test", "127.0.0.1", "global")
	if err != nil {
		t.Fatalf("InsertAction: %v", err)
	}
	return id
}

// ---------------------------------------------------------------------------
// Container logs
// ---------------------------------------------------------------------------

func TestInsertAndFinish(t *testing.T) {
	s := tempStore(t)
	actionID := mustAction(t, s, "containers.run")

	id, err := s.InsertLog(actionID, "abc123", "alpine:latest", "[echo hello]", "global")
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

	logs, err := s.RecentLogs(10, "global")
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
	if l.Environment != "global" {
		t.Errorf("expected environment global, got %s", l.Environment)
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

	s.InsertLog(a, "first", "img:1", "cmd1", "global")
	s.InsertLog(a, "second", "img:2", "cmd2", "global")
	s.InsertLog(a, "third", "img:3", "cmd3", "global")

	logs, err := s.RecentLogs(2, "global")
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

	logs, err := s.RecentLogs(0, "global")
	if err != nil {
		t.Fatalf("RecentLogs: %v", err)
	}
	if logs != nil {
		t.Errorf("expected nil, got %v", logs)
	}
}

func TestRecentLogsEnvironmentFilter(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")
	a := mustAction(t, s, "containers.run")

	s.InsertLog(a, "g1", "img", "cmd", "global")
	s.InsertLog(a, "s1", "img", "cmd", "staging")
	s.InsertLog(a, "s2", "img", "cmd", "staging")

	// Global returns all
	all, _ := s.RecentLogs(10, "global")
	if len(all) != 3 {
		t.Errorf("expected 3 logs for global, got %d", len(all))
	}

	// Staging returns only staging
	staging, _ := s.RecentLogs(10, "staging")
	if len(staging) != 2 {
		t.Errorf("expected 2 logs for staging, got %d", len(staging))
	}
}

// ---------------------------------------------------------------------------
// Image pulls
// ---------------------------------------------------------------------------

func TestRecordImagePull(t *testing.T) {
	s := tempStore(t)

	err := s.RecordImagePull("alpine:latest", "sha256:aaa", "global", 7)
	if err != nil {
		t.Fatalf("RecordImagePull: %v", err)
	}

	pulls, err := s.ImagePullHistory("alpine:latest", 10, "global")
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
	if pulls[0].Environment != "global" {
		t.Errorf("expected global, got %s", pulls[0].Environment)
	}
}

func TestRecordImagePullPrunes(t *testing.T) {
	s := tempStore(t)

	for i := range 5 {
		err := s.RecordImagePull("alpine:latest", fmt.Sprintf("sha256:%d", i), "global", 3)
		if err != nil {
			t.Fatalf("RecordImagePull(%d): %v", i, err)
		}
	}

	pulls, err := s.ImagePullHistory("alpine:latest", 10, "global")
	if err != nil {
		t.Fatalf("ImagePullHistory: %v", err)
	}
	if len(pulls) != 3 {
		t.Fatalf("expected 3 pulls after pruning, got %d", len(pulls))
	}
	if pulls[0].Digest != "sha256:4" {
		t.Errorf("expected newest digest sha256:4, got %s", pulls[0].Digest)
	}
}

func TestImagePullHistoryDefaultLimit(t *testing.T) {
	s := tempStore(t)

	pulls, err := s.ImagePullHistory("nonexistent", 0, "global")
	if err != nil {
		t.Fatalf("ImagePullHistory: %v", err)
	}
	if pulls != nil {
		t.Errorf("expected nil, got %v", pulls)
	}
}

func TestIsImageAllowed(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")

	// Not pulled yet
	allowed, err := s.IsImageAllowed("alpine:latest", "global")
	if err != nil {
		t.Fatalf("IsImageAllowed: %v", err)
	}
	if allowed {
		t.Error("expected not allowed before any pull")
	}

	// Pull in global
	s.RecordImagePull("alpine:latest", "sha256:aaa", "global", 7)

	// Should be allowed in global
	allowed, _ = s.IsImageAllowed("alpine:latest", "global")
	if !allowed {
		t.Error("expected allowed in global after pull")
	}

	// Should also be allowed in staging (global applies everywhere)
	allowed, _ = s.IsImageAllowed("alpine:latest", "staging")
	if !allowed {
		t.Error("expected allowed in staging via global pull")
	}

	// Different image should still be disallowed
	allowed, _ = s.IsImageAllowed("ubuntu:latest", "global")
	if allowed {
		t.Error("expected ubuntu not allowed")
	}
}

func TestIsImageAllowedEnvironmentScoped(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")
	s.CreateEnvironment("prod")

	// Pull in staging only
	s.RecordImagePull("myapp:latest", "sha256:aaa", "staging", 7)

	// Allowed in staging
	allowed, _ := s.IsImageAllowed("myapp:latest", "staging")
	if !allowed {
		t.Error("expected allowed in staging")
	}

	// NOT allowed in prod (only global + prod are checked)
	allowed, _ = s.IsImageAllowed("myapp:latest", "prod")
	if allowed {
		t.Error("expected NOT allowed in prod")
	}
}

func TestPreviousPullDigest(t *testing.T) {
	s := tempStore(t)

	_, err := s.PreviousPullDigest("alpine:latest", "global")
	if err == nil {
		t.Fatal("expected error when no previous pull exists")
	}

	s.RecordImagePull("alpine:latest", "sha256:aaa", "global", 7)
	_, err = s.PreviousPullDigest("alpine:latest", "global")
	if err == nil {
		t.Fatal("expected error with only one pull")
	}

	s.RecordImagePull("alpine:latest", "sha256:bbb", "global", 7)
	digest, err := s.PreviousPullDigest("alpine:latest", "global")
	if err != nil {
		t.Fatalf("PreviousPullDigest: %v", err)
	}
	if digest != "sha256:aaa" {
		t.Errorf("expected sha256:aaa, got %s", digest)
	}
}

// ---------------------------------------------------------------------------
// Environments
// ---------------------------------------------------------------------------

func TestCreateAndListEnvironments(t *testing.T) {
	s := tempStore(t)

	if err := s.CreateEnvironment("staging"); err != nil {
		t.Fatalf("CreateEnvironment: %v", err)
	}

	envs, err := s.ListEnvironments()
	if err != nil {
		t.Fatalf("ListEnvironments: %v", err)
	}

	// Should have global + staging (internal-registries is hidden)
	names := make([]string, len(envs))
	for i, e := range envs {
		names[i] = e.Name
	}
	if len(envs) != 2 {
		t.Fatalf("expected 2 environments, got %d: %v", len(envs), names)
	}
}

func TestCreateEnvironmentReservedNames(t *testing.T) {
	s := tempStore(t)

	if err := s.CreateEnvironment("global"); err == nil {
		t.Error("expected error creating 'global'")
	}
	if err := s.CreateEnvironment("internal-foo"); err == nil {
		t.Error("expected error creating 'internal-foo'")
	}
}

func TestDeleteEnvironment(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")

	if err := s.DeleteEnvironment("staging"); err != nil {
		t.Fatalf("DeleteEnvironment: %v", err)
	}

	exists, _ := s.EnvironmentExists("staging")
	if exists {
		t.Error("expected staging to be deleted")
	}
}

func TestDeleteEnvironmentProtected(t *testing.T) {
	s := tempStore(t)

	if err := s.DeleteEnvironment("global"); err == nil {
		t.Error("expected error deleting global")
	}
	if err := s.DeleteEnvironment("internal-registries"); err == nil {
		t.Error("expected error deleting internal-registries")
	}
}

func TestEnvironmentExists(t *testing.T) {
	s := tempStore(t)

	exists, _ := s.EnvironmentExists("global")
	if !exists {
		t.Error("expected global to exist")
	}

	exists, _ = s.EnvironmentExists("nonexistent")
	if exists {
		t.Error("expected nonexistent to not exist")
	}
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

func TestInsertActionAndRecentActions(t *testing.T) {
	s := tempStore(t)

	id, err := s.InsertAction("images.pull", "alpine:latest", "10.0.0.1", "global")
	if err != nil {
		t.Fatalf("InsertAction: %v", err)
	}
	if id <= 0 {
		t.Fatalf("expected positive ID, got %d", id)
	}

	actions, err := s.RecentActions(10, "global")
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
	if actions[0].Environment != "global" {
		t.Errorf("expected global, got %s", actions[0].Environment)
	}
}

func TestRecentActionsEnvironmentFilter(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")

	s.InsertAction("a1", "", "1.1.1.1", "global")
	s.InsertAction("a2", "", "1.1.1.1", "staging")
	s.InsertAction("a3", "", "1.1.1.1", "staging")

	// Global returns all
	all, _ := s.RecentActions(10, "global")
	if len(all) != 3 {
		t.Errorf("expected 3 actions for global, got %d", len(all))
	}

	// Staging returns only staging
	staging, _ := s.RecentActions(10, "staging")
	if len(staging) != 2 {
		t.Errorf("expected 2 actions for staging, got %d", len(staging))
	}
}

// ---------------------------------------------------------------------------
// Pruning
// ---------------------------------------------------------------------------

func TestPruneOlderThan(t *testing.T) {
	s := tempStore(t)
	a := mustAction(t, s, "containers.run")

	id, _ := s.InsertLog(a, "old-container", "alpine:latest", "echo hi", "global")
	s.db.Exec(`UPDATE container_logs SET started_at = datetime('now', '-10 days') WHERE id = ?`, id)

	s.InsertLog(a, "new-container", "alpine:latest", "echo hi", "global")

	n, err := s.PruneOlderThan(7 * 24 * time.Hour)
	if err != nil {
		t.Fatalf("PruneOlderThan: %v", err)
	}
	if n != 1 {
		t.Errorf("expected 1 pruned, got %d", n)
	}

	logs, _ := s.RecentLogs(10, "global")
	if len(logs) != 1 {
		t.Fatalf("expected 1 log remaining, got %d", len(logs))
	}
	if logs[0].ContainerID != "new-container" {
		t.Errorf("expected new-container, got %s", logs[0].ContainerID)
	}
}
