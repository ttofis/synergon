package api

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"

	"ergon/docker"
	"ergon/store"
)

// POST /containers/run
func runContainer(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	type runOrQueueRequest struct {
		docker.RunRequest
		Queue bool `json:"queue"`
	}
	return func(c echo.Context) error {
		var req runOrQueueRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		}
		if req.Environment == "" {
			req.Environment = "global"
		}
		if req.Queue && req.Force {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "--queue and --force cannot be used together"})
		}

		resp, err := mgr.Run(c.Request().Context(), req.RunRequest)
		if err != nil {
			// Permanent errors (bad command, OCI failures) should never
			// be queued — they'll fail every time. Log the real error
			// and return the sanitized message.
			if docker.IsPermanent(err) {
				slog.Error("container run failed",
					"image", req.Image,
					"environment", req.Environment,
					"error", err,
				)
				return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
			}

			// With --queue, fall back to queuing on transient errors
			// (resource limits, races) instead of returning an error.
			if req.Queue {
				enqReq := docker.EnqueueRequest{
					Image:       req.Image,
					Command:     req.Command,
					Name:        req.Name,
					Environment: req.Environment,
					TimeoutSec:  req.TimeoutSec,
					MemoryMB:    req.MemoryMB,
					CPUs:        req.CPUs,
					Pool:        req.Pool,
				}
				qResp, qErr := mgr.Enqueue(c.Request().Context(), enqReq)
				if qErr != nil {
					return c.JSON(http.StatusConflict, map[string]string{"error": qErr.Error()})
				}
				slog.Info("container queued",
					"queue_id", qResp.QueueID,
					"image", req.Image,
					"environment", req.Environment,
					"pool", req.Pool,
					"cpus", req.CPUs,
					"memory_mb", req.MemoryMB,
					"reason", err.Error(),
				)
				return c.JSON(http.StatusAccepted, qResp)
			}
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}

		// Record action only after the container actually started.
		actionID := recordAction(s, c, "containers.run", req.Image, req.Environment)
		_ = s.UpdateLogActionID(resp.LogID, actionID)

		slog.Info("container created",
			"container_id", resp.ContainerID,
			"image", req.Image,
			"environment", req.Environment,
			"pool", req.Pool,
			"cpus", req.CPUs,
			"memory_mb", req.MemoryMB,
			"force", req.Force,
		)
		return c.JSON(http.StatusCreated, resp)
	}
}

// GET /containers?environment=
func listContainers(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		env := c.QueryParam("environment")
		recordAction(s, c, "containers.list", "", env)

		containers, err := mgr.ListRunning(c.Request().Context(), env)
		if err != nil {
			return internalError(c, "failed to list containers", err)
		}
		return c.JSON(http.StatusOK, containers)
	}
}

// DELETE /containers/:id — accepts container ID or name
func deleteContainer(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		idOrName := c.Param("id")
		recordAction(s, c, "containers.delete", idOrName, "")

		if err := mgr.Delete(c.Request().Context(), idOrName); err != nil {
			slog.Error("failed to delete container", "container", idOrName, "error", err)
			return c.JSON(http.StatusConflict, map[string]string{"error": "failed to delete container"})
		}
		slog.Info("container deleted", "container", idOrName)
		return c.JSON(http.StatusOK, map[string]string{"status": "stopped", "container_id": idOrName})
	}
}

// DELETE /containers?environment=
func deleteAllContainers(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		env := c.QueryParam("environment")
		recordAction(s, c, "containers.delete_all", "", env)

		stopped, err := mgr.DeleteAll(c.Request().Context(), env)
		if err != nil {
			return internalError(c, "failed to delete containers", err)
		}
		slog.Info("all containers deleted", "environment", env, "count", stopped)
		return c.JSON(http.StatusOK, map[string]any{"status": "stopped", "count": stopped})
	}
}
