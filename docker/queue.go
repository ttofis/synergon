package docker

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// StartQueueLoop runs a background goroutine that processes queued container
// requests in FIFO order whenever resources become available.
func (m *Manager) StartQueueLoop(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.processQueue(ctx)
			}
		}
	}()
	slog.Info("queue processor started", "interval", "1s")
}

// processQueue attempts to run the next queued item if resources are available.
// Strict FIFO: if the head of the queue can't run, nothing behind it runs either.
func (m *Manager) processQueue(ctx context.Context) {
	items, err := m.store.PeekQueue()
	if err != nil {
		slog.Error("queue: failed to peek", "error", err)
		return
	}
	if len(items) == 0 {
		return
	}

	for _, item := range items {
		req := RunRequest{
			Image:       item.Image,
			Name:        item.Name,
			Environment: item.Environment,
			TimeoutSec:  item.TimeoutSec,
			MemoryMB:    item.MemoryMB,
			CPUs:        item.CPUs,
			Pool:        item.Pool,
		}
		if item.Command != "" && item.Command != "[]" {
			req.Command = parseCommand(item.Command)
		}

		// Check resources before attempting to run.
		if !m.canFit(req) {
			// Strict FIFO: if the head can't fit, stop.
			return
		}

		// Attempt to run without an action ID — if it fails due to a race
		// with a concurrent allocation, we avoid creating orphaned records.
		resp, err := m.Run(ctx, req)
		if err != nil {
			// Run failed despite the pre-check (race with concurrent request).
			// Strict FIFO: stop and retry next tick.
			return
		}

		// Container started — now create the action and link it to the log.
		actionID, actionErr := m.store.InsertAction("containers.run", req.Image, "", req.Environment)
		if actionErr != nil {
			slog.Error("queue: failed to record action", "queue_id", item.ID, "error", actionErr)
		} else {
			_ = m.store.UpdateLogActionID(resp.LogID, actionID)
		}

		// Successfully started — remove from queue
		if _, delErr := m.store.DeleteQueueItem(item.ID); delErr != nil {
			slog.Error("queue: failed to delete item after run", "queue_id", item.ID, "error", delErr)
		}
		slog.Info("queue: container started",
			"queue_id", item.ID,
			"container_id", resp.ContainerID,
			"image", req.Image,
			"environment", req.Environment,
			"pool", req.Pool,
			"cpus", req.CPUs,
			"memory_mb", req.MemoryMB,
		)
	}
}

// parseCommand converts the stored command string (fmt.Sprintf("%v", []string{...}))
// back into a []string. The format is "[arg1 arg2 ...]".
func parseCommand(s string) []string {
	if len(s) < 2 || s[0] != '[' || s[len(s)-1] != ']' {
		if s == "" || s == "[]" {
			return nil
		}
		return []string{s}
	}
	inner := s[1 : len(s)-1]
	if inner == "" {
		return nil
	}
	// Split on spaces — matches how fmt.Sprintf("%v", []string{...}) formats slices
	var parts []string
	for _, p := range splitFields(inner) {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}

// splitFields splits a string on whitespace, similar to strings.Fields.
func splitFields(s string) []string {
	var fields []string
	start := -1
	for i, c := range s {
		if c == ' ' || c == '\t' {
			if start >= 0 {
				fields = append(fields, s[start:i])
				start = -1
			}
		} else {
			if start < 0 {
				start = i
			}
		}
	}
	if start >= 0 {
		fields = append(fields, s[start:])
	}
	return fields
}

// EnqueueRequest holds the data needed to enqueue a container run.
type EnqueueRequest struct {
	Image       string   `json:"image"`
	Command     []string `json:"command"`
	Name        string   `json:"name"`
	Environment string   `json:"environment"`
	TimeoutSec  int      `json:"timeout_sec"`
	MemoryMB    int64    `json:"memory_mb"`
	CPUs        int64    `json:"cpus"`
	Pool        string   `json:"pool"`
}

// EnqueueResponse is returned when a container is queued.
type EnqueueResponse struct {
	QueueID int64  `json:"queue_id"`
	Status  string `json:"status"`
}

// Enqueue validates and adds a run request to the queue.
func (m *Manager) Enqueue(req EnqueueRequest) (*EnqueueResponse, error) {
	if req.Environment == "" {
		req.Environment = "global"
	}
	if req.Pool == "" {
		req.Pool = "dedicated"
	}
	if req.Pool != "dedicated" && req.Pool != "shared" {
		return nil, fmt.Errorf("pool must be \"dedicated\" or \"shared\"")
	}
	if req.MemoryMB <= 0 {
		return nil, fmt.Errorf("memory_mb is required and must be > 0")
	}
	if req.CPUs <= 0 {
		return nil, fmt.Errorf("cpus is required and must be > 0")
	}

	// Validate pool is enabled
	if req.Pool == "dedicated" && m.cfg.DedicatedCPUs == 0 {
		return nil, fmt.Errorf("dedicated pool is disabled (0 cores allocated)")
	}
	if req.Pool == "shared" && m.cfg.SharedCPUs == 0 {
		return nil, fmt.Errorf("shared pool is disabled (0 cores allocated)")
	}

	cmdStr := fmt.Sprintf("%v", req.Command)
	id, err := m.store.EnqueueContainer(req.Image, cmdStr, req.Name, req.Environment, req.TimeoutSec, req.MemoryMB, req.CPUs, req.Pool)
	if err != nil {
		return nil, fmt.Errorf("enqueue: %w", err)
	}
	return &EnqueueResponse{QueueID: id, Status: "queued"}, nil
}
