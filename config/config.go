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

	// Resource limits
	TotalCPUs   int64 // number of cores available
	TotalMemMB  int64 // MB of RAM available
	MaxContainers int

	// Shared core mode: allow overcommitting CPUs
	SharedCores bool

	// Storage
	DBPath string
}

func Load() (*Config, error) {
	cfg := &Config{
		Port:        envOrDefault("PORT", "8080"),
		APIToken:    os.Getenv("API_TOKEN"),
		SharedCores: envOrDefault("SHARED_CORES", "false") == "true",
		DBPath:      envOrDefault("DB_PATH", "/data/launcher.db"),
	}

	// Generate a random token if none provided and print it
	if cfg.APIToken == "" {
		token, err := generateToken(32)
		if err != nil {
			return nil, fmt.Errorf("generating token: %w", err)
		}
		cfg.APIToken = token
		slog.Warn("no API_TOKEN set, generated token", "token", token)
	}

	// Detect or override CPU count
	if v := os.Getenv("TOTAL_CPUS"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid TOTAL_CPUS: %w", err)
		}
		cfg.TotalCPUs = n
	} else {
		cfg.TotalCPUs = int64(runtime.NumCPU())
	}

	// Detect or override memory
	if v := os.Getenv("TOTAL_MEM_MB"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid TOTAL_MEM_MB: %w", err)
		}
		cfg.TotalMemMB = n
	} else {
		mem, err := detectMemoryMB()
		if err != nil {
			return nil, fmt.Errorf("detecting memory: %w", err)
		}
		cfg.TotalMemMB = mem
	}

	// Max containers
	if v := os.Getenv("MAX_CONTAINERS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("invalid MAX_CONTAINERS: %w", err)
		}
		cfg.MaxContainers = n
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
