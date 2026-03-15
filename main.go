package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"launcher/api"
	"launcher/config"
	"launcher/docker"
	"launcher/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Resources: %d CPUs, %d MB RAM (shared_cores=%v, max_containers=%d)\n",
		cfg.TotalCPUs, cfg.TotalMemMB, cfg.SharedCores, cfg.MaxContainers)

	s, err := store.New(cfg.DBPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "store: %v\n", err)
		os.Exit(1)
	}
	defer s.Close()

	mgr, err := docker.NewManager(cfg, s)
	if err != nil {
		fmt.Fprintf(os.Stderr, "docker: %v\n", err)
		os.Exit(1)
	}
	defer mgr.Close()

	// Re-adopt any containers still running from before a restart
	if err := mgr.Reconcile(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "reconcile warning: %v\n", err)
	}

	// Prune logs older than 7 days, check every hour
	pruneCtx, pruneCancel := context.WithCancel(context.Background())
	defer pruneCancel()
	s.StartPruneLoop(pruneCtx, 1*time.Hour, 7*24*time.Hour)

	e := api.New(cfg, mgr, s)

	// Start server in goroutine
	go func() {
		addr := ":" + cfg.Port
		fmt.Printf("Listening on %s\n", addr)
		if err := e.Start(addr); err != nil {
			fmt.Printf("server stopped: %v\n", err)
		}
	}()

	// Graceful shutdown on SIGINT/SIGTERM
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	fmt.Println("Shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := e.Shutdown(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "shutdown: %v\n", err)
	}
}
