package docker

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"

	"launcher/config"
	"launcher/store"
)

// RunRequest describes a container to launch.
type RunRequest struct {
	Image      string   `json:"image"`
	Command    []string `json:"command"`
	TimeoutSec int      `json:"timeout_sec"` // 0 = no timeout
	MemoryMB   int64    `json:"memory_mb"`   // required
	CPUs       int64    `json:"cpus"`         // required (cores)
	ActionID   int64    `json:"-"`            // set by the API layer, not from JSON
}

// RunResponse is returned after a container is started.
type RunResponse struct {
	ContainerID string `json:"container_id"`
	LogID       int64  `json:"log_id"`
}

// ContainerInfo is returned when listing running containers.
type ContainerInfo struct {
	ContainerID string   `json:"container_id"`
	Image       string   `json:"image"`
	Command     string   `json:"command"`
	State       string   `json:"state"`
	Status      string   `json:"status"`
	CreatedAt   int64    `json:"created_at"`
}

// Manager handles Docker operations and resource accounting.
type Manager struct {
	cli   *client.Client
	cfg   *config.Config
	store *store.Store

	mu           sync.Mutex
	allocCPUs    int64 // currently allocated cores
	allocMemMB   int64 // currently allocated MB
	runningCount int
}

func NewManager(cfg *config.Config, s *store.Store) (*Manager, error) {
	cli, err := client.NewClientWithOpts(
		client.FromEnv,
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		return nil, fmt.Errorf("docker client: %w", err)
	}

	// Quick connectivity check
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := cli.Ping(ctx); err != nil {
		return nil, fmt.Errorf("docker ping: %w", err)
	}

	return &Manager{
		cli:   cli,
		cfg:   cfg,
		store: s,
	}, nil
}

// Run creates and starts a container, respecting resource limits.
// The image must have been previously pulled via PullImage.
func (m *Manager) Run(ctx context.Context, req RunRequest) (*RunResponse, error) {
	if req.MemoryMB <= 0 {
		return nil, fmt.Errorf("memory_mb is required and must be > 0")
	}
	if req.CPUs <= 0 {
		return nil, fmt.Errorf("cpus is required and must be > 0")
	}

	allowed, err := m.store.IsImageAllowed(req.Image)
	if err != nil {
		return nil, fmt.Errorf("checking image allowlist: %w", err)
	}
	if !allowed {
		return nil, fmt.Errorf("image %q has not been pulled through the API — pull it first", req.Image)
	}

	m.mu.Lock()

	// Check container count limit
	if m.cfg.MaxContainers > 0 && m.runningCount >= m.cfg.MaxContainers {
		m.mu.Unlock()
		return nil, fmt.Errorf("max container limit reached (%d)", m.cfg.MaxContainers)
	}

	// Check memory
	if m.allocMemMB+req.MemoryMB > m.cfg.TotalMemMB {
		m.mu.Unlock()
		return nil, fmt.Errorf("insufficient memory: requested %dMB, available %dMB",
			req.MemoryMB, m.cfg.TotalMemMB-m.allocMemMB)
	}

	// Check CPUs — in shared mode, only validate each container asks for ≤ total cores
	if m.cfg.SharedCores {
		if req.CPUs > m.cfg.TotalCPUs {
			m.mu.Unlock()
			return nil, fmt.Errorf("requested %d CPUs exceeds total %d", req.CPUs, m.cfg.TotalCPUs)
		}
	} else {
		if m.allocCPUs+req.CPUs > m.cfg.TotalCPUs {
			m.mu.Unlock()
			return nil, fmt.Errorf("insufficient CPUs: requested %d, available %d",
				req.CPUs, m.cfg.TotalCPUs-m.allocCPUs)
		}
	}

	// Reserve resources
	m.allocMemMB += req.MemoryMB
	if !m.cfg.SharedCores {
		m.allocCPUs += req.CPUs
	}
	m.runningCount++
	m.mu.Unlock()

	// Build container config
	nanoCPUs := req.CPUs * 1e9 // Docker uses NanoCPUs (1 core = 1e9)
	memBytes := req.MemoryMB * 1024 * 1024

	containerCfg := &container.Config{
		Image: req.Image,
		Cmd:   req.Command,
		Labels: map[string]string{
			"managed-by": "launcher",
		},
	}
	hostCfg := &container.HostConfig{
		Resources: container.Resources{
			NanoCPUs: nanoCPUs,
			Memory:   memBytes,
		},
		AutoRemove: true,
	}

	resp, err := m.cli.ContainerCreate(ctx, containerCfg, hostCfg, nil, nil, "")
	if err != nil {
		m.releaseResources(req)
		return nil, fmt.Errorf("create container: %w", err)
	}

	if err := m.cli.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		m.releaseResources(req)
		return nil, fmt.Errorf("start container: %w", err)
	}

	cmdStr := fmt.Sprintf("%v", req.Command)
	logID, err := m.store.InsertLog(req.ActionID, resp.ID, req.Image, cmdStr)
	if err != nil {
		// Non-fatal — container is already running
		fmt.Printf("warning: failed to insert log: %v\n", err)
	}

	// Background goroutine: wait for completion, enforce timeout, release resources
	go m.watchContainer(resp.ID, req, logID)

	return &RunResponse{
		ContainerID: resp.ID,
		LogID:       logID,
	}, nil
}

func (m *Manager) watchContainer(id string, req RunRequest, logID int64) {
	ctx := context.Background()

	if req.TimeoutSec > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(req.TimeoutSec)*time.Second)
		defer cancel()
	}

	startTime := time.Now()
	statusCh, errCh := m.cli.ContainerWait(ctx, id, container.WaitConditionRemoved)

	var exitCode int
	select {
	case err := <-errCh:
		if err != nil {
			// Timeout or other error — kill the container
			fmt.Printf("container %s wait error: %v — killing\n", id[:12], err)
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

	if logID > 0 {
		_ = m.store.FinishLog(logID, exitCode, finishedAt.UTC(), duration)
	}

	m.releaseResources(req)
}

func (m *Manager) releaseResources(req RunRequest) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.allocMemMB -= req.MemoryMB
	if !m.cfg.SharedCores {
		m.allocCPUs -= req.CPUs
	}
	m.runningCount--
}

// ListRunning returns launcher-managed containers that are currently running.
func (m *Manager) ListRunning(ctx context.Context) ([]ContainerInfo, error) {
	f := filters.NewArgs()
	f.Add("label", "managed-by=launcher")
	f.Add("status", "running")

	containers, err := m.cli.ContainerList(ctx, container.ListOptions{Filters: f})
	if err != nil {
		return nil, err
	}

	out := make([]ContainerInfo, 0, len(containers))
	for _, c := range containers {
		out = append(out, ContainerInfo{
			ContainerID: c.ID,
			Image:       c.Image,
			Command:     c.Command,
			State:       c.State,
			Status:      c.Status,
			CreatedAt:   c.Created,
		})
	}
	return out, nil
}

// PullImage pulls the latest version of an image and records it.
// Only the 7 most recent pulls per image are kept.
func (m *Manager) PullImage(ctx context.Context, imageName string) (string, error) {
	reader, err := m.cli.ImagePull(ctx, imageName, image.PullOptions{})
	if err != nil {
		return "", err
	}
	defer reader.Close()
	// Drain the pull output to completion
	if _, err = io.Copy(io.Discard, reader); err != nil {
		return "", err
	}

	// Get the digest of what we just pulled
	inspect, err := m.cli.ImageInspect(ctx, imageName)
	if err != nil {
		return "", fmt.Errorf("inspecting pulled image: %w", err)
	}
	digest := inspect.ID

	if err := m.store.RecordImagePull(imageName, digest, 7); err != nil {
		return "", fmt.Errorf("recording pull: %w", err)
	}

	return digest, nil
}

// RevertImage re-tags the previous version of an image as current.
// "Previous" means the second-most-recent pull recorded for this image.
func (m *Manager) RevertImage(ctx context.Context, imageName string) (string, error) {
	prevDigest, err := m.store.PreviousPullDigest(imageName)
	if err != nil {
		return "", err
	}

	// Tag the old digest back as the image name
	if err := m.cli.ImageTag(ctx, prevDigest, imageName); err != nil {
		return "", fmt.Errorf("tagging image: %w", err)
	}

	// Record this revert as a new pull entry so the history stays consistent
	if err := m.store.RecordImagePull(imageName, prevDigest, 7); err != nil {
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
		"total_cpus":      m.cfg.TotalCPUs,
		"allocated_cpus":  m.allocCPUs,
		"shared_cores":    m.cfg.SharedCores,
		"total_mem_mb":    m.cfg.TotalMemMB,
		"allocated_mem_mb": m.allocMemMB,
		"running":         m.runningCount,
		"max_containers":  m.cfg.MaxContainers,
	}
}

func (m *Manager) Close() error {
	return m.cli.Close()
}
