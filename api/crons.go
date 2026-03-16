package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/robfig/cron/v3"

	"ergon/docker"
	"ergon/store"
	"ergon/timeutil"
)

type cronCreateRequest struct {
	Name        string   `json:"name"`
	Schedule    string   `json:"schedule"`
	Interval    string   `json:"interval"`
	Image       string   `json:"image"`
	Command     []string `json:"command"`
	Environment string   `json:"environment"`
	TimeoutSec  int      `json:"timeout_sec"`
	MemoryMB    int64    `json:"memory_mb"`
	CPUs        int64    `json:"cpus"`
	Pool        string   `json:"pool"`
	Force       bool     `json:"force"`
}

type cronResponse struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Schedule    string  `json:"schedule,omitempty"`
	IntervalSec int     `json:"interval_sec,omitempty"`
	Image       string  `json:"image"`
	Command     string  `json:"command,omitempty"`
	Environment string  `json:"environment"`
	TimeoutSec  int     `json:"timeout_sec"`
	MemoryMB    int64   `json:"memory_mb"`
	CPUs        int64   `json:"cpus"`
	Pool        string  `json:"pool"`
	Force       bool    `json:"force"`
	LastRunAt   *string `json:"last_run_at"`
	NextRunAt   string  `json:"next_run_at"`
	CreatedAt   string  `json:"created_at"`
}

func cronToResponse(j store.CronJob) cronResponse {
	var lastRun *string
	if j.LastRunAt.Valid {
		s := j.LastRunAt.Time.Format(time.RFC3339)
		lastRun = &s
	}
	return cronResponse{
		ID:          j.ID,
		Name:        j.Name,
		Schedule:    j.Schedule,
		IntervalSec: j.IntervalSec,
		Image:       j.Image,
		Command:     j.Command,
		Environment: j.Environment,
		TimeoutSec:  j.TimeoutSec,
		MemoryMB:    j.MemoryMB,
		CPUs:        j.CPUs,
		Pool:        j.Pool,
		Force:       j.Force,
		LastRunAt:   lastRun,
		NextRunAt:   j.NextRunAt.Format(time.RFC3339),
		CreatedAt:   j.CreatedAt.Format(time.RFC3339),
	}
}

// POST /crons
func createCron(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var req cronCreateRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		}

		if req.Name == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "name is required"})
		}
		if !validEnvName.MatchString(req.Name) {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "name must match [a-zA-Z0-9][a-zA-Z0-9_-]*"})
		}
		if req.Image == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "image is required"})
		}
		if req.MemoryMB <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "memory_mb is required and must be > 0"})
		}
		if req.CPUs <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "cpus is required and must be > 0"})
		}
		if req.Schedule == "" && req.Interval == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "schedule or interval is required"})
		}
		if req.Schedule != "" && req.Interval != "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "provide schedule or interval, not both"})
		}

		// Parse interval string into seconds.
		var intervalSec int
		if req.Interval != "" {
			var parseErr error
			intervalSec, parseErr = timeutil.ParseDuration(req.Interval)
			if parseErr != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid interval: %v", parseErr)})
			}
			if intervalSec < 10 {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "interval must be at least 10s"})
			}
		}

		// Validate cron expression if provided.
		if req.Schedule != "" {
			parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
			if _, err := parser.Parse(req.Schedule); err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid cron schedule: %v", err)})
			}
		}

		pool := req.Pool
		if pool == "" {
			pool = "dedicated"
		}
		if pool != "dedicated" && pool != "shared" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "pool must be \"dedicated\" or \"shared\""})
		}

		// Calculate first run time.
		now := time.Now().UTC()
		nextRun, err := docker.CronNextRun(req.Schedule, intervalSec, now)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}

		cmdStr := "[]"
		if len(req.Command) > 0 {
			cmdBytes, _ := json.Marshal(req.Command)
			cmdStr = string(cmdBytes)
		}
		env := req.Environment
		if env == "" {
			env = "global"
		}

		id, err := s.CreateCron(req.Name, req.Schedule, intervalSec, req.Image, cmdStr, env, req.TimeoutSec, req.MemoryMB, req.CPUs, pool, req.Force, nextRun)
		if err != nil {
			slog.Error("failed to create cron", "name", req.Name, "error", err)
			return c.JSON(http.StatusConflict, map[string]string{"error": "failed to create cron — name may already exist"})
		}

		recordAction(s, c, "crons.create", req.Name, env)
		slog.Info("cron created",
			"name", req.Name,
			"image", req.Image,
			"schedule", req.Schedule,
			"interval", req.Interval,
			"interval_sec", intervalSec,
			"environment", env,
			"next_run_at", nextRun.Format(time.RFC3339),
		)

		job, _ := s.GetCron(req.Name)
		if job == nil {
			return c.JSON(http.StatusCreated, map[string]any{"id": id, "name": req.Name, "next_run_at": nextRun.Format(time.RFC3339)})
		}
		return c.JSON(http.StatusCreated, cronToResponse(*job))
	}
}

// GET /crons
func listCrons(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		jobs, err := s.ListCrons()
		if err != nil {
			return internalError(c, "failed to list crons", err)
		}
		resp := make([]cronResponse, len(jobs))
		for i, j := range jobs {
			resp[i] = cronToResponse(j)
		}
		return c.JSON(http.StatusOK, resp)
	}
}

// DELETE /crons/:name
func deleteCron(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		name := c.Param("name")
		recordAction(s, c, "crons.delete", name, "")

		deleted, err := s.DeleteCron(name)
		if err != nil {
			return internalError(c, "failed to delete cron", err)
		}
		if !deleted {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "cron not found"})
		}
		slog.Info("cron deleted", "name", name)
		return c.JSON(http.StatusOK, map[string]string{"status": "deleted", "name": name})
	}
}

// PUT /crons/:name/next
func setCronNext(s *store.Store) echo.HandlerFunc {
	type req struct {
		Time string `json:"time"`
	}
	return func(c echo.Context) error {
		name := c.Param("name")
		var body req
		if err := c.Bind(&body); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		}
		if body.Time == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "time is required"})
		}

		// Check cron exists.
		if _, err := s.GetCron(name); err != nil {
			if err == sql.ErrNoRows {
				return c.JSON(http.StatusNotFound, map[string]string{"error": "cron not found"})
			}
			return internalError(c, "failed to get cron", err)
		}

		nextRun, err := timeutil.ParseTimeOrDuration(body.Time, time.Now().UTC())
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}

		if !nextRun.After(time.Now().UTC()) {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "time must be in the future"})
		}

		updated, err := s.UpdateCronNextRun(name, nextRun)
		if err != nil {
			return internalError(c, "failed to update cron", err)
		}
		if !updated {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "cron not found"})
		}

		recordAction(s, c, "crons.set_next", name, "")
		slog.Info("cron next run updated", "name", name, "next_run_at", nextRun.Format(time.RFC3339))
		return c.JSON(http.StatusOK, map[string]string{"status": "updated", "name": name, "next_run_at": nextRun.Format(time.RFC3339)})
	}
}
