package api

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"

	"launcher/docker"
	"launcher/store"
)

// GET /status
func status(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		recordAction(s, c, "status", "", "")
		return c.JSON(http.StatusOK, mgr.ResourceStatus())
	}
}

// GET /logs?limit=50&environment=&before=
func logs(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		env := c.QueryParam("environment")
		recordAction(s, c, "logs", "", env)

		limit := 50
		if v := c.QueryParam("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				limit = n
			}
		}
		var before int64
		if v := c.QueryParam("before"); v != "" {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
				before = n
			}
		}
		entries, err := s.RecentLogs(limit, env, before)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, entries)
	}
}

// GET /logs/:id/output
func logOutput(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid log id"})
		}
		output, err := s.GetLogOutput(id)
		if err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "log not found"})
		}
		return c.JSON(http.StatusOK, output)
	}
}

// GET /actions?limit=50&environment=&before=
func actions(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		env := c.QueryParam("environment")
		limit := 50
		if v := c.QueryParam("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				limit = n
			}
		}
		var before int64
		if v := c.QueryParam("before"); v != "" {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
				before = n
			}
		}
		entries, err := s.RecentActions(limit, env, before)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, entries)
	}
}
