package store

import (
	"testing"
	"time"
)

func TestCreateAndListCrons(t *testing.T) {
	s := tempStore(t)

	now := time.Now().UTC()
	next := now.Add(1 * time.Hour)

	id, err := s.CreateCron("my-job", "*/5 * * * *", 0, "alpine:latest", "[echo hello]", "global", 60, 256, 1, "dedicated", false, next)
	if err != nil {
		t.Fatalf("CreateCron: %v", err)
	}
	if id <= 0 {
		t.Fatalf("expected positive ID, got %d", id)
	}

	jobs, err := s.ListCrons()
	if err != nil {
		t.Fatalf("ListCrons: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("expected 1 cron, got %d", len(jobs))
	}
	if jobs[0].Name != "my-job" {
		t.Errorf("expected name my-job, got %s", jobs[0].Name)
	}
	if jobs[0].Schedule != "*/5 * * * *" {
		t.Errorf("expected schedule */5 * * * *, got %s", jobs[0].Schedule)
	}
	if jobs[0].MemoryMB != 256 {
		t.Errorf("expected 256 MB, got %d", jobs[0].MemoryMB)
	}
	if jobs[0].LastRunAt.Valid {
		t.Error("expected last_run_at to be null")
	}
}

func TestCreateCronDuplicateName(t *testing.T) {
	s := tempStore(t)
	next := time.Now().Add(1 * time.Hour)

	_, err := s.CreateCron("dup", "", 300, "alpine:latest", "", "global", 0, 256, 1, "", false, next)
	if err != nil {
		t.Fatalf("first CreateCron: %v", err)
	}

	_, err = s.CreateCron("dup", "", 300, "nginx:latest", "", "global", 0, 512, 2, "", false, next)
	if err == nil {
		t.Error("expected error creating duplicate cron name")
	}
}

func TestGetCron(t *testing.T) {
	s := tempStore(t)
	next := time.Now().Add(1 * time.Hour)

	s.CreateCron("get-me", "0 * * * *", 0, "alpine:latest", "", "global", 0, 128, 1, "dedicated", true, next)

	job, err := s.GetCron("get-me")
	if err != nil {
		t.Fatalf("GetCron: %v", err)
	}
	if job.Name != "get-me" {
		t.Errorf("expected get-me, got %s", job.Name)
	}
	if !job.Force {
		t.Error("expected force=true")
	}
}

func TestGetCronNotFound(t *testing.T) {
	s := tempStore(t)

	_, err := s.GetCron("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent cron")
	}
}

func TestDeleteCron(t *testing.T) {
	s := tempStore(t)
	next := time.Now().Add(1 * time.Hour)

	s.CreateCron("delete-me", "", 600, "alpine:latest", "", "global", 0, 256, 1, "", false, next)

	deleted, err := s.DeleteCron("delete-me")
	if err != nil {
		t.Fatalf("DeleteCron: %v", err)
	}
	if !deleted {
		t.Error("expected deletion")
	}

	deleted, _ = s.DeleteCron("delete-me")
	if deleted {
		t.Error("expected no deletion on second call")
	}
}

func TestDueCrons(t *testing.T) {
	s := tempStore(t)
	now := time.Now().UTC()

	// One due (past), one not due (future)
	s.CreateCron("past-job", "", 300, "alpine:latest", "", "global", 0, 256, 1, "", false, now.Add(-1*time.Minute))
	s.CreateCron("future-job", "", 300, "alpine:latest", "", "global", 0, 256, 1, "", false, now.Add(1*time.Hour))

	due, err := s.DueCrons(now)
	if err != nil {
		t.Fatalf("DueCrons: %v", err)
	}
	if len(due) != 1 {
		t.Fatalf("expected 1 due cron, got %d", len(due))
	}
	if due[0].Name != "past-job" {
		t.Errorf("expected past-job, got %s", due[0].Name)
	}
}

func TestMarkCronRan(t *testing.T) {
	s := tempStore(t)
	now := time.Now().UTC()
	next := now.Add(1 * time.Hour)

	s.CreateCron("ran-job", "", 300, "alpine:latest", "", "global", 0, 256, 1, "", false, now)

	newNext := now.Add(5 * time.Minute)
	err := s.MarkCronRan("ran-job", now, newNext)
	if err != nil {
		t.Fatalf("MarkCronRan: %v", err)
	}

	job, _ := s.GetCron("ran-job")
	if !job.LastRunAt.Valid {
		t.Error("expected last_run_at to be set")
	}
	_ = next
	// next_run_at should be updated
	if job.NextRunAt.Before(now) {
		t.Error("expected next_run_at to be in the future")
	}
}

func TestUpdateCronNextRun(t *testing.T) {
	s := tempStore(t)
	now := time.Now().UTC()

	s.CreateCron("update-me", "", 300, "alpine:latest", "", "global", 0, 256, 1, "", false, now)

	newNext := now.Add(2 * time.Hour)
	updated, err := s.UpdateCronNextRun("update-me", newNext)
	if err != nil {
		t.Fatalf("UpdateCronNextRun: %v", err)
	}
	if !updated {
		t.Error("expected update")
	}

	job, _ := s.GetCron("update-me")
	// Allow 1 second tolerance for time comparison
	diff := job.NextRunAt.Sub(newNext)
	if diff > time.Second || diff < -time.Second {
		t.Errorf("expected next_run_at ~%v, got %v", newNext, job.NextRunAt)
	}
}

func TestListCronsOrderedByNextRun(t *testing.T) {
	s := tempStore(t)
	now := time.Now().UTC()

	s.CreateCron("later", "", 300, "alpine:latest", "", "global", 0, 256, 1, "", false, now.Add(2*time.Hour))
	s.CreateCron("sooner", "", 300, "alpine:latest", "", "global", 0, 256, 1, "", false, now.Add(1*time.Hour))
	s.CreateCron("soonest", "", 300, "alpine:latest", "", "global", 0, 256, 1, "", false, now.Add(30*time.Minute))

	jobs, err := s.ListCrons()
	if err != nil {
		t.Fatalf("ListCrons: %v", err)
	}
	if len(jobs) != 3 {
		t.Fatalf("expected 3, got %d", len(jobs))
	}
	if jobs[0].Name != "soonest" {
		t.Errorf("expected soonest first, got %s", jobs[0].Name)
	}
	if jobs[1].Name != "sooner" {
		t.Errorf("expected sooner second, got %s", jobs[1].Name)
	}
	if jobs[2].Name != "later" {
		t.Errorf("expected later third, got %s", jobs[2].Name)
	}
}
