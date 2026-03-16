package store

import "testing"

func TestInsertAndListDeadLetters(t *testing.T) {
	s := tempStore(t)

	id, _ := s.EnqueueContainer("alpine:latest", "[echo hello]", "worker-1", "global", 60, 256, 2, "dedicated")
	items, _ := s.ListQueue("")
	if len(items) != 1 {
		t.Fatalf("expected 1 queue item, got %d", len(items))
	}

	dlID, err := s.InsertDeadLetter(items[0], "image not found locally")
	if err != nil {
		t.Fatalf("InsertDeadLetter: %v", err)
	}
	if dlID <= 0 {
		t.Fatalf("expected positive ID, got %d", dlID)
	}

	dls, err := s.ListDeadLetters("")
	if err != nil {
		t.Fatalf("ListDeadLetters: %v", err)
	}
	if len(dls) != 1 {
		t.Fatalf("expected 1 dead-letter item, got %d", len(dls))
	}
	dl := dls[0]
	if dl.QueueID != id {
		t.Errorf("expected queue_id %d, got %d", id, dl.QueueID)
	}
	if dl.Image != "alpine:latest" {
		t.Errorf("expected image alpine:latest, got %s", dl.Image)
	}
	if dl.Name != "worker-1" {
		t.Errorf("expected name worker-1, got %s", dl.Name)
	}
	if dl.Reason != "image not found locally" {
		t.Errorf("expected reason 'image not found locally', got %s", dl.Reason)
	}
	if dl.CPUs != 2 {
		t.Errorf("expected 2 cpus, got %d", dl.CPUs)
	}
	if dl.Pool != "dedicated" {
		t.Errorf("expected dedicated pool, got %s", dl.Pool)
	}
}

func TestListDeadLettersEnvironmentFilter(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")

	s.EnqueueContainer("alpine:latest", "", "", "global", 0, 256, 1, "dedicated")
	s.EnqueueContainer("nginx:latest", "", "", "staging", 0, 256, 1, "dedicated")

	items, _ := s.ListQueue("")
	for _, item := range items {
		s.InsertDeadLetter(item, "image missing")
	}

	all, _ := s.ListDeadLetters("")
	if len(all) != 2 {
		t.Errorf("expected 2 dead-letter items, got %d", len(all))
	}

	staging, _ := s.ListDeadLetters("staging")
	if len(staging) != 1 {
		t.Errorf("expected 1 staging dead-letter item, got %d", len(staging))
	}
}

func TestDeleteDeadLetter(t *testing.T) {
	s := tempStore(t)

	s.EnqueueContainer("alpine:latest", "", "", "global", 0, 256, 1, "dedicated")
	items, _ := s.ListQueue("")
	dlID, _ := s.InsertDeadLetter(items[0], "image missing")

	deleted, err := s.DeleteDeadLetter(dlID)
	if err != nil {
		t.Fatalf("DeleteDeadLetter: %v", err)
	}
	if !deleted {
		t.Error("expected item to be deleted")
	}

	deleted, err = s.DeleteDeadLetter(dlID)
	if err != nil {
		t.Fatalf("DeleteDeadLetter again: %v", err)
	}
	if deleted {
		t.Error("expected no item to delete on second call")
	}
}

func TestClearDeadLetters(t *testing.T) {
	s := tempStore(t)
	s.CreateEnvironment("staging")

	s.EnqueueContainer("alpine:latest", "", "", "global", 0, 256, 1, "dedicated")
	s.EnqueueContainer("nginx:latest", "", "", "staging", 0, 256, 1, "dedicated")
	s.EnqueueContainer("redis:latest", "", "", "staging", 0, 256, 1, "dedicated")

	items, _ := s.ListQueue("")
	for _, item := range items {
		s.InsertDeadLetter(item, "image missing")
	}

	count, err := s.ClearDeadLetters("staging")
	if err != nil {
		t.Fatalf("ClearDeadLetters: %v", err)
	}
	if count != 2 {
		t.Errorf("expected 2 cleared, got %d", count)
	}

	remaining, _ := s.ListDeadLetters("")
	if len(remaining) != 1 {
		t.Errorf("expected 1 remaining, got %d", len(remaining))
	}

	count, _ = s.ClearDeadLetters("")
	if count != 1 {
		t.Errorf("expected 1 cleared, got %d", count)
	}
}

func TestListDeadLettersEmpty(t *testing.T) {
	s := tempStore(t)

	items, err := s.ListDeadLetters("")
	if err != nil {
		t.Fatalf("ListDeadLetters: %v", err)
	}
	if items != nil {
		t.Errorf("expected nil, got %v", items)
	}
}
