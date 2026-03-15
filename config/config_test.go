package config

import (
	"os"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	// Clear any env that would interfere
	os.Unsetenv("ERGON_API_TOKEN")
	os.Unsetenv("ERGON_TOTAL_CPUS")
	os.Unsetenv("ERGON_TOTAL_MEM_MB")
	os.Unsetenv("ERGON_MAX_CONTAINERS")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.Port != "8080" {
		t.Errorf("expected port 8080, got %s", cfg.Port)
	}
	if cfg.APIToken == "" {
		t.Error("expected auto-generated token, got empty")
	}
	if len(cfg.APIToken) != 64 {
		t.Errorf("expected 64-char hex token, got %d chars", len(cfg.APIToken))
	}
	if cfg.TotalCPUs <= 0 {
		t.Errorf("expected TotalCPUs > 0, got %d", cfg.TotalCPUs)
	}
	if cfg.TotalMemMB <= 0 {
		t.Errorf("expected TotalMemMB > 0, got %d", cfg.TotalMemMB)
	}
}

func TestLoadFromEnv(t *testing.T) {
	t.Setenv("ERGON_PORT", "9090")
	t.Setenv("ERGON_API_TOKEN", "testtoken123")
	t.Setenv("ERGON_TOTAL_CPUS", "8")
	t.Setenv("ERGON_TOTAL_MEM_MB", "16384")
	t.Setenv("ERGON_MAX_CONTAINERS", "50")
	t.Setenv("ERGON_DEDICATED_CPUS", "4")
	t.Setenv("ERGON_SHARED_CPUS", "4")
	t.Setenv("ERGON_DEDICATED_MEM_MB", "8192")
	t.Setenv("ERGON_SHARED_MEM_MB", "8192")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.Port != "9090" {
		t.Errorf("expected port 9090, got %s", cfg.Port)
	}
	if cfg.APIToken != "testtoken123" {
		t.Errorf("expected token testtoken123, got %s", cfg.APIToken)
	}
	if cfg.TotalCPUs != 8 {
		t.Errorf("expected 8 CPUs, got %d", cfg.TotalCPUs)
	}
	if cfg.TotalMemMB != 16384 {
		t.Errorf("expected 16384 MB, got %d", cfg.TotalMemMB)
	}
	if cfg.MaxContainers != 50 {
		t.Errorf("expected 50 max containers, got %d", cfg.MaxContainers)
	}
	if cfg.DedicatedCPUs != 4 {
		t.Errorf("expected 4 dedicated CPUs, got %d", cfg.DedicatedCPUs)
	}
	if cfg.SharedCPUs != 4 {
		t.Errorf("expected 4 shared CPUs, got %d", cfg.SharedCPUs)
	}
	if cfg.DedicatedMemMB != 8192 {
		t.Errorf("expected 8192 dedicated MB, got %d", cfg.DedicatedMemMB)
	}
	if cfg.SharedMemMB != 8192 {
		t.Errorf("expected 8192 shared MB, got %d", cfg.SharedMemMB)
	}
}

func TestLoadPoolDefaults(t *testing.T) {
	// When no pool env vars set, all resources go to dedicated
	t.Setenv("ERGON_TOTAL_CPUS", "4")
	t.Setenv("ERGON_TOTAL_MEM_MB", "8192")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.DedicatedCPUs != 4 {
		t.Errorf("expected 4 dedicated CPUs by default, got %d", cfg.DedicatedCPUs)
	}
	if cfg.SharedCPUs != 0 {
		t.Errorf("expected 0 shared CPUs by default, got %d", cfg.SharedCPUs)
	}
	if cfg.DedicatedMemMB != 8192 {
		t.Errorf("expected 8192 dedicated MB by default, got %d", cfg.DedicatedMemMB)
	}
	if cfg.SharedMemMB != 0 {
		t.Errorf("expected 0 shared MB by default, got %d", cfg.SharedMemMB)
	}
}

func TestLoadPoolOverlapAllowed(t *testing.T) {
	// dedicated + shared > total is now allowed — pools share physical cores
	t.Setenv("ERGON_TOTAL_CPUS", "4")
	t.Setenv("ERGON_TOTAL_MEM_MB", "8192")
	t.Setenv("ERGON_DEDICATED_CPUS", "3")
	t.Setenv("ERGON_SHARED_CPUS", "3")
	t.Setenv("ERGON_DEDICATED_MEM_MB", "4096")
	t.Setenv("ERGON_SHARED_MEM_MB", "4096")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if cfg.DedicatedCPUs != 3 || cfg.SharedCPUs != 3 {
		t.Errorf("expected 3/3, got %d/%d", cfg.DedicatedCPUs, cfg.SharedCPUs)
	}
}

func TestLoadDedicatedExceedsTotal(t *testing.T) {
	t.Setenv("ERGON_TOTAL_CPUS", "4")
	t.Setenv("ERGON_TOTAL_MEM_MB", "8192")
	t.Setenv("ERGON_DEDICATED_CPUS", "5")

	_, err := Load()
	if err == nil {
		t.Error("expected error when ERGON_DEDICATED_CPUS > ERGON_TOTAL_CPUS")
	}
}

func TestLoadSharedPhysicalExceedsTotal(t *testing.T) {
	// SharedCPUs=20 at 4 per core = 5 physical cores, exceeds total of 4
	t.Setenv("ERGON_TOTAL_CPUS", "4")
	t.Setenv("ERGON_TOTAL_MEM_MB", "8192")
	t.Setenv("ERGON_DEDICATED_CPUS", "0")
	t.Setenv("ERGON_SHARED_CPUS", "20")
	t.Setenv("ERGON_SHARED_CORES_PER_CORE", "4")
	t.Setenv("ERGON_SHARED_MEM_MB", "8192")

	_, err := Load()
	if err == nil {
		t.Error("expected error when shared pool needs more physical cores than total")
	}
}

func TestLoadSharedCoresPerCore(t *testing.T) {
	t.Setenv("ERGON_TOTAL_CPUS", "4")
	t.Setenv("ERGON_TOTAL_MEM_MB", "8192")
	t.Setenv("ERGON_SHARED_CORES_PER_CORE", "10")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.SharedCoresPerCore != 10 {
		t.Errorf("expected 10 shared cores per core, got %d", cfg.SharedCoresPerCore)
	}
}

func TestLoadSharedCoresPerCoreDefault(t *testing.T) {
	t.Setenv("ERGON_TOTAL_CPUS", "4")
	t.Setenv("ERGON_TOTAL_MEM_MB", "8192")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.SharedCoresPerCore != 4 {
		t.Errorf("expected default 4 shared cores per core, got %d", cfg.SharedCoresPerCore)
	}
}

func TestLoadPoolBothZero(t *testing.T) {
	t.Setenv("ERGON_TOTAL_CPUS", "4")
	t.Setenv("ERGON_TOTAL_MEM_MB", "8192")
	t.Setenv("ERGON_DEDICATED_CPUS", "0")
	t.Setenv("ERGON_SHARED_CPUS", "0")

	_, err := Load()
	if err == nil {
		t.Error("expected error when both CPU pools are 0")
	}
}

func TestLoadLogOutputLimitsDefaults(t *testing.T) {
	t.Setenv("ERGON_TOTAL_CPUS", "4")
	t.Setenv("ERGON_TOTAL_MEM_MB", "8192")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.LogOutputMaxLines != 500 {
		t.Errorf("expected 500 max lines, got %d", cfg.LogOutputMaxLines)
	}
	if cfg.LogOutputMaxBytes != 512000 {
		t.Errorf("expected 512000 max bytes, got %d", cfg.LogOutputMaxBytes)
	}
}

func TestLoadLogOutputLimitsFromEnv(t *testing.T) {
	t.Setenv("ERGON_TOTAL_CPUS", "4")
	t.Setenv("ERGON_TOTAL_MEM_MB", "8192")
	t.Setenv("ERGON_LOG_OUTPUT_MAX_LINES", "1000")
	t.Setenv("ERGON_LOG_OUTPUT_MAX_BYTES", "1048576")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.LogOutputMaxLines != 1000 {
		t.Errorf("expected 1000 max lines, got %d", cfg.LogOutputMaxLines)
	}
	if cfg.LogOutputMaxBytes != 1048576 {
		t.Errorf("expected 1048576 max bytes, got %d", cfg.LogOutputMaxBytes)
	}
}

func TestLoadLogOutputLimitsInvalid(t *testing.T) {
	t.Setenv("ERGON_TOTAL_CPUS", "4")
	t.Setenv("ERGON_TOTAL_MEM_MB", "8192")
	t.Setenv("ERGON_LOG_OUTPUT_MAX_LINES", "notanumber")

	_, err := Load()
	if err == nil {
		t.Error("expected error for invalid ERGON_LOG_OUTPUT_MAX_LINES")
	}
}

func TestLoadTLSPartialConfig(t *testing.T) {
	t.Setenv("ERGON_TLS_CERT", "/path/to/cert.pem")
	// TLS_KEY intentionally not set
	os.Unsetenv("ERGON_TLS_KEY")

	_, err := Load()
	if err == nil {
		t.Error("expected error when only TLS_CERT is set")
	}
}

func TestLoadTLSFullConfig(t *testing.T) {
	t.Setenv("ERGON_TOTAL_CPUS", "4")
	t.Setenv("ERGON_TOTAL_MEM_MB", "8192")
	t.Setenv("ERGON_TLS_CERT", "/path/to/cert.pem")
	t.Setenv("ERGON_TLS_KEY", "/path/to/key.pem")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.TLSCert != "/path/to/cert.pem" {
		t.Errorf("expected cert path, got %s", cfg.TLSCert)
	}
	if cfg.TLSKey != "/path/to/key.pem" {
		t.Errorf("expected key path, got %s", cfg.TLSKey)
	}
}

func TestLoadInvalidEnv(t *testing.T) {
	t.Setenv("ERGON_TOTAL_CPUS", "notanumber")
	_, err := Load()
	if err == nil {
		t.Error("expected error for invalid ERGON_TOTAL_CPUS")
	}
}

func TestEnvOrDefault(t *testing.T) {
	os.Unsetenv("TEST_ENVORD_KEY")
	if v := envOrDefault("TEST_ENVORD_KEY", "fallback"); v != "fallback" {
		t.Errorf("expected fallback, got %s", v)
	}
	t.Setenv("TEST_ENVORD_KEY", "custom")
	if v := envOrDefault("TEST_ENVORD_KEY", "fallback"); v != "custom" {
		t.Errorf("expected custom, got %s", v)
	}
}
