package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"strconv"
)

type Config struct {
	// API
	Port     string
	APIToken string

	// Resource limits (total detected/overridden)
	TotalCPUs  int64 // number of cores available
	TotalMemMB int64 // MB of RAM available

	// Resource pool split
	DedicatedCPUs      int64 // cores reserved for dedicated pool (exclusive per container)
	SharedCPUs         int64 // cores available for shared pool (overcommit allowed)
	SharedCoresPerCore int64 // how many shared CPUs fit on one physical core (e.g. 10 = 10 shared/core)
	DedicatedMemMB     int64 // MB reserved for dedicated pool
	SharedMemMB        int64 // MB available for shared pool

	MaxContainers int

	// Container output capture limits
	LogOutputMaxLines int // max lines per stream (stdout/stderr)
	LogOutputMaxBytes int // max bytes per stream (stdout/stderr)

	// TLS (optional)
	TLSCert string // path to TLS certificate file
	TLSKey  string // path to TLS private key file

	// Encryption
	EncryptionKey []byte // 32 bytes for AES-256-GCM

	// Storage
	DBPath string
}

func Load() (*Config, error) {
	cfg := &Config{
		Port:     envOrDefault("ERGON_PORT", "8080"),
		APIToken: os.Getenv("ERGON_API_TOKEN"),
		DBPath:   envOrDefault("ERGON_DB_PATH", "/data/ergon.db"),
	}

	cfg.TLSCert = os.Getenv("ERGON_TLS_CERT")
	cfg.TLSKey = os.Getenv("ERGON_TLS_KEY")
	if (cfg.TLSCert == "") != (cfg.TLSKey == "") {
		return nil, fmt.Errorf("ERGON_TLS_CERT and ERGON_TLS_KEY must both be set or both be empty")
	}

	// Generate a random token if none provided and print it
	if cfg.APIToken == "" {
		token, err := generateToken(32)
		if err != nil {
			return nil, fmt.Errorf("generating token: %w", err)
		}
		cfg.APIToken = token
		slog.Warn("no ERGON_API_TOKEN set, generated token", "token", token)
	}

	// Detect or override CPU count
	if v := os.Getenv("ERGON_TOTAL_CPUS"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid ERGON_TOTAL_CPUS: %w", err)
		}
		cfg.TotalCPUs = n
	} else {
		cfg.TotalCPUs = int64(runtime.NumCPU())
	}

	// Detect or override memory
	if v := os.Getenv("ERGON_TOTAL_MEM_MB"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid ERGON_TOTAL_MEM_MB: %w", err)
		}
		cfg.TotalMemMB = n
	} else {
		mem, err := detectMemoryMB()
		if err != nil {
			return nil, fmt.Errorf("detecting memory: %w", err)
		}
		cfg.TotalMemMB = mem
	}

	// Resource pool split: dedicated vs shared
	// Defaults: all resources go to dedicated, shared gets 0 (disabled).
	cfg.DedicatedCPUs = cfg.TotalCPUs
	cfg.SharedCPUs = 0
	cfg.SharedCoresPerCore = 4
	cfg.DedicatedMemMB = cfg.TotalMemMB
	cfg.SharedMemMB = 0

	if v := os.Getenv("ERGON_DEDICATED_CPUS"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("invalid ERGON_DEDICATED_CPUS: must be a non-negative integer")
		}
		cfg.DedicatedCPUs = n
	}
	if v := os.Getenv("ERGON_SHARED_CPUS"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("invalid ERGON_SHARED_CPUS: must be a non-negative integer")
		}
		cfg.SharedCPUs = n
	}
	if v := os.Getenv("ERGON_SHARED_CORES_PER_CORE"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("invalid ERGON_SHARED_CORES_PER_CORE: must be a positive integer")
		}
		cfg.SharedCoresPerCore = n
	}
	if v := os.Getenv("ERGON_DEDICATED_MEM_MB"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("invalid ERGON_DEDICATED_MEM_MB: must be a non-negative integer")
		}
		cfg.DedicatedMemMB = n
	}
	if v := os.Getenv("ERGON_SHARED_MEM_MB"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("invalid ERGON_SHARED_MEM_MB: must be a non-negative integer")
		}
		cfg.SharedMemMB = n
	}

	if cfg.DedicatedCPUs > cfg.TotalCPUs {
		return nil, fmt.Errorf("ERGON_DEDICATED_CPUS (%d) exceeds ERGON_TOTAL_CPUS (%d)",
			cfg.DedicatedCPUs, cfg.TotalCPUs)
	}
	if cfg.SharedCPUs > 0 {
		// Physical cores needed for full shared pool = ceil(SharedCPUs / SharedCoresPerCore)
		physicalShared := (cfg.SharedCPUs + cfg.SharedCoresPerCore - 1) / cfg.SharedCoresPerCore
		if physicalShared > cfg.TotalCPUs {
			return nil, fmt.Errorf("ERGON_SHARED_CPUS (%d) at %d per core needs %d physical cores, exceeds ERGON_TOTAL_CPUS (%d)",
				cfg.SharedCPUs, cfg.SharedCoresPerCore, physicalShared, cfg.TotalCPUs)
		}
	}
	if cfg.DedicatedMemMB+cfg.SharedMemMB > cfg.TotalMemMB {
		return nil, fmt.Errorf("ERGON_DEDICATED_MEM_MB (%d) + ERGON_SHARED_MEM_MB (%d) exceeds ERGON_TOTAL_MEM_MB (%d)",
			cfg.DedicatedMemMB, cfg.SharedMemMB, cfg.TotalMemMB)
	}
	if cfg.DedicatedCPUs == 0 && cfg.SharedCPUs == 0 {
		return nil, fmt.Errorf("both ERGON_DEDICATED_CPUS and ERGON_SHARED_CPUS are 0 — at least one pool must have cores")
	}
	if cfg.DedicatedMemMB == 0 && cfg.SharedMemMB == 0 {
		return nil, fmt.Errorf("both ERGON_DEDICATED_MEM_MB and ERGON_SHARED_MEM_MB are 0 — at least one pool must have memory")
	}

	// Max containers
	if v := os.Getenv("ERGON_MAX_CONTAINERS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("invalid ERGON_MAX_CONTAINERS: %w", err)
		}
		cfg.MaxContainers = n
	}

	// Container output capture limits
	cfg.LogOutputMaxLines = 500
	cfg.LogOutputMaxBytes = 512000 // 0.5 MB
	if v := os.Getenv("ERGON_LOG_OUTPUT_MAX_LINES"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("invalid ERGON_LOG_OUTPUT_MAX_LINES: must be a positive integer")
		}
		cfg.LogOutputMaxLines = n
	}
	if v := os.Getenv("ERGON_LOG_OUTPUT_MAX_BYTES"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("invalid ERGON_LOG_OUTPUT_MAX_BYTES: must be a positive integer")
		}
		cfg.LogOutputMaxBytes = n
	}

	// Encryption key for secrets engine (hex-encoded, 64 chars = 32 bytes)
	if v := os.Getenv("ERGON_ENCRYPTION_KEY"); v != "" {
		key, err := hex.DecodeString(v)
		if err != nil || len(key) != 32 {
			return nil, fmt.Errorf("ERGON_ENCRYPTION_KEY must be 64 hex characters (32 bytes)")
		}
		cfg.EncryptionKey = key
	} else {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, fmt.Errorf("generating encryption key: %w", err)
		}
		cfg.EncryptionKey = key
		slog.Warn("no ERGON_ENCRYPTION_KEY set, generated ephemeral key — stored secrets will not survive restart")
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func generateToken(bytes int) (string, error) {
	b := make([]byte, bytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
