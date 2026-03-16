package docker

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
)

// Reconcile re-discovers running ergon-managed containers and re-attaches
// watchers for timeout enforcement and resource accounting. It also cleans up
// exited containers that were not removed (e.g. due to a process crash),
// capturing their output before removal.
func (m *Manager) Reconcile(ctx context.Context) error {
	selfID := ""
	if hostname, err := os.Hostname(); err == nil {
		if _, err := m.cli.ContainerInspect(ctx, hostname); err == nil {
			selfID = hostname
		}
	}

	// Phase 1: re-attach watchers to running containers
	f := filters.NewArgs()
	f.Add("label", "managed-by=ergon")
	f.Add("status", "running")

	containers, err := m.cli.ContainerList(ctx, container.ListOptions{Filters: f})
	if err != nil {
		return fmt.Errorf("listing running containers: %w", err)
	}

	for _, c := range containers {
		if selfID != "" && (c.ID == selfID || c.ID[:len(selfID)] == selfID) {
			continue
		}

		labels := c.Labels
		memMB, _ := strconv.ParseInt(labels["ergon.memory-mb"], 10, 64)
		cpus, _ := strconv.ParseInt(labels["ergon.cpus"], 10, 64)
		timeoutSec, _ := strconv.Atoi(labels["ergon.timeout-sec"])
		env := labels["ergon.environment"]
		if env == "" {
			env = "global"
		}
		pool := labels["ergon.pool"]
		if pool == "" {
			pool = "dedicated" // backward compat with containers launched before pool support
		}

		if memMB <= 0 || cpus <= 0 {
			slog.Warn("reconcile: container missing resource labels", "container", c.ID[:12])
		}

		forced := labels["ergon.force"] == "true"

		req := RunRequest{
			Image:       c.Image,
			Name:        labels["ergon.name"],
			Environment: env,
			MemoryMB:    memMB,
			CPUs:        cpus,
			Pool:        pool,
			TimeoutSec:  timeoutSec,
			Force:       forced,
		}

		if timeoutSec > 0 {
			elapsed := time.Since(time.Unix(c.Created, 0))
			remaining := time.Duration(timeoutSec)*time.Second - elapsed
			if remaining <= 0 {
				slog.Info("reconcile: container past timeout, killing", "container", c.ID[:12])
				killCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				_ = m.cli.ContainerKill(killCtx, c.ID, "SIGKILL")
				cancel()
				continue
			}
			req.TimeoutSec = int(remaining.Seconds())
		}

		m.mu.Lock()
		switch pool {
		case "dedicated":
			if cpus > 0 {
				m.dedicatedCPUs += cpus
			}
		case "shared":
			if cpus > 0 {
				m.sharedCPUs += cpus
			}
		}
		if memMB > 0 {
			m.allocatedMemMB += memMB
		}
		m.runningCount++
		m.mu.Unlock()

		slog.Info("reconcile: re-attached watcher",
			"container", c.ID[:12], "image", c.Image, "environment", env, "timeout_remaining", req.TimeoutSec)

		go m.watchContainer(c.ID, req, 0)
	}

	// Phase 2: clean up exited containers (capture output, finish logs, remove)
	ef := filters.NewArgs()
	ef.Add("label", "managed-by=ergon")
	ef.Add("status", "exited")

	exited, err := m.cli.ContainerList(ctx, container.ListOptions{Filters: ef})
	if err != nil {
		slog.Warn("reconcile: failed to list exited containers", "error", err)
		return nil // non-fatal — running containers were already handled
	}

	for _, c := range exited {
		if selfID != "" && (c.ID == selfID || c.ID[:len(selfID)] == selfID) {
			continue
		}

		slog.Info("reconcile: cleaning up exited container", "container", c.ID[:12], "image", c.Image)

		// Capture output before removal
		stdout, stderr := m.captureContainerOutput(c.ID)

		// Get actual exit code from container inspect
		exitCode := -1
		if inspect, err := m.cli.ContainerInspect(ctx, c.ID); err == nil && inspect.State != nil {
			exitCode = inspect.State.ExitCode
		}

		// Try to finish the DB log for this container
		if err := m.store.FinishLogByContainerID(c.ID, exitCode, time.Now().UTC(), stdout, stderr); err != nil {
			// Best effort — the log might already be finished or not exist
			slog.Debug("reconcile: could not finish log by container ID", "container", c.ID[:12], "error", err)
		}

		removeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		if err := m.cli.ContainerRemove(removeCtx, c.ID, container.RemoveOptions{}); err != nil {
			slog.Warn("reconcile: failed to remove exited container", "container", c.ID[:12], "error", err)
		}
		cancel()
	}

	return nil
}
