package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/pkg/stdcopy"
)

// PermanentError represents a failure that will not resolve on retry, such as
// a missing command or invalid container configuration. Callers should not
// retry or enqueue requests that produce this error.
type PermanentError struct {
	Msg string
	Err error
}

func (e *PermanentError) Error() string { return e.Msg }
func (e *PermanentError) Unwrap() error { return e.Err }

// IsPermanent returns true if the error is a PermanentError.
func IsPermanent(err error) bool {
	var pe *PermanentError
	return errors.As(err, &pe)
}

// validateRequest checks that the run request fields are valid.
func (m *Manager) validateRequest(ctx context.Context, req *RunRequest) error {
	if req.Environment == "" {
		req.Environment = "global"
	}
	if req.Pool == "" {
		req.Pool = "dedicated"
	}
	if req.Pool != "dedicated" && req.Pool != "shared" {
		return fmt.Errorf("pool must be \"dedicated\" or \"shared\"")
	}
	if req.MemoryMB <= 0 {
		return fmt.Errorf("memory_mb is required and must be > 0")
	}
	if req.CPUs <= 0 {
		return fmt.Errorf("cpus is required and must be > 0")
	}
	if !req.Force {
		if req.Pool == "dedicated" && m.cfg.DedicatedCPUs == 0 {
			return fmt.Errorf("dedicated pool is disabled (0 cores allocated)")
		}
		if req.Pool == "shared" && m.cfg.SharedCPUs == 0 {
			return fmt.Errorf("shared pool is disabled (0 cores allocated)")
		}
	}
	if !strings.Contains(req.Image, ":") {
		req.Image = req.Image + ":latest"
	}
	if _, err := m.cli.ImageInspect(ctx, req.Image); err != nil {
		return &PermanentError{Msg: fmt.Sprintf("image %q not found locally — pull it first", req.Image), Err: err}
	}
	if req.Name != "" {
		if conflict, err := m.isNameInUse(ctx, req.Name); err != nil {
			return fmt.Errorf("checking container name: %w", err)
		} else if conflict {
			return &PermanentError{Msg: fmt.Sprintf("a container with name %q is already running", req.Name)}
		}
	}
	return nil
}

// checkResources verifies resource limits under lock. Must be called with m.mu held.
// Returns an error if limits would be exceeded.
func (m *Manager) checkResources(req RunRequest) error {
	if m.cfg.MaxContainers > 0 && m.runningCount >= m.cfg.MaxContainers {
		return fmt.Errorf("max container limit reached (%d)", m.cfg.MaxContainers)
	}
	if m.cfg.MaxMemPerContainerMB > 0 && req.MemoryMB > m.cfg.MaxMemPerContainerMB {
		return fmt.Errorf("container memory %dMB exceeds per-container limit %dMB",
			req.MemoryMB, m.cfg.MaxMemPerContainerMB)
	}
	if m.allocatedMemMB+req.MemoryMB > m.cfg.TotalMemMB {
		return fmt.Errorf("insufficient memory: requested %dMB, available %dMB",
			req.MemoryMB, m.cfg.TotalMemMB-m.allocatedMemMB)
	}
	switch req.Pool {
	case "dedicated":
		if m.dedicatedCPUs+req.CPUs > m.cfg.DedicatedCPUs {
			return fmt.Errorf("insufficient dedicated CPUs: requested %d, available %d",
				req.CPUs, m.cfg.DedicatedCPUs-m.dedicatedCPUs)
		}
		if needed := m.hypotheticalCoresUsed(m.dedicatedCPUs+req.CPUs, m.sharedCPUs); needed > m.cfg.TotalCPUs {
			return fmt.Errorf("insufficient physical cores: would need %d, total %d",
				needed, m.cfg.TotalCPUs)
		}
	case "shared":
		sharedCap := m.cfg.SharedCPUs * m.cfg.SharedCoresPerCore
		if m.sharedCPUs+req.CPUs > sharedCap {
			return fmt.Errorf("insufficient shared CPUs: requested %d, available %d",
				req.CPUs, sharedCap-m.sharedCPUs)
		}
		if needed := m.hypotheticalCoresUsed(m.dedicatedCPUs, m.sharedCPUs+req.CPUs); needed > m.cfg.TotalCPUs {
			return fmt.Errorf("insufficient physical cores: would need %d, total %d",
				needed, m.cfg.TotalCPUs)
		}
	}
	return nil
}

// allocateResources increments resource counters. Must be called with m.mu held.
func (m *Manager) allocateResources(req RunRequest) {
	switch req.Pool {
	case "dedicated":
		m.dedicatedCPUs += req.CPUs
	case "shared":
		m.sharedCPUs += req.CPUs
	}
	m.allocatedMemMB += req.MemoryMB
	m.runningCount++
}

// acquireResources claims the name, checks limits (unless forced), and allocates.
// Returns an error if the container cannot be started.
func (m *Manager) acquireResources(req RunRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if req.Name != "" {
		if _, taken := m.pendingNames[req.Name]; taken {
			return fmt.Errorf("a container with name %q is already being started", req.Name)
		}
		m.pendingNames[req.Name] = struct{}{}
	}

	if !req.Force {
		if err := m.checkResources(req); err != nil {
			m.releasePendingName(req.Name)
			return err
		}
	}

	m.allocateResources(req)
	return nil
}

// createContainer builds the Docker config and creates+starts the container.
func (m *Manager) createContainer(ctx context.Context, req RunRequest) (string, error) {
	envVars, err := m.envVarsForContainer(req.Environment)
	if err != nil {
		return "", fmt.Errorf("resolving env vars: %w", err)
	}

	nanoCPUs := req.CPUs * 1e9
	if req.Pool == "shared" {
		nanoCPUs = req.CPUs * 1e9 / m.cfg.SharedCoresPerCore
	}

	labels := map[string]string{
		"managed-by":        "ergon",
		"ergon.environment": req.Environment,
		"ergon.timeout-sec": strconv.Itoa(req.TimeoutSec),
		"ergon.memory-mb":   strconv.FormatInt(req.MemoryMB, 10),
		"ergon.cpus":        strconv.FormatInt(req.CPUs, 10),
		"ergon.pool":        req.Pool,
	}
	if req.Name != "" {
		labels["ergon.name"] = req.Name
	}
	if req.Force {
		labels["ergon.force"] = "true"
	}

	containerCfg := &container.Config{
		Image:  req.Image,
		Cmd:    req.Command,
		Env:    envVars,
		Labels: labels,
	}
	hostCfg := &container.HostConfig{
		Resources: container.Resources{
			NanoCPUs: nanoCPUs,
			Memory:   req.MemoryMB * 1024 * 1024,
		},
	}

	resp, err := m.cli.ContainerCreate(ctx, containerCfg, hostCfg, nil, nil, req.Name)
	if err != nil {
		return "", &PermanentError{Msg: "failed to create container", Err: err}
	}
	if err := m.cli.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		return "", &PermanentError{Msg: "failed to start container", Err: err}
	}
	return resp.ID, nil
}

// Run creates and starts a container, respecting resource limits.
// The image must have been previously pulled via PullImage.
func (m *Manager) Run(ctx context.Context, req RunRequest) (*RunResponse, error) {
	if err := m.validateRequest(ctx, &req); err != nil {
		return nil, err
	}

	if err := m.acquireResources(req); err != nil {
		return nil, err
	}

	containerID, err := m.createContainer(ctx, req)
	if err != nil {
		m.releaseResources(req)
		return nil, err
	}

	cmdStr := "[]"
	if len(req.Command) > 0 {
		cmdBytes, _ := json.Marshal(req.Command)
		cmdStr = string(cmdBytes)
	}
	logID, err := m.store.InsertLog(req.ActionID, containerID, req.Name, req.Image, cmdStr, req.Environment)
	if err != nil {
		slog.Error("failed to insert log", "container", containerID[:12], "error", err)
	}

	go m.watchContainer(containerID, req, logID)

	return &RunResponse{
		ContainerID: containerID,
		LogID:       logID,
	}, nil
}

// envVarsForContainer merges global and environment-specific secrets into a
// []string{"KEY=value"} slice suitable for container config. Environment-specific
// values override global on key conflict.
func (m *Manager) envVarsForContainer(environment string) ([]string, error) {
	if m.secrets == nil {
		return nil, nil
	}

	globalVars, err := m.secrets.GetAll("global")
	if err != nil {
		return nil, fmt.Errorf("fetching global env vars: %w", err)
	}

	merged := make(map[string]string, len(globalVars))
	for k, v := range globalVars {
		merged[k] = v
	}

	if environment != "global" {
		envVars, err := m.secrets.GetAll(environment)
		if err != nil {
			return nil, fmt.Errorf("fetching %s env vars: %w", environment, err)
		}
		for k, v := range envVars {
			merged[k] = v
		}
	}

	result := make([]string, 0, len(merged))
	for k, v := range merged {
		result = append(result, k+"="+v)
	}
	return result, nil
}

func (m *Manager) watchContainer(id string, req RunRequest, logID int64) {
	ctx := m.ctx

	if req.TimeoutSec > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(req.TimeoutSec)*time.Second)
		defer cancel()
	}

	startTime := time.Now()
	statusCh, errCh := m.cli.ContainerWait(ctx, id, container.WaitConditionNotRunning)

	var exitCode int
	select {
	case err := <-errCh:
		if err != nil {
			slog.Warn("container wait error, killing", "container", id[:12], "error", err)
			killCtx, killCancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = m.cli.ContainerKill(killCtx, id, "SIGKILL")
			killCancel()
			exitCode = -1
		}
	case status := <-statusCh:
		exitCode = int(status.StatusCode)
	}

	finishedAt := time.Now()
	duration := finishedAt.Sub(startTime).Seconds()

	// Capture container stdout/stderr before removing
	stdout, stderr := m.captureContainerOutput(id)

	if logID > 0 {
		if err := m.store.FinishLog(logID, exitCode, finishedAt.UTC(), duration); err != nil {
			slog.Error("failed to finish log", "container", id[:12], "log_id", logID, "error", err)
		}
		if err := m.store.SaveContainerOutput(logID, stdout, stderr); err != nil {
			slog.Error("failed to save container output", "container", id[:12], "log_id", logID, "error", err)
		}
	} else {
		// Reconciled container — find and finish the log by container ID
		if err := m.store.FinishLogByContainerID(id, exitCode, finishedAt.UTC(), stdout, stderr); err != nil {
			slog.Error("failed to finish reconciled log", "container", id[:12], "error", err)
		}
	}

	// Remove the container now that we've captured its output
	removeCtx, removeCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer removeCancel()
	if err := m.cli.ContainerRemove(removeCtx, id, container.RemoveOptions{}); err != nil {
		slog.Warn("failed to remove container", "container", id[:12], "error", err)
	}

	m.releaseResources(req)
}

// captureContainerOutput reads stdout and stderr from a stopped container,
// limited by the configured max lines and max bytes.
func (m *Manager) captureContainerOutput(id string) (stdout, stderr string) {
	maxBytes := m.cfg.LogOutputMaxBytes
	maxLines := m.cfg.LogOutputMaxLines

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	reader, err := m.cli.ContainerLogs(ctx, id, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
	})
	if err != nil {
		slog.Warn("failed to read container logs", "container", id[:12], "error", err)
		return "", ""
	}
	defer reader.Close()

	var stdoutBuf, stderrBuf limitedBuffer
	stdoutBuf.max = maxBytes
	stderrBuf.max = maxBytes

	// StdCopy demuxes the multiplexed Docker log stream
	_, _ = stdcopy.StdCopy(&stdoutBuf, &stderrBuf, reader)

	return truncateLines(stdoutBuf.buf.String(), maxLines),
		truncateLines(stderrBuf.buf.String(), maxLines)
}

// limitedBuffer is a bytes.Buffer that stops accepting writes after max bytes.
type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (lb *limitedBuffer) Write(p []byte) (int, error) {
	remaining := lb.max - lb.buf.Len()
	if remaining <= 0 {
		return len(p), nil
	}
	if len(p) > remaining {
		p = p[:remaining]
	}
	lb.buf.Write(p)
	return len(p), nil
}

// truncateLines returns the first n lines of s.
func truncateLines(s string, n int) string {
	scanner := bufio.NewScanner(bytes.NewReader([]byte(s)))
	var b bytes.Buffer
	count := 0
	for scanner.Scan() {
		if count >= n {
			break
		}
		if count > 0 {
			b.WriteByte('\n')
		}
		b.Write(scanner.Bytes())
		count++
	}
	return b.String()
}

// ListRunning returns ergon-managed containers that are currently running.
// If environment is "global" or empty, returns all. Otherwise filters by env label.
func (m *Manager) ListRunning(ctx context.Context, environment string) ([]ContainerInfo, error) {
	f := filters.NewArgs()
	f.Add("label", "managed-by=ergon")
	f.Add("status", "running")
	if environment != "" && environment != "global" {
		f.Add("label", "ergon.environment="+environment)
	}

	containers, err := m.cli.ContainerList(ctx, container.ListOptions{Filters: f})
	if err != nil {
		return nil, err
	}

	out := make([]ContainerInfo, 0, len(containers))
	for _, c := range containers {
		out = append(out, ContainerInfo{
			ContainerID: c.ID,
			Name:        c.Labels["ergon.name"],
			Image:       c.Image,
			Command:     c.Command,
			State:       c.State,
			Status:      c.Status,
			Environment: c.Labels["ergon.environment"],
			CreatedAt:   c.Created,
		})
	}
	return out, nil
}

// Delete stops and removes a single ergon-managed container by ID or name.
func (m *Manager) Delete(ctx context.Context, idOrName string) error {
	// Try to resolve as a name first
	id, err := m.resolveContainer(ctx, idOrName)
	if err != nil {
		return err
	}

	timeout := 10
	stopOpts := container.StopOptions{Timeout: &timeout}
	if err := m.cli.ContainerStop(ctx, id, stopOpts); err != nil {
		return fmt.Errorf("stopping container: %w", err)
	}

	return nil
}

// resolveContainer resolves an ID or name to a container ID, verifying it's
// managed by ergon.
func (m *Manager) resolveContainer(ctx context.Context, idOrName string) (string, error) {
	// First try direct lookup (works for IDs and Docker container names)
	inspect, err := m.cli.ContainerInspect(ctx, idOrName)
	if err == nil {
		if inspect.Config.Labels["managed-by"] != "ergon" {
			return "", fmt.Errorf("container %s is not managed by ergon", idOrName)
		}
		return inspect.ID, nil
	}

	// Fall back to searching by ergon.name label
	f := filters.NewArgs()
	f.Add("label", "managed-by=ergon")
	f.Add("label", "ergon.name="+idOrName)
	f.Add("status", "running")

	containers, listErr := m.cli.ContainerList(ctx, container.ListOptions{Filters: f})
	if listErr != nil {
		return "", fmt.Errorf("container not found: %w", err)
	}
	if len(containers) == 0 {
		return "", fmt.Errorf("container not found: %w", err)
	}

	return containers[0].ID, nil
}

// isNameInUse checks if any running ergon-managed container has the given name.
func (m *Manager) isNameInUse(ctx context.Context, name string) (bool, error) {
	f := filters.NewArgs()
	f.Add("label", "managed-by=ergon")
	f.Add("label", "ergon.name="+name)
	f.Add("status", "running")

	containers, err := m.cli.ContainerList(ctx, container.ListOptions{Filters: f})
	if err != nil {
		return false, err
	}
	return len(containers) > 0, nil
}

// DeleteAll stops and removes all ergon-managed containers.
// If environment is "global" or empty, deletes all. Otherwise filters by env label.
func (m *Manager) DeleteAll(ctx context.Context, environment string) (int, error) {
	f := filters.NewArgs()
	f.Add("label", "managed-by=ergon")
	f.Add("status", "running")
	if environment != "" && environment != "global" {
		f.Add("label", "ergon.environment="+environment)
	}

	containers, err := m.cli.ContainerList(ctx, container.ListOptions{Filters: f})
	if err != nil {
		return 0, fmt.Errorf("listing containers: %w", err)
	}

	var stopped int
	for _, c := range containers {
		timeout := 10
		stopOpts := container.StopOptions{Timeout: &timeout}
		if err := m.cli.ContainerStop(ctx, c.ID, stopOpts); err != nil {
			slog.Error("failed to stop container", "container", c.ID[:12], "error", err)
			continue
		}
		stopped++
	}

	return stopped, nil
}
