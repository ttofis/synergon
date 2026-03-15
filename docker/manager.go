package docker

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"time"

	"bufio"
	"bytes"
	"strings"

	"github.com/distribution/reference"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/registry"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"

	"launcher/config"
	"launcher/secrets"
	"launcher/store"
)

// RunRequest describes a container to launch.
type RunRequest struct {
	Image       string   `json:"image"`
	Command     []string `json:"command"`
	Name        string   `json:"name"`        // optional user-defined name
	Environment string   `json:"environment"` // default: "global"
	TimeoutSec  int      `json:"timeout_sec"` // 0 = no timeout
	MemoryMB    int64    `json:"memory_mb"`   // required
	CPUs        int64    `json:"cpus"`         // required (cores)
	Pool        string   `json:"pool"`         // "dedicated" (default) or "shared"
	ActionID    int64    `json:"-"`            // set by the API layer, not from JSON
}

// RunResponse is returned after a container is started.
type RunResponse struct {
	ContainerID string `json:"container_id"`
	LogID       int64  `json:"log_id"`
}

// ContainerInfo is returned when listing running containers.
type ContainerInfo struct {
	ContainerID string `json:"container_id"`
	Name        string `json:"name,omitempty"`
	Image       string `json:"image"`
	Command     string `json:"command"`
	State       string `json:"state"`
	Status      string `json:"status"`
	Environment string `json:"environment"`
	CreatedAt   int64  `json:"created_at"`
}

// RegistryCredentials holds auth info for a Docker registry.
type RegistryCredentials struct {
	Host          string `json:"host"`
	Username      string `json:"username,omitempty"`
	Password      string `json:"password,omitempty"`
	IdentityToken string `json:"identity_token,omitempty"`
	RegistryToken string `json:"registry_token,omitempty"`
}

// toAuthConfig converts credentials to the Docker SDK's AuthConfig.
func (r RegistryCredentials) toAuthConfig() registry.AuthConfig {
	return registry.AuthConfig{
		Username:      r.Username,
		Password:      r.Password,
		IdentityToken: r.IdentityToken,
		RegistryToken: r.RegistryToken,
		ServerAddress: r.Host,
	}
}

// Manager handles Docker operations and resource accounting.
type Manager struct {
	cli     *client.Client
	cfg     *config.Config
	store   *store.Store
	secrets *secrets.Engine

	mu               sync.Mutex
	dedicatedCPUs    int64 // allocated dedicated cores
	dedicatedMemMB   int64 // allocated dedicated MB
	sharedMemMB      int64 // allocated shared MB
	runningCount     int
	pendingNames     map[string]struct{} // names claimed before container start
}

func NewManager(cfg *config.Config, s *store.Store, sec *secrets.Engine) (*Manager, error) {
	cli, err := client.NewClientWithOpts(
		client.FromEnv,
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		return nil, fmt.Errorf("docker client: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := cli.Ping(ctx); err != nil {
		return nil, fmt.Errorf("docker ping: %w", err)
	}

	return &Manager{
		cli:          cli,
		cfg:          cfg,
		store:        s,
		secrets:      sec,
		pendingNames: make(map[string]struct{}),
	}, nil
}

// Run creates and starts a container, respecting resource limits.
// The image must have been previously pulled via PullImage.
func (m *Manager) Run(ctx context.Context, req RunRequest) (*RunResponse, error) {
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
	if req.Pool == "dedicated" && m.cfg.DedicatedMemMB == 0 {
		return nil, fmt.Errorf("dedicated pool is disabled (0 MB allocated)")
	}
	if req.Pool == "shared" && m.cfg.SharedMemMB == 0 {
		return nil, fmt.Errorf("shared pool is disabled (0 MB allocated)")
	}

	// Default to :latest if no tag is specified
	if !strings.Contains(req.Image, ":") {
		req.Image = req.Image + ":latest"
	}

	// Verify the image exists locally
	if _, err := m.cli.ImageInspect(ctx, req.Image); err != nil {
		return nil, fmt.Errorf("image %q not found locally — pull it first", req.Image)
	}

	// Check for name conflicts with running containers.
	// Done outside the lock since it calls Docker, but we re-check
	// pending names under the lock below to prevent races.
	if req.Name != "" {
		if conflict, err := m.isNameInUse(ctx, req.Name); err != nil {
			return nil, fmt.Errorf("checking container name: %w", err)
		} else if conflict {
			return nil, fmt.Errorf("a container with name %q is already running", req.Name)
		}
	}

	m.mu.Lock()

	// Atomically claim the name so concurrent requests for the same name
	// are rejected even before the container starts.
	if req.Name != "" {
		if _, taken := m.pendingNames[req.Name]; taken {
			m.mu.Unlock()
			return nil, fmt.Errorf("a container with name %q is already being started", req.Name)
		}
		m.pendingNames[req.Name] = struct{}{}
	}

	if m.cfg.MaxContainers > 0 && m.runningCount >= m.cfg.MaxContainers {
		m.releasePendingName(req.Name)
		m.mu.Unlock()
		return nil, fmt.Errorf("max container limit reached (%d)", m.cfg.MaxContainers)
	}

	switch req.Pool {
	case "dedicated":
		if m.dedicatedCPUs+req.CPUs > m.cfg.DedicatedCPUs {
			m.releasePendingName(req.Name)
			m.mu.Unlock()
			return nil, fmt.Errorf("insufficient dedicated CPUs: requested %d, available %d",
				req.CPUs, m.cfg.DedicatedCPUs-m.dedicatedCPUs)
		}
		if m.dedicatedMemMB+req.MemoryMB > m.cfg.DedicatedMemMB {
			m.releasePendingName(req.Name)
			m.mu.Unlock()
			return nil, fmt.Errorf("insufficient dedicated memory: requested %dMB, available %dMB",
				req.MemoryMB, m.cfg.DedicatedMemMB-m.dedicatedMemMB)
		}
		m.dedicatedCPUs += req.CPUs
		m.dedicatedMemMB += req.MemoryMB
	case "shared":
		// Shared pool: CPUs can be overcommitted, but each request must fit within the pool size
		if req.CPUs > m.cfg.SharedCPUs {
			m.releasePendingName(req.Name)
			m.mu.Unlock()
			return nil, fmt.Errorf("requested %d CPUs exceeds shared pool size %d",
				req.CPUs, m.cfg.SharedCPUs)
		}
		if m.sharedMemMB+req.MemoryMB > m.cfg.SharedMemMB {
			m.releasePendingName(req.Name)
			m.mu.Unlock()
			return nil, fmt.Errorf("insufficient shared memory: requested %dMB, available %dMB",
				req.MemoryMB, m.cfg.SharedMemMB-m.sharedMemMB)
		}
		m.sharedMemMB += req.MemoryMB
	}

	m.runningCount++
	m.mu.Unlock()

	// Build environment variables: global + environment-specific (env wins on conflict)
	envVars, err := m.envVarsForContainer(req.Environment)
	if err != nil {
		m.releaseResources(req)
		return nil, fmt.Errorf("resolving env vars: %w", err)
	}

	nanoCPUs := req.CPUs * 1e9
	memBytes := req.MemoryMB * 1024 * 1024

	labels := map[string]string{
		"managed-by":           "launcher",
		"launcher.environment": req.Environment,
		"launcher.timeout-sec": strconv.Itoa(req.TimeoutSec),
		"launcher.memory-mb":   strconv.FormatInt(req.MemoryMB, 10),
		"launcher.cpus":        strconv.FormatInt(req.CPUs, 10),
		"launcher.pool":        req.Pool,
	}
	if req.Name != "" {
		labels["launcher.name"] = req.Name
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
			Memory:   memBytes,
		},
	}

	resp, err := m.cli.ContainerCreate(ctx, containerCfg, hostCfg, nil, nil, req.Name)
	if err != nil {
		m.releaseResources(req)
		return nil, fmt.Errorf("create container: %w", err)
	}

	if err := m.cli.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		m.releaseResources(req)
		return nil, fmt.Errorf("start container: %w", err)
	}

	cmdStr := fmt.Sprintf("%v", req.Command)
	logID, err := m.store.InsertLog(req.ActionID, resp.ID, req.Name, req.Image, cmdStr, req.Environment)
	if err != nil {
		slog.Error("failed to insert log", "container", resp.ID[:12], "error", err)
	}

	go m.watchContainer(resp.ID, req, logID)

	return &RunResponse{
		ContainerID: resp.ID,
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
	ctx := context.Background()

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
		_ = m.store.FinishLog(logID, exitCode, finishedAt.UTC(), duration)
		_ = m.store.SaveContainerOutput(logID, stdout, stderr)
	} else {
		// Reconciled container — find and finish the log by container ID
		_ = m.store.FinishLogByContainerID(id, exitCode, finishedAt.UTC(), stdout, stderr)
	}

	// Remove the container now that we've captured its output
	removeCtx, removeCancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := m.cli.ContainerRemove(removeCtx, id, container.RemoveOptions{}); err != nil {
		slog.Warn("failed to remove container", "container", id[:12], "error", err)
	}
	removeCancel()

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

func (m *Manager) releaseResources(req RunRequest) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch req.Pool {
	case "dedicated":
		m.dedicatedCPUs -= req.CPUs
		m.dedicatedMemMB -= req.MemoryMB
	case "shared":
		m.sharedMemMB -= req.MemoryMB
		// shared CPUs are overcommitted, nothing to release
	}
	m.runningCount--
	m.releasePendingName(req.Name)
}

// releasePendingName removes a name from the pending set. Must be called with m.mu held.
func (m *Manager) releasePendingName(name string) {
	if name != "" {
		delete(m.pendingNames, name)
	}
}

// ListRunning returns launcher-managed containers that are currently running.
// If environment is "global" or empty, returns all. Otherwise filters by env label.
func (m *Manager) ListRunning(ctx context.Context, environment string) ([]ContainerInfo, error) {
	f := filters.NewArgs()
	f.Add("label", "managed-by=launcher")
	f.Add("status", "running")
	if environment != "" && environment != "global" {
		f.Add("label", "launcher.environment="+environment)
	}

	containers, err := m.cli.ContainerList(ctx, container.ListOptions{Filters: f})
	if err != nil {
		return nil, err
	}

	out := make([]ContainerInfo, 0, len(containers))
	for _, c := range containers {
		out = append(out, ContainerInfo{
			ContainerID: c.ID,
			Name:        c.Labels["launcher.name"],
			Image:       c.Image,
			Command:     c.Command,
			State:       c.State,
			Status:      c.Status,
			Environment: c.Labels["launcher.environment"],
			CreatedAt:   c.Created,
		})
	}
	return out, nil
}

// TestRegistryAuth validates credentials against the registry.
func (m *Manager) TestRegistryAuth(ctx context.Context, creds RegistryCredentials) error {
	_, err := m.cli.RegistryLogin(ctx, creds.toAuthConfig())
	if err != nil {
		return fmt.Errorf("authentication failed for %s: %w", creds.Host, err)
	}
	return nil
}

// registryAuth returns the base64-encoded auth config for an image's registry,
// or empty string if no credentials are stored.
func (m *Manager) registryAuth(imageName string) string {
	if m.secrets == nil {
		return ""
	}
	ref, err := reference.ParseNormalizedNamed(imageName)
	if err != nil {
		return ""
	}
	host := reference.Domain(ref)
	raw, err := m.secrets.Get("internal-registries", "registry:"+host)
	if err != nil {
		return ""
	}
	var creds RegistryCredentials
	if json.Unmarshal([]byte(raw), &creds) != nil {
		return ""
	}
	creds.Host = host
	encoded, err := json.Marshal(creds.toAuthConfig())
	if err != nil {
		return ""
	}
	return base64.URLEncoding.EncodeToString(encoded)
}

// PullImage pulls the latest version of an image and records it within an environment.
func (m *Manager) PullImage(ctx context.Context, imageName, environment string) (string, error) {
	if environment == "" {
		environment = "global"
	}
	reader, err := m.cli.ImagePull(ctx, imageName, image.PullOptions{
		RegistryAuth: m.registryAuth(imageName),
	})
	if err != nil {
		return "", err
	}
	defer reader.Close()
	if _, err = io.Copy(io.Discard, reader); err != nil {
		return "", err
	}

	inspect, err := m.cli.ImageInspect(ctx, imageName)
	if err != nil {
		return "", fmt.Errorf("inspecting pulled image: %w", err)
	}
	digest := inspect.ID

	if err := m.store.RecordImagePull(imageName, digest, environment, 7); err != nil {
		return "", fmt.Errorf("recording pull: %w", err)
	}

	return digest, nil
}

// RevertImage re-tags the previous version of an image as current within an environment.
func (m *Manager) RevertImage(ctx context.Context, imageName, environment string) (string, error) {
	if environment == "" {
		environment = "global"
	}
	prevDigest, err := m.store.PreviousPullDigest(imageName, environment)
	if err != nil {
		return "", err
	}

	if err := m.cli.ImageTag(ctx, prevDigest, imageName); err != nil {
		return "", fmt.Errorf("tagging image: %w", err)
	}

	if err := m.store.RecordImagePull(imageName, prevDigest, environment, 7); err != nil {
		return "", fmt.Errorf("recording revert: %w", err)
	}

	return prevDigest, nil
}

// ListImageTags returns locally available tags for a given image name.
func (m *Manager) ListImageTags(ctx context.Context, imageName string) ([]string, error) {
	f := filters.NewArgs()
	f.Add("reference", imageName)

	images, err := m.cli.ImageList(ctx, image.ListOptions{Filters: f})
	if err != nil {
		return nil, err
	}

	var tags []string
	for _, img := range images {
		tags = append(tags, img.RepoTags...)
	}
	return tags, nil
}

// ResourceStatus returns current allocation state.
func (m *Manager) ResourceStatus() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	return map[string]any{
		"total_cpus":              m.cfg.TotalCPUs,
		"total_mem_mb":            m.cfg.TotalMemMB,
		"dedicated_cpus":          m.cfg.DedicatedCPUs,
		"dedicated_cpus_allocated": m.dedicatedCPUs,
		"shared_cpus":             m.cfg.SharedCPUs,
		"dedicated_mem_mb":        m.cfg.DedicatedMemMB,
		"dedicated_mem_mb_allocated": m.dedicatedMemMB,
		"shared_mem_mb":           m.cfg.SharedMemMB,
		"shared_mem_mb_allocated":  m.sharedMemMB,
		"running":                 m.runningCount,
		"max_containers":          m.cfg.MaxContainers,
	}
}

// Reconcile re-discovers running launcher-managed containers and re-attaches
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
	f.Add("label", "managed-by=launcher")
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
		memMB, _ := strconv.ParseInt(labels["launcher.memory-mb"], 10, 64)
		cpus, _ := strconv.ParseInt(labels["launcher.cpus"], 10, 64)
		timeoutSec, _ := strconv.Atoi(labels["launcher.timeout-sec"])
		env := labels["launcher.environment"]
		if env == "" {
			env = "global"
		}
		pool := labels["launcher.pool"]
		if pool == "" {
			pool = "dedicated" // backward compat with containers launched before pool support
		}

		if memMB <= 0 || cpus <= 0 {
			slog.Warn("reconcile: container missing resource labels", "container", c.ID[:12])
		}

		req := RunRequest{
			Image:       c.Image,
			Name:        labels["launcher.name"],
			Environment: env,
			MemoryMB:    memMB,
			CPUs:        cpus,
			Pool:        pool,
			TimeoutSec:  timeoutSec,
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
			if memMB > 0 {
				m.dedicatedMemMB += memMB
			}
		case "shared":
			if memMB > 0 {
				m.sharedMemMB += memMB
			}
		}
		m.runningCount++
		m.mu.Unlock()

		slog.Info("reconcile: re-attached watcher",
			"container", c.ID[:12], "image", c.Image, "environment", env, "timeout_remaining", req.TimeoutSec)

		go m.watchContainer(c.ID, req, 0)
	}

	// Phase 2: clean up exited containers (capture output, finish logs, remove)
	ef := filters.NewArgs()
	ef.Add("label", "managed-by=launcher")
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

// Delete stops and removes a single launcher-managed container by ID or name.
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
// managed by launcher.
func (m *Manager) resolveContainer(ctx context.Context, idOrName string) (string, error) {
	// First try direct lookup (works for IDs and Docker container names)
	inspect, err := m.cli.ContainerInspect(ctx, idOrName)
	if err == nil {
		if inspect.Config.Labels["managed-by"] != "launcher" {
			return "", fmt.Errorf("container %s is not managed by launcher", idOrName)
		}
		return inspect.ID, nil
	}

	// Fall back to searching by launcher.name label
	f := filters.NewArgs()
	f.Add("label", "managed-by=launcher")
	f.Add("label", "launcher.name="+idOrName)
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

// isNameInUse checks if any running launcher-managed container has the given name.
func (m *Manager) isNameInUse(ctx context.Context, name string) (bool, error) {
	f := filters.NewArgs()
	f.Add("label", "managed-by=launcher")
	f.Add("label", "launcher.name="+name)
	f.Add("status", "running")

	containers, err := m.cli.ContainerList(ctx, container.ListOptions{Filters: f})
	if err != nil {
		return false, err
	}
	return len(containers) > 0, nil
}

// DeleteAll stops and removes all launcher-managed containers.
// If environment is "global" or empty, deletes all. Otherwise filters by env label.
func (m *Manager) DeleteAll(ctx context.Context, environment string) (int, error) {
	f := filters.NewArgs()
	f.Add("label", "managed-by=launcher")
	f.Add("status", "running")
	if environment != "" && environment != "global" {
		f.Add("label", "launcher.environment="+environment)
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

// CheckImageForUpdate pulls the latest version of an image and compares its
// digest to the most recent pull on record. If the digest has changed, it records
// the pull, logs the update, and returns the new digest. If unchanged, it returns
// empty string with changed=false.
func (m *Manager) CheckImageForUpdate(ctx context.Context, imageName, environment string) (string, bool, error) {
	if environment == "" {
		environment = "global"
	}

	// Get current digest before pulling
	currentPulls, err := m.store.ImagePullHistory(imageName, 1, environment)
	if err != nil {
		return "", false, fmt.Errorf("checking pull history: %w", err)
	}
	var currentDigest string
	if len(currentPulls) > 0 {
		currentDigest = currentPulls[0].Digest
	}

	// Pull latest
	reader, err := m.cli.ImagePull(ctx, imageName, image.PullOptions{
		RegistryAuth: m.registryAuth(imageName),
	})
	if err != nil {
		return "", false, fmt.Errorf("pulling image: %w", err)
	}
	defer reader.Close()
	if _, err = io.Copy(io.Discard, reader); err != nil {
		return "", false, fmt.Errorf("reading pull response: %w", err)
	}

	inspect, err := m.cli.ImageInspect(ctx, imageName)
	if err != nil {
		return "", false, fmt.Errorf("inspecting image: %w", err)
	}
	newDigest := inspect.ID

	if newDigest == currentDigest {
		return "", false, nil
	}

	// New version found
	if err := m.store.RecordImagePull(imageName, newDigest, environment, 7); err != nil {
		return "", false, fmt.Errorf("recording pull: %w", err)
	}

	slog.Info("image update detected",
		"image", imageName,
		"environment", environment,
		"old_digest", currentDigest,
		"new_digest", newDigest,
	)

	return newDigest, true, nil
}

// StartPollLoop runs a background goroutine that checks for image updates based
// on configured poll intervals. It ticks every 30 seconds and processes any polls
// that are due.
func (m *Manager) StartPollLoop(ctx context.Context) {
	// Run an initial check immediately
	m.runDuePolls(ctx)

	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.runDuePolls(ctx)
			}
		}
	}()
}

func (m *Manager) runDuePolls(ctx context.Context) {
	polls, err := m.store.DueImagePolls()
	if err != nil {
		slog.Error("failed to fetch due image polls", "error", err)
		return
	}

	for _, p := range polls {
		select {
		case <-ctx.Done():
			return
		default:
		}

		newDigest, changed, err := m.CheckImageForUpdate(ctx, p.Image, p.Environment)
		if err != nil {
			slog.Error("image poll check failed",
				"image", p.Image,
				"environment", p.Environment,
				"error", err,
			)
		} else if changed {
			// Record an action for the auto-update
			if _, err := m.store.InsertAction("images.poll_update", p.Image+" -> "+newDigest, "system", p.Environment); err != nil {
				slog.Error("failed to record poll update action", "error", err)
			}
		}

		if err := m.store.TouchImagePoll(p.ID); err != nil {
			slog.Error("failed to update poll timestamp", "id", p.ID, "error", err)
		}
	}
}

func (m *Manager) Close() error {
	return m.cli.Close()
}
