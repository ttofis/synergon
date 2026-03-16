package docker

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/docker/docker/client"

	"ergon/config"
	"ergon/secrets"
	"ergon/store"
)

// RunRequest describes a container to launch.
type RunRequest struct {
	Image       string   `json:"image"`
	Command     []string `json:"command"`
	Name        string   `json:"name"`        // optional user-defined name
	Environment string   `json:"environment"` // default: "global"
	TimeoutSec  int      `json:"timeout_sec"` // 0 = no timeout
	MemoryMB    int64    `json:"memory_mb"`   // required
	CPUs        int64    `json:"cpus"`        // required (cores)
	Pool        string   `json:"pool"`        // "dedicated" (default) or "shared"
	ActionID    int64    `json:"-"`           // set by the API layer, not from JSON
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

// Manager handles Docker operations and resource accounting.
type Manager struct {
	cli     *client.Client
	cfg     *config.Config
	store   *store.Store
	secrets *secrets.Engine

	mu             sync.Mutex
	dedicatedCPUs  int64 // allocated dedicated cores
	sharedCPUs     int64 // allocated shared CPUs (logical, not physical)
	allocatedMemMB int64 // total allocated memory across all containers
	runningCount   int
	pendingNames   map[string]struct{} // names claimed before container start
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

// ResourceStatus returns current allocation state.
func (m *Manager) ResourceStatus() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	return map[string]any{
		"total_cpus":               m.cfg.TotalCPUs,
		"total_mem_mb":             m.cfg.TotalMemMB,
		"mem_mb_allocated":         m.allocatedMemMB,
		"max_mem_per_container_mb": m.cfg.MaxMemPerContainerMB,
		"dedicated_cpus":           m.cfg.DedicatedCPUs,
		"dedicated_cpus_allocated": m.dedicatedCPUs,
		"shared_cpus":              m.cfg.SharedCPUs,
		"shared_cpus_allocated":    m.sharedCPUs,
		"shared_cores_per_core":    m.cfg.SharedCoresPerCore,
		"physical_cores_used":      m.physicalCoresUsed(),
		"running":                  m.runningCount,
		"max_containers":           m.cfg.MaxContainers,
	}
}

// physicalCoresUsed returns the total physical cores consumed by both pools.
// Must be called with m.mu held.
func (m *Manager) physicalCoresUsed() int64 {
	shared := m.sharedCPUs
	perCore := m.cfg.SharedCoresPerCore
	physicalShared := (shared + perCore - 1) / perCore // ceil division
	if shared == 0 {
		physicalShared = 0
	}
	return m.dedicatedCPUs + physicalShared
}

// canFit returns true if the current resource state could accommodate req
// without actually allocating anything. Used by the queue processor to avoid
// creating action records or log spam when resources are clearly insufficient.
func (m *Manager) canFit(req RunRequest) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Memory
	if m.cfg.MaxMemPerContainerMB > 0 && req.MemoryMB > m.cfg.MaxMemPerContainerMB {
		return false
	}
	if m.allocatedMemMB+req.MemoryMB > m.cfg.TotalMemMB {
		return false
	}

	// Container count
	if m.cfg.MaxContainers > 0 && m.runningCount >= m.cfg.MaxContainers {
		return false
	}

	// CPU pool + physical core constraint
	switch req.Pool {
	case "dedicated":
		if m.dedicatedCPUs+req.CPUs > m.cfg.DedicatedCPUs {
			return false
		}
		// Simulate allocation to check physical cores
		m.dedicatedCPUs += req.CPUs
		needed := m.physicalCoresUsed()
		m.dedicatedCPUs -= req.CPUs
		if needed > m.cfg.TotalCPUs {
			return false
		}
	case "shared":
		sharedCap := m.cfg.SharedCPUs * m.cfg.SharedCoresPerCore
		if m.sharedCPUs+req.CPUs > sharedCap {
			return false
		}
		m.sharedCPUs += req.CPUs
		needed := m.physicalCoresUsed()
		m.sharedCPUs -= req.CPUs
		if needed > m.cfg.TotalCPUs {
			return false
		}
	}

	return true
}

func (m *Manager) releaseResources(req RunRequest) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch req.Pool {
	case "dedicated":
		m.dedicatedCPUs -= req.CPUs
	case "shared":
		m.sharedCPUs -= req.CPUs
	}
	m.allocatedMemMB -= req.MemoryMB
	m.runningCount--
	m.releasePendingName(req.Name)
}

// releasePendingName removes a name from the pending set. Must be called with m.mu held.
func (m *Manager) releasePendingName(name string) {
	if name != "" {
		delete(m.pendingNames, name)
	}
}

func (m *Manager) Close() error {
	return m.cli.Close()
}
