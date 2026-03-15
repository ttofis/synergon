package api

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"

	"launcher/docker"
	"launcher/store"
)

// POST /containers/run
func runContainer(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var req docker.RunRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if req.Environment == "" {
			req.Environment = "global"
		}

		req.ActionID = recordAction(s, c, "containers.run", req.Image, req.Environment)

		resp, err := mgr.Run(c.Request().Context(), req)
		if err != nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		slog.Info("container created",
			"container_id", resp.ContainerID,
			"image", req.Image,
			"environment", req.Environment,
			"pool", req.Pool,
			"cpus", req.CPUs,
			"memory_mb", req.MemoryMB,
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
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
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
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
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
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		slog.Info("all containers deleted", "environment", env, "count", stopped)
		return c.JSON(http.StatusOK, map[string]any{"status": "stopped", "count": stopped})
	}
}
