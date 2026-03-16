package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ergon/api"
	"ergon/config"
	"ergon/docker"
	"ergon/secrets"
	"ergon/store"
)

const banner = `
  _____ ____   ____  ___  _   _
 | ____|  _ \ / ___|/ _ \| \ | |
 |  _| | |_) | |  _| | | |  \| |
 | |___|  _ <| |_| | |_| | |\  |
 |_____|_| \_\\____|\___/|_| \_|  %s
`

var version = "v1.5.0"

func main() {
	fmt.Printf(banner, version)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config failed", "error", err)
		os.Exit(1)
	}

	slog.Info("resources detected",
		"cpus", cfg.TotalCPUs,
		"mem_mb", cfg.TotalMemMB,
		"dedicated_cpus", cfg.DedicatedCPUs,
		"shared_cpus", cfg.SharedCPUs,
		"shared_cores_per_core", cfg.SharedCoresPerCore,
		"max_mem_per_container_mb", cfg.MaxMemPerContainerMB,
		"max_containers", cfg.MaxContainers,
	)

	s, err := store.New(cfg.DBPath)
	if err != nil {
		slog.Error("store failed", "error", err)
		os.Exit(1)
	}
	defer s.Close()

	sec, err := secrets.New(s.DB(), cfg.EncryptionKey)
	if err != nil {
		slog.Error("secrets engine failed", "error", err)
		os.Exit(1)
	}

	mgr, err := docker.NewManager(cfg, s, sec)
	if err != nil {
		slog.Error("docker failed", "error", err)
		os.Exit(1)
	}
	defer mgr.Close()

	// Re-adopt any containers still running from before a restart
	if err := mgr.Reconcile(context.Background()); err != nil {
		slog.Warn("reconcile failed", "error", err)
	}

	// Prune logs older than 7 days, check every hour
	pruneCtx, pruneCancel := context.WithCancel(context.Background())
	defer pruneCancel()
	s.StartPruneLoop(pruneCtx, 1*time.Hour, 7*24*time.Hour)

	// Start image poll loop — checks for due polls every 30s
	pollCtx, pollCancel := context.WithCancel(context.Background())
	defer pollCancel()
	mgr.StartPollLoop(pollCtx)

	// Start queue processor — checks for runnable queued items every 1s
	queueCtx, queueCancel := context.WithCancel(context.Background())
	defer queueCancel()
	mgr.StartQueueLoop(queueCtx)

	// Start cron processor — checks for due cron jobs every 1s
	cronCtx, cronCancel := context.WithCancel(context.Background())
	defer cronCancel()
	mgr.StartCronLoop(cronCtx)

	apiCtx, apiCancel := context.WithCancel(context.Background())
	defer apiCancel()
	e := api.New(apiCtx, cfg, mgr, s, sec)

	// Start server in goroutine
	go func() {
		addr := ":" + cfg.Port
		if cfg.TLSCert != "" {
			slog.Info("listening (TLS)", "addr", addr)
			if err := e.StartTLS(addr, cfg.TLSCert, cfg.TLSKey); err != nil {
				slog.Info("server stopped", "error", err)
			}
		} else {
			slog.Info("listening", "addr", addr)
			if err := e.Start(addr); err != nil {
				slog.Info("server stopped", "error", err)
			}
		}
	}()

	// Graceful shutdown on SIGINT/SIGTERM
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := e.Shutdown(ctx); err != nil {
		slog.Error("shutdown failed", "error", err)
	}
}
