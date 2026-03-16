package store

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func tempStore(t *testing.T) *Store {
	t.Helper()
	f, err := os.CreateTemp("", "ergon-test-*.db")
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
// DB file permissions
// ---------------------------------------------------------------------------

func TestNewCreatesFileWith0600(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/test-perms.db"

	s, err := New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	s.Close()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	perm := info.Mode().Perm()
	if perm != 0600 {
		t.Errorf("expected 0600, got %04o", perm)
	}
}

// ---------------------------------------------------------------------------
// Container logs
// ---------------------------------------------------------------------------

func TestInsertAndFinish(t *testing.T) {
	s := tempStore(t)
	actionID := mustAction(t, s, "containers.run")

	id, err := s.InsertLog(actionID, "abc123", "", "alpine:latest", "[echo hello]", "global")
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

	logs, err := s.RecentLogs(10, "global", 0)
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

	s.InsertLog(a, "first", "", "img:1", "cmd1", "global")
	s.InsertLog(a, "second", "", "img:2", "cmd2", "global")
	s.InsertLog(a, "third", "", "img:3", "cmd3", "global")

	logs, err := s.RecentLogs(2, "global", 0)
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

func TestInsertLogWithName(t *testing.T) {
	s := tempStore(t)
	actionID := mustAction(t, s, "containers.run")

	id, err := s.InsertLog(actionID, "def456", "my-worker", "alpine:latest", "[echo hello]", "global")
	if err != nil {
		t.Fatalf("InsertLog with name: %v", err)
	}
	if id <= 0 {
		t.Fatalf("expected positive ID, got %d", id)
	}

	logs, err := s.RecentLogs(10, "global", 0)
	if err != nil {
		t.Fatalf("RecentLogs: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("expected 1 log, got %d", len(logs))
	}
	if logs[0].Name != "my-worker" {
		t.Errorf("expected name my-worker, got %s", logs[0].Name)
	}
	if logs[0].ContainerID != "def456" {
		t.Errorf("expected container_id def456, got %s", logs[0].ContainerID)
	}
}

func TestRecentLogsDefaultLimit(t *testing.T) {
	s := tempStore(t)

	logs, err := s.RecentLogs(0, "global", 0)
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

	s.InsertLog(a, "g1", "", "img", "cmd", "global")
	s.InsertLog(a, "s1", "", "img", "cmd", "staging")
	s.InsertLog(a, "s2", "", "img", "cmd", "staging")

	// Global returns all
	all, _ := s.RecentLogs(10, "global", 0)
	if len(all) != 3 {
		t.Errorf("expected 3 logs for global, got %d", len(all))
	}

	// Staging returns only staging
	staging, _ := s.RecentLogs(10, "staging", 0)
	if len(staging) != 2 {
		t.Errorf("expected 2 logs for staging, got %d", len(staging))
	}
}

func TestRecentLogsCursorPagination(t *testing.T) {
	s := tempStore(t)
	a := mustAction(t, s, "containers.run")

	s.InsertLog(a, "c1", "", "img", "cmd", "global")
	s.InsertLog(a, "c2", "", "img", "cmd", "global")
	s.InsertLog(a, "c3", "", "img", "cmd", "global")

	// Get all, find the middle ID
	all, _ := s.RecentLogs(10, "global", 0)
	if len(all) != 3 {
		t.Fatalf("expected 3, got %d", len(all))
	}
	// all[0]=c3, all[1]=c2, all[2]=c1
	before := all[1].ID // c2's ID

	page, err := s.RecentLogs(10, "global", before)
	if err != nil {
		t.Fatalf("RecentLogs with before: %v", err)
	}
	if len(page) != 1 {
		t.Fatalf("expected 1 log before id %d, got %d", before, len(page))
	}
	if page[0].ContainerID != "c1" {
		t.Errorf("expected c1, got %s", page[0].ContainerID)
	}
}

func TestRecentLogsMaxLimit(t *testing.T) {
	s := tempStore(t)
	a := mustAction(t, s, "containers.run")

	for i := range 5 {
		s.InsertLog(a, fmt.Sprintf("c%d", i), "", "img", "cmd", "global")
	}

	// Requesting over 1000 should be capped (we only have 5, so just verify no error)
	logs, err := s.RecentLogs(9999, "global", 0)
	if err != nil {
		t.Fatalf("RecentLogs with large limit: %v", err)
	}
	if len(logs) != 5 {
		t.Errorf("expected 5, got %d", len(logs))
	}
}

func TestRecentActionsCursorPagination(t *testing.T) {
	s := tempStore(t)

	s.InsertAction("a1", "", "1.1.1.1", "global")
	s.InsertAction("a2", "", "1.1.1.1", "global")
	s.InsertAction("a3", "", "1.1.1.1", "global")

	all, _ := s.RecentActions(10, "global", 0)
	before := all[1].ID // a2's ID

	page, err := s.RecentActions(10, "global", before)
	if err != nil {
		t.Fatalf("RecentActions with before: %v", err)
	}
	if len(page) != 1 {
		t.Fatalf("expected 1, got %d", len(page))
	}
	if page[0].Action != "a1" {
		t.Errorf("expected a1, got %s", page[0].Action)
	}
}

func TestRecentActionsMaxLimit(t *testing.T) {
	s := tempStore(t)

	for i := range 5 {
		s.InsertAction(fmt.Sprintf("a%d", i), "", "1.1.1.1", "global")
	}

	actions, err := s.RecentActions(9999, "global", 0)
	if err != nil {
		t.Fatalf("RecentActions with large limit: %v", err)
	}
	if len(actions) != 5 {
		t.Errorf("expected 5, got %d", len(actions))
	}
}

// ---------------------------------------------------------------------------
// Image listing
// ---------------------------------------------------------------------------

func TestListImages(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")

	s.RecordImagePull("alpine:latest", "sha256:aaa", "global", 7)
	s.RecordImagePull("nginx:latest", "sha256:bbb", "staging", 7)
	s.RecordImagePull("alpine:latest", "sha256:ccc", "global", 7) // newer digest

	// List all — environment param is ignored, all images returned
	all, err := s.ListImages("")
	if err != nil {
		t.Fatalf("ListImages: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 images, got %d", len(all))
	}

	// alpine should have the latest digest
	for _, img := range all {
		if img.Image == "alpine:latest" && img.Digest != "sha256:ccc" {
			t.Errorf("expected latest digest sha256:ccc for alpine, got %s", img.Digest)
		}
	}

	// Passing an environment still returns all images
	allAgain, err := s.ListImages("staging")
	if err != nil {
		t.Fatalf("ListImages staging: %v", err)
	}
	if len(allAgain) != 2 {
		t.Fatalf("expected 2 images regardless of environment filter, got %d", len(allAgain))
	}
}

func TestListImagesEmpty(t *testing.T) {
	s := tempStore(t)

	images, err := s.ListImages("global")
	if err != nil {
		t.Fatalf("ListImages: %v", err)
	}
	if images != nil {
		t.Errorf("expected nil, got %v", images)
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

	// Not pulled yet
	allowed, err := s.IsImageAllowed("alpine:latest")
	if err != nil {
		t.Fatalf("IsImageAllowed: %v", err)
	}
	if allowed {
		t.Error("expected not allowed before any pull")
	}

	// Pull in any environment
	s.RecordImagePull("alpine:latest", "sha256:aaa", "staging", 7)

	// Should be allowed regardless of which environment it was pulled in
	allowed, _ = s.IsImageAllowed("alpine:latest")
	if !allowed {
		t.Error("expected allowed after pull")
	}

	// Different image should still be disallowed
	allowed, _ = s.IsImageAllowed("ubuntu:latest")
	if allowed {
		t.Error("expected ubuntu not allowed")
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

	actions, err := s.RecentActions(10, "global", 0)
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
	all, _ := s.RecentActions(10, "global", 0)
	if len(all) != 3 {
		t.Errorf("expected 3 actions for global, got %d", len(all))
	}

	// Staging returns only staging
	staging, _ := s.RecentActions(10, "staging", 0)
	if len(staging) != 2 {
		t.Errorf("expected 2 actions for staging, got %d", len(staging))
	}
}

// ---------------------------------------------------------------------------
// Image polls
// ---------------------------------------------------------------------------

func TestCreateAndListImagePolls(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")

	if err := s.CreateImagePoll("alpine:latest", "global", 600); err != nil {
		t.Fatalf("CreateImagePoll: %v", err)
	}
	if err := s.CreateImagePoll("nginx:latest", "staging", 300); err != nil {
		t.Fatalf("CreateImagePoll: %v", err)
	}

	// List all
	all, err := s.ListImagePolls("global")
	if err != nil {
		t.Fatalf("ListImagePolls: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 polls, got %d", len(all))
	}

	// List by environment
	staging, err := s.ListImagePolls("staging")
	if err != nil {
		t.Fatalf("ListImagePolls staging: %v", err)
	}
	if len(staging) != 1 {
		t.Fatalf("expected 1 staging poll, got %d", len(staging))
	}
	if staging[0].Image != "nginx:latest" {
		t.Errorf("expected nginx:latest, got %s", staging[0].Image)
	}
	if staging[0].IntervalSec != 300 {
		t.Errorf("expected interval 300, got %d", staging[0].IntervalSec)
	}
}

func TestCreateImagePollDuplicate(t *testing.T) {
	s := tempStore(t)

	s.CreateImagePoll("alpine:latest", "global", 600)
	err := s.CreateImagePoll("alpine:latest", "global", 300)
	if err == nil {
		t.Error("expected error creating duplicate poll")
	}
}

func TestCreateImagePollInvalidInterval(t *testing.T) {
	s := tempStore(t)

	if err := s.CreateImagePoll("alpine:latest", "global", 0); err == nil {
		t.Error("expected error for zero interval")
	}
	if err := s.CreateImagePoll("alpine:latest", "global", -1); err == nil {
		t.Error("expected error for negative interval")
	}
}

func TestUpdateImagePoll(t *testing.T) {
	s := tempStore(t)

	s.CreateImagePoll("alpine:latest", "global", 600)

	if err := s.UpdateImagePoll("alpine:latest", "global", 120); err != nil {
		t.Fatalf("UpdateImagePoll: %v", err)
	}

	polls, _ := s.ListImagePolls("global")
	if len(polls) != 1 {
		t.Fatalf("expected 1 poll, got %d", len(polls))
	}
	if polls[0].IntervalSec != 120 {
		t.Errorf("expected interval 120, got %d", polls[0].IntervalSec)
	}
}

func TestUpdateImagePollNotFound(t *testing.T) {
	s := tempStore(t)

	err := s.UpdateImagePoll("nonexistent:latest", "global", 120)
	if err == nil {
		t.Error("expected error updating nonexistent poll")
	}
}

func TestDeleteImagePoll(t *testing.T) {
	s := tempStore(t)

	s.CreateImagePoll("alpine:latest", "global", 600)

	if err := s.DeleteImagePoll("alpine:latest", "global"); err != nil {
		t.Fatalf("DeleteImagePoll: %v", err)
	}

	polls, _ := s.ListImagePolls("global")
	if len(polls) != 0 {
		t.Errorf("expected 0 polls after delete, got %d", len(polls))
	}
}

func TestDeleteImagePollNotFound(t *testing.T) {
	s := tempStore(t)

	err := s.DeleteImagePoll("nonexistent:latest", "global")
	if err == nil {
		t.Error("expected error deleting nonexistent poll")
	}
}

func TestDeleteEnvironmentCleansUpPolls(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")

	s.CreateImagePoll("alpine:latest", "staging", 600)
	s.CreateImagePoll("nginx:latest", "staging", 300)

	if err := s.DeleteEnvironment("staging"); err != nil {
		t.Fatalf("DeleteEnvironment: %v", err)
	}

	polls, _ := s.ListImagePolls("staging")
	if len(polls) != 0 {
		t.Errorf("expected 0 polls after env deletion, got %d", len(polls))
	}
}

func TestDueImagePolls(t *testing.T) {
	s := tempStore(t)

	// Create a poll that has never been checked — should be due immediately
	s.CreateImagePoll("alpine:latest", "global", 600)

	due, err := s.DueImagePolls()
	if err != nil {
		t.Fatalf("DueImagePolls: %v", err)
	}
	if len(due) != 1 {
		t.Fatalf("expected 1 due poll (never checked), got %d", len(due))
	}

	// Touch it — should no longer be due (interval=600s)
	if err := s.TouchImagePoll(due[0].ID); err != nil {
		t.Fatalf("TouchImagePoll: %v", err)
	}

	due, _ = s.DueImagePolls()
	if len(due) != 0 {
		t.Errorf("expected 0 due polls after touch, got %d", len(due))
	}

	// Backdate last_checked_at to make it due again
	s.db.Exec(`UPDATE image_polls SET last_checked_at = datetime('now', '-700 seconds') WHERE image = 'alpine:latest'`)

	due, _ = s.DueImagePolls()
	if len(due) != 1 {
		t.Errorf("expected 1 due poll after backdating, got %d", len(due))
	}
}

func TestTouchImagePoll(t *testing.T) {
	s := tempStore(t)

	s.CreateImagePoll("alpine:latest", "global", 600)

	polls, _ := s.ListImagePolls("global")
	if polls[0].LastCheckedAt != nil {
		t.Error("expected nil last_checked_at before touch")
	}

	s.TouchImagePoll(polls[0].ID)

	polls, _ = s.ListImagePolls("global")
	if polls[0].LastCheckedAt == nil {
		t.Error("expected non-nil last_checked_at after touch")
	}
}

// ---------------------------------------------------------------------------
// Container output
// ---------------------------------------------------------------------------

func TestSaveContainerOutput(t *testing.T) {
	s := tempStore(t)
	actionID := mustAction(t, s, "containers.run")

	id, err := s.InsertLog(actionID, "abc123", "", "alpine:latest", "[echo hello]", "global")
	if err != nil {
		t.Fatalf("InsertLog: %v", err)
	}

	if err := s.SaveContainerOutput(id, "hello world\n", "some error\n"); err != nil {
		t.Fatalf("SaveContainerOutput: %v", err)
	}

	output, err := s.GetLogOutput(id)
	if err != nil {
		t.Fatalf("GetLogOutput: %v", err)
	}
	if output.Stdout != "hello world\n" {
		t.Errorf("expected stdout 'hello world\\n', got %q", output.Stdout)
	}
	if output.Stderr != "some error\n" {
		t.Errorf("expected stderr 'some error\\n', got %q", output.Stderr)
	}
	if output.ContainerID != "abc123" {
		t.Errorf("expected container_id abc123, got %s", output.ContainerID)
	}
}

func TestGetLogOutputNotFound(t *testing.T) {
	s := tempStore(t)

	_, err := s.GetLogOutput(9999)
	if err == nil {
		t.Error("expected error for nonexistent log")
	}
}

func TestFinishLogByContainerID(t *testing.T) {
	s := tempStore(t)
	actionID := mustAction(t, s, "containers.run")

	_, err := s.InsertLog(actionID, "ctr-xyz", "", "alpine:latest", "cmd", "global")
	if err != nil {
		t.Fatalf("InsertLog: %v", err)
	}

	now := time.Now().UTC()
	if err := s.FinishLogByContainerID("ctr-xyz", 0, now, "stdout data", "stderr data"); err != nil {
		t.Fatalf("FinishLogByContainerID: %v", err)
	}

	logs, err := s.RecentLogs(10, "global", 0)
	if err != nil {
		t.Fatalf("RecentLogs: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("expected 1 log, got %d", len(logs))
	}
	l := logs[0]
	if l.ExitCode == nil || *l.ExitCode != 0 {
		t.Errorf("expected exit_code 0, got %v", l.ExitCode)
	}
	if l.FinishedAt == nil {
		t.Error("expected finished_at to be set")
	}
	if l.Stdout != "stdout data" {
		t.Errorf("expected stdout 'stdout data', got %q", l.Stdout)
	}
	if l.Stderr != "stderr data" {
		t.Errorf("expected stderr 'stderr data', got %q", l.Stderr)
	}
}

func TestRecentLogsIncludesOutput(t *testing.T) {
	s := tempStore(t)
	actionID := mustAction(t, s, "containers.run")

	id, _ := s.InsertLog(actionID, "abc", "", "alpine:latest", "cmd", "global")
	s.SaveContainerOutput(id, "out", "err")

	logs, err := s.RecentLogs(10, "global", 0)
	if err != nil {
		t.Fatalf("RecentLogs: %v", err)
	}
	if logs[0].Stdout != "out" {
		t.Errorf("expected stdout 'out', got %q", logs[0].Stdout)
	}
	if logs[0].Stderr != "err" {
		t.Errorf("expected stderr 'err', got %q", logs[0].Stderr)
	}
}

// ---------------------------------------------------------------------------
// Pruning
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Queue
// ---------------------------------------------------------------------------

func TestEnqueueAndListQueue(t *testing.T) {
	s := tempStore(t)

	id, err := s.EnqueueContainer("alpine:latest", "[echo hello]", "worker-1", "global", 60, 256, 2, "dedicated")
	if err != nil {
		t.Fatalf("EnqueueContainer: %v", err)
	}
	if id <= 0 {
		t.Fatalf("expected positive ID, got %d", id)
	}

	id2, err := s.EnqueueContainer("nginx:latest", "", "", "global", 0, 512, 1, "shared")
	if err != nil {
		t.Fatalf("EnqueueContainer: %v", err)
	}

	items, err := s.ListQueue("")
	if err != nil {
		t.Fatalf("ListQueue: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	// FIFO order: first inserted should be first
	if items[0].ID != id {
		t.Errorf("expected first item ID %d, got %d", id, items[0].ID)
	}
	if items[1].ID != id2 {
		t.Errorf("expected second item ID %d, got %d", id2, items[1].ID)
	}
	if items[0].Image != "alpine:latest" {
		t.Errorf("expected alpine:latest, got %s", items[0].Image)
	}
	if items[0].Name != "worker-1" {
		t.Errorf("expected name worker-1, got %s", items[0].Name)
	}
	if items[0].CPUs != 2 {
		t.Errorf("expected 2 cpus, got %d", items[0].CPUs)
	}
	if items[1].Pool != "shared" {
		t.Errorf("expected shared pool, got %s", items[1].Pool)
	}
}

func TestListQueueEnvironmentFilter(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")

	s.EnqueueContainer("alpine:latest", "", "", "global", 0, 256, 1, "dedicated")
	s.EnqueueContainer("nginx:latest", "", "", "staging", 0, 256, 1, "dedicated")
	s.EnqueueContainer("redis:latest", "", "", "staging", 0, 256, 1, "dedicated")

	all, _ := s.ListQueue("")
	if len(all) != 3 {
		t.Errorf("expected 3 items, got %d", len(all))
	}

	staging, _ := s.ListQueue("staging")
	if len(staging) != 2 {
		t.Errorf("expected 2 staging items, got %d", len(staging))
	}
}

func TestDeleteQueueItem(t *testing.T) {
	s := tempStore(t)

	id, _ := s.EnqueueContainer("alpine:latest", "", "", "global", 0, 256, 1, "dedicated")

	deleted, err := s.DeleteQueueItem(id)
	if err != nil {
		t.Fatalf("DeleteQueueItem: %v", err)
	}
	if !deleted {
		t.Error("expected item to be deleted")
	}

	// Should not find it again
	deleted, err = s.DeleteQueueItem(id)
	if err != nil {
		t.Fatalf("DeleteQueueItem again: %v", err)
	}
	if deleted {
		t.Error("expected no item to delete on second call")
	}

	items, _ := s.ListQueue("")
	if len(items) != 0 {
		t.Errorf("expected 0 items, got %d", len(items))
	}
}

func TestClearQueue(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")

	s.EnqueueContainer("alpine:latest", "", "", "global", 0, 256, 1, "dedicated")
	s.EnqueueContainer("nginx:latest", "", "", "staging", 0, 256, 1, "dedicated")
	s.EnqueueContainer("redis:latest", "", "", "staging", 0, 256, 1, "dedicated")

	// Clear only staging
	count, err := s.ClearQueue("staging")
	if err != nil {
		t.Fatalf("ClearQueue: %v", err)
	}
	if count != 2 {
		t.Errorf("expected 2 cleared, got %d", count)
	}

	remaining, _ := s.ListQueue("")
	if len(remaining) != 1 {
		t.Errorf("expected 1 remaining, got %d", len(remaining))
	}

	// Clear all
	count, _ = s.ClearQueue("")
	if count != 1 {
		t.Errorf("expected 1 cleared, got %d", count)
	}
}

func TestEnqueueDefaults(t *testing.T) {
	s := tempStore(t)

	id, err := s.EnqueueContainer("alpine:latest", "", "", "", 0, 256, 1, "")
	if err != nil {
		t.Fatalf("EnqueueContainer: %v", err)
	}

	items, _ := s.ListQueue("")
	if len(items) != 1 {
		t.Fatalf("expected 1, got %d", len(items))
	}
	_ = id
	if items[0].Environment != "global" {
		t.Errorf("expected global environment, got %s", items[0].Environment)
	}
	if items[0].Pool != "dedicated" {
		t.Errorf("expected dedicated pool, got %s", items[0].Pool)
	}
}

func TestPruneOlderThan(t *testing.T) {
	s := tempStore(t)
	a := mustAction(t, s, "containers.run")

	id, _ := s.InsertLog(a, "old-container", "", "alpine:latest", "echo hi", "global")
	s.db.Exec(`UPDATE container_logs SET started_at = datetime('now', '-10 days') WHERE id = ?`, id)

	s.InsertLog(a, "new-container", "", "alpine:latest", "echo hi", "global")

	n, err := s.PruneOlderThan(7 * 24 * time.Hour)
	if err != nil {
		t.Fatalf("PruneOlderThan: %v", err)
	}
	if n != 1 {
		t.Errorf("expected 1 pruned, got %d", n)
	}

	logs, _ := s.RecentLogs(10, "global", 0)
	if len(logs) != 1 {
		t.Fatalf("expected 1 log remaining, got %d", len(logs))
	}
	if logs[0].ContainerID != "new-container" {
		t.Errorf("expected new-container, got %s", logs[0].ContainerID)
	}
}
