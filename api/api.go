package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"launcher/config"
	"launcher/docker"
	"launcher/secrets"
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

func New(cfg *config.Config, mgr *docker.Manager, s *store.Store, sec *secrets.Engine) *echo.Echo {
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

	// Registry auth
	api.PUT("/registries", setRegistryAuth(mgr, sec, s))
	api.DELETE("/registries", deleteRegistryAuth(sec, s))
	api.GET("/registries", listRegistries(sec, s))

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

// PUT /registries  { "host": "ghcr.io", "username": "x", "password": "y" }
// Also accepts identity_token or registry_token instead of username/password.
func setRegistryAuth(mgr *docker.Manager, sec *secrets.Engine, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body docker.RegistryCredentials
		if err := c.Bind(&body); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if body.Host == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "host is required"})
		}
		hasUserPass := body.Username != "" && body.Password != ""
		hasIdentity := body.IdentityToken != ""
		hasRegistry := body.RegistryToken != ""
		if !hasUserPass && !hasIdentity && !hasRegistry {
			return c.JSON(http.StatusBadRequest, map[string]string{
				"error": "credentials required: username+password, identity_token, or registry_token",
			})
		}

		recordAction(s, c, "registries.set", body.Host)

		if err := mgr.TestRegistryAuth(c.Request().Context(), body); err != nil {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": err.Error()})
		}

		creds, _ := json.Marshal(body)
		if err := sec.Put("registry:"+body.Host, string(creds)); err != nil {
			slog.Error("failed to store registry credentials", "host", body.Host, "error", err)
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to store credentials"})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "saved", "registry": body.Host})
	}
}

// DELETE /registries  { "host": "ghcr.io" }
func deleteRegistryAuth(sec *secrets.Engine, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body struct {
			Host string `json:"host"`
		}
		if err := c.Bind(&body); err != nil || body.Host == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "host is required"})
		}

		recordAction(s, c, "registries.delete", body.Host)

		if err := sec.Delete("registry:" + body.Host); err != nil {
			slog.Error("failed to delete registry credentials", "host", body.Host, "error", err)
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to delete credentials"})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "deleted", "registry": body.Host})
	}
}

// GET /registries
func listRegistries(sec *secrets.Engine, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		recordAction(s, c, "registries.list", "")

		names, err := sec.List()
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}

		var hosts []string
		for _, name := range names {
			if after, ok := strings.CutPrefix(name, "registry:"); ok {
				hosts = append(hosts, after)
			}
		}
		return c.JSON(http.StatusOK, map[string]any{"registries": hosts})
	}
}
