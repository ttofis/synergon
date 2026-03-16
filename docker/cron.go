package docker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
)

// CronNextRun calculates the next run time for a cron job based on its schedule
// type (cron expression or interval).
func CronNextRun(schedule string, intervalSec int, from time.Time) (time.Time, error) {
	if schedule != "" {
		parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
		sched, err := parser.Parse(schedule)
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid cron expression: %w", err)
		}
		return sched.Next(from), nil
	}
	if intervalSec > 0 {
		return from.Add(time.Duration(intervalSec) * time.Second), nil
	}
	return time.Time{}, fmt.Errorf("cron must have either a schedule or an interval")
}

// StartCronLoop runs a background goroutine that checks for due cron jobs
// every second and dispatches them.
func (m *Manager) StartCronLoop(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.processCrons(ctx)
			}
		}
	}()
	slog.Info("cron processor started", "interval", "1s")
}

// processCrons finds all due cron jobs and runs them (or queues them).
func (m *Manager) processCrons(ctx context.Context) {
	now := time.Now().UTC()
	jobs, err := m.store.DueCrons(now)
	if err != nil {
		slog.Error("cron: failed to fetch due jobs", "error", err)
		return
	}

	for _, job := range jobs {
		req := RunRequest{
			Image:       job.Image,
			Environment: job.Environment,
			TimeoutSec:  job.TimeoutSec,
			MemoryMB:    job.MemoryMB,
			CPUs:        job.CPUs,
			Pool:        job.Pool,
			Force:       job.Force,
		}
		if job.Command != "" && job.Command != "[]" {
			req.Command = parseCommand(job.Command)
		}

		// Calculate next run before attempting, so we always advance the schedule.
		nextRun, schedErr := CronNextRun(job.Schedule, job.IntervalSec, now)
		if schedErr != nil {
			slog.Error("cron: failed to calculate next run", "cron", job.Name, "error", schedErr)
			continue
		}

		// Check resource availability (unless --force).
		if !job.Force && !m.canFit(req) {
			// Can't run now — enqueue into the queue so it runs when resources free up.
			enqReq := EnqueueRequest{
				Image:       job.Image,
				Command:     req.Command,
				Environment: job.Environment,
				TimeoutSec:  job.TimeoutSec,
				MemoryMB:    job.MemoryMB,
				CPUs:        job.CPUs,
				Pool:        job.Pool,
			}
			qResp, qErr := m.Enqueue(ctx, enqReq)
			if qErr != nil {
				slog.Error("cron: failed to enqueue", "cron", job.Name, "error", qErr)
			} else {
				slog.Info("cron: queued (insufficient resources)",
					"cron", job.Name,
					"queue_id", qResp.QueueID,
					"image", job.Image,
				)
			}
			// Advance the schedule regardless.
			if err := m.store.MarkCronRan(job.Name, now, nextRun); err != nil {
				slog.Error("cron: failed to update schedule", "cron", job.Name, "error", err)
			}
			continue
		}

		// Attempt to run directly.
		resp, runErr := m.Run(ctx, req)
		if runErr != nil {
			// Run failed — enqueue as fallback.
			enqReq := EnqueueRequest{
				Image:       job.Image,
				Command:     req.Command,
				Environment: job.Environment,
				TimeoutSec:  job.TimeoutSec,
				MemoryMB:    job.MemoryMB,
				CPUs:        job.CPUs,
				Pool:        job.Pool,
			}
			qResp, qErr := m.Enqueue(ctx, enqReq)
			if qErr != nil {
				slog.Error("cron: failed to enqueue after run failure", "cron", job.Name, "error", qErr)
			} else {
				slog.Info("cron: queued (run failed)",
					"cron", job.Name,
					"queue_id", qResp.QueueID,
					"reason", runErr.Error(),
				)
			}
		} else {
			// Record action and link log.
			actionID, actionErr := m.store.InsertAction("cron.run", job.Image, "", job.Environment)
			if actionErr != nil {
				slog.Error("cron: failed to record action", "cron", job.Name, "error", actionErr)
			} else {
				_ = m.store.UpdateLogActionID(resp.LogID, actionID)
			}
			slog.Info("cron: container started",
				"cron", job.Name,
				"container_id", resp.ContainerID,
				"image", job.Image,
				"environment", job.Environment,
			)
		}

		// Advance the schedule.
		if err := m.store.MarkCronRan(job.Name, now, nextRun); err != nil {
			slog.Error("cron: failed to update schedule", "cron", job.Name, "error", err)
		}
	}
}
