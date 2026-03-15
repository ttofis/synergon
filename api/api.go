package api

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"launcher/config"
	"launcher/docker"
	"launcher/store"
)

// recordAction is a helper that inserts an action and returns its ID.
func recordAction(s *store.Store, c echo.Context, action, detail string) int64 {
	id, err := s.InsertAction(action, detail, c.RealIP())
	if err != nil {
		slog.Error("failed to record action", "action", action, "error", err)
	}
	return id
}

func New(cfg *config.Config, mgr *docker.Manager, s *store.Store) *echo.Echo {
	e := echo.New()
	e.HideBanner = true

	e.Use(middleware.Recover())

	// Auth: bearer token
	api := e.Group("", tokenAuth(cfg.APIToken))

	// Container operations
	api.POST("/containers/run", runContainer(mgr, s))
	api.GET("/containers", listContainers(mgr, s))
	api.DELETE("/containers/:id", deleteContainer(mgr, s))
	api.DELETE("/containers", deleteAllContainers(mgr, s))

	// Image operations
	api.POST("/images/pull", pullImage(mgr, s))
	api.POST("/images/revert", revertImage(mgr, s))
	api.GET("/images/tags", listImageTags(mgr, s))

	// Status
	api.GET("/status", status(mgr, s))

	// Logs
	api.GET("/logs", logs(s))

	// Actions
	api.GET("/actions", actions(s))

	return e
}

// tokenAuth validates the Authorization: Bearer <token> header.
func tokenAuth(token string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			auth := c.Request().Header.Get("Authorization")
			if auth == "" || len(auth) < 8 || auth[:7] != "Bearer " {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "missing or invalid Authorization header"})
			}
			if auth[7:] != token {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "invalid token"})
			}
			return next(c)
		}
	}
}

// POST /containers/run
func runContainer(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var req docker.RunRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}

		req.ActionID = recordAction(s, c, "containers.run", req.Image)

		resp, err := mgr.Run(c.Request().Context(), req)
		if err != nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusCreated, resp)
	}
}

// GET /containers
func listContainers(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		recordAction(s, c, "containers.list", "")

		containers, err := mgr.ListRunning(c.Request().Context())
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, containers)
	}
}

// POST /images/pull  { "image": "alpine:latest" }
func pullImage(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body struct {
			Image string `json:"image"`
		}
		if err := c.Bind(&body); err != nil || body.Image == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "image is required"})
		}

		recordAction(s, c, "images.pull", body.Image)

		digest, err := mgr.PullImage(c.Request().Context(), body.Image)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "pulled", "image": body.Image, "digest": digest})
	}
}

// POST /images/revert  { "image": "alpine:latest" }
func revertImage(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body struct {
			Image string `json:"image"`
		}
		if err := c.Bind(&body); err != nil || body.Image == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "image is required"})
		}

		recordAction(s, c, "images.revert", body.Image)

		digest, err := mgr.RevertImage(c.Request().Context(), body.Image)
		if err != nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "reverted", "image": body.Image, "digest": digest})
	}
}

// GET /images/tags?image=alpine
func listImageTags(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		img := c.QueryParam("image")
		if img == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "image query param required"})
		}

		recordAction(s, c, "images.tags", img)

		tags, err := mgr.ListImageTags(c.Request().Context(), img)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"image": img, "tags": tags})
	}
}

// DELETE /containers/:id
func deleteContainer(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		id := c.Param("id")
		recordAction(s, c, "containers.delete", id)

		if err := mgr.Delete(c.Request().Context(), id); err != nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "stopped", "container_id": id})
	}
}

// DELETE /containers
func deleteAllContainers(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		recordAction(s, c, "containers.delete_all", "")

		stopped, err := mgr.DeleteAll(c.Request().Context())
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"status": "stopped", "count": stopped})
	}
}

// GET /status
func status(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		recordAction(s, c, "status", "")
		return c.JSON(http.StatusOK, mgr.ResourceStatus())
	}
}

// GET /logs?limit=50
func logs(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		recordAction(s, c, "logs", "")

		limit := 50
		if v := c.QueryParam("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				limit = n
			}
		}
		entries, err := s.RecentLogs(limit)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, entries)
	}
}

// GET /actions?limit=50
func actions(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		limit := 50
		if v := c.QueryParam("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				limit = n
			}
		}
		entries, err := s.RecentActions(limit)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, entries)
	}
}
