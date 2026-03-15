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
func recordAction(s *store.Store, c echo.Context, action, detail, environment string) int64 {
	id, err := s.InsertAction(action, detail, c.RealIP(), environment)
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
	api.GET("/images", listImages(s))
	api.POST("/images/pull", pullImage(mgr, s))
	api.POST("/images/revert", revertImage(mgr, s))
	api.GET("/images/tags", listImageTags(mgr, s))

	// Image poll configuration
	api.POST("/images/polls", createImagePoll(mgr, s))
	api.GET("/images/polls", listImagePolls(s))
	api.PUT("/images/polls", updateImagePoll(s))
	api.DELETE("/images/polls", deleteImagePoll(s))

	// Registry auth (stored in internal-registries environment)
	api.PUT("/registries", setRegistryAuth(mgr, sec, s))
	api.DELETE("/registries", deleteRegistryAuth(sec, s))
	api.GET("/registries", listRegistries(sec, s))

	// Environments
	api.POST("/environments", createEnvironment(s))
	api.GET("/environments", listEnvironments(s))
	api.DELETE("/environments/:name", deleteEnvironment(s, sec))

	// Environment secrets (env vars)
	api.PUT("/environments/:name/secrets", setEnvVar(sec, s))
	api.DELETE("/environments/:name/secrets", deleteEnvVar(sec, s))
	api.GET("/environments/:name/secrets", listEnvVars(sec, s))

	// Status
	api.GET("/status", status(mgr, s))

	// Logs
	api.GET("/logs", logs(s))
	api.GET("/logs/:id/output", logOutput(s))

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

// ---------------------------------------------------------------------------
// Containers
// ---------------------------------------------------------------------------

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
		return c.JSON(http.StatusOK, map[string]any{"status": "stopped", "count": stopped})
	}
}

// ---------------------------------------------------------------------------
// Images
// ---------------------------------------------------------------------------

// GET /images?environment=
func listImages(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		env := c.QueryParam("environment")
		images, err := s.ListImages(env)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"images": images})
	}
}

// POST /images/pull  { "image": "alpine:latest", "environment": "staging" }
func pullImage(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body struct {
			Image       string `json:"image"`
			Environment string `json:"environment"`
		}
		if err := c.Bind(&body); err != nil || body.Image == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "image is required"})
		}
		if body.Environment == "" {
			body.Environment = "global"
		}

		recordAction(s, c, "images.pull", body.Image, body.Environment)

		digest, err := mgr.PullImage(c.Request().Context(), body.Image, body.Environment)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{
			"status": "pulled", "image": body.Image, "digest": digest, "environment": body.Environment,
		})
	}
}

// POST /images/revert  { "image": "alpine:latest", "environment": "staging" }
func revertImage(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body struct {
			Image       string `json:"image"`
			Environment string `json:"environment"`
		}
		if err := c.Bind(&body); err != nil || body.Image == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "image is required"})
		}
		if body.Environment == "" {
			body.Environment = "global"
		}

		recordAction(s, c, "images.revert", body.Image, body.Environment)

		digest, err := mgr.RevertImage(c.Request().Context(), body.Image, body.Environment)
		if err != nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{
			"status": "reverted", "image": body.Image, "digest": digest, "environment": body.Environment,
		})
	}
}

// GET /images/tags?image=alpine
func listImageTags(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		img := c.QueryParam("image")
		if img == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "image query param required"})
		}

		recordAction(s, c, "images.tags", img, "")

		tags, err := mgr.ListImageTags(c.Request().Context(), img)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"image": img, "tags": tags})
	}
}

// ---------------------------------------------------------------------------
// Image polls
// ---------------------------------------------------------------------------

// POST /images/polls  { "image": "alpine:latest", "environment": "staging", "interval_sec": 600 }
func createImagePoll(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body struct {
			Image       string `json:"image"`
			Environment string `json:"environment"`
			IntervalSec int    `json:"interval_sec"`
		}
		if err := c.Bind(&body); err != nil || body.Image == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "image is required"})
		}
		if body.Environment == "" {
			body.Environment = "global"
		}
		if body.IntervalSec <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "interval_sec must be > 0"})
		}

		// Image must have been pulled first
		allowed, err := s.IsImageAllowed(body.Image, body.Environment)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		if !allowed {
			return c.JSON(http.StatusConflict, map[string]string{"error": "image must be pulled before creating a poll"})
		}

		recordAction(s, c, "images.polls.create", body.Image, body.Environment)

		if err := s.CreateImagePoll(body.Image, body.Environment, body.IntervalSec); err != nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusCreated, map[string]any{
			"status": "created", "image": body.Image, "environment": body.Environment, "interval_sec": body.IntervalSec,
		})
	}
}

// GET /images/polls?environment=
func listImagePolls(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		env := c.QueryParam("environment")
		polls, err := s.ListImagePolls(env)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"polls": polls})
	}
}

// PUT /images/polls  { "image": "alpine:latest", "environment": "staging", "interval_sec": 300 }
func updateImagePoll(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body struct {
			Image       string `json:"image"`
			Environment string `json:"environment"`
			IntervalSec int    `json:"interval_sec"`
		}
		if err := c.Bind(&body); err != nil || body.Image == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "image is required"})
		}
		if body.Environment == "" {
			body.Environment = "global"
		}
		if body.IntervalSec <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "interval_sec must be > 0"})
		}

		recordAction(s, c, "images.polls.update", body.Image, body.Environment)

		if err := s.UpdateImagePoll(body.Image, body.Environment, body.IntervalSec); err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{
			"status": "updated", "image": body.Image, "environment": body.Environment, "interval_sec": body.IntervalSec,
		})
	}
}

// DELETE /images/polls  { "image": "alpine:latest", "environment": "staging" }
func deleteImagePoll(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body struct {
			Image       string `json:"image"`
			Environment string `json:"environment"`
		}
		if err := c.Bind(&body); err != nil || body.Image == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "image is required"})
		}
		if body.Environment == "" {
			body.Environment = "global"
		}

		recordAction(s, c, "images.polls.delete", body.Image, body.Environment)

		if err := s.DeleteImagePoll(body.Image, body.Environment); err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{
			"status": "deleted", "image": body.Image, "environment": body.Environment,
		})
	}
}

// ---------------------------------------------------------------------------
// Registry auth (global, stored in "internal-registries" environment)
// ---------------------------------------------------------------------------

// PUT /registries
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

		recordAction(s, c, "registries.set", body.Host, "")

		if err := mgr.TestRegistryAuth(c.Request().Context(), body); err != nil {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": err.Error()})
		}

		creds, _ := json.Marshal(body)
		if err := sec.Put("internal-registries", "registry:"+body.Host, string(creds)); err != nil {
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

		recordAction(s, c, "registries.delete", body.Host, "")

		if err := sec.Delete("internal-registries", "registry:"+body.Host); err != nil {
			slog.Error("failed to delete registry credentials", "host", body.Host, "error", err)
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to delete credentials"})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "deleted", "registry": body.Host})
	}
}

// GET /registries
func listRegistries(sec *secrets.Engine, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		recordAction(s, c, "registries.list", "", "")

		names, err := sec.List("internal-registries")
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

// ---------------------------------------------------------------------------
// Environments
// ---------------------------------------------------------------------------

// POST /environments  { "name": "staging" }
func createEnvironment(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body struct {
			Name string `json:"name"`
		}
		if err := c.Bind(&body); err != nil || body.Name == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "name is required"})
		}

		if err := s.CreateEnvironment(body.Name); err != nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}

		recordAction(s, c, "environments.create", body.Name, body.Name)
		return c.JSON(http.StatusCreated, map[string]string{"status": "created", "environment": body.Name})
	}
}

// GET /environments
func listEnvironments(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		envs, err := s.ListEnvironments()
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"environments": envs})
	}
}

// DELETE /environments/:name
func deleteEnvironment(s *store.Store, sec *secrets.Engine) echo.HandlerFunc {
	return func(c echo.Context) error {
		name := c.Param("name")

		recordAction(s, c, "environments.delete", name, "")

		// Clean up secrets for this environment
		if err := sec.DeleteByEnvironment(name); err != nil {
			slog.Error("failed to delete env secrets", "environment", name, "error", err)
		}

		if err := s.DeleteEnvironment(name); err != nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "deleted", "environment": name})
	}
}

// ---------------------------------------------------------------------------
// Environment secrets (env vars injected into containers)
// ---------------------------------------------------------------------------

// PUT /environments/:name/secrets  { "key": "DB_HOST", "value": "localhost" }
func setEnvVar(sec *secrets.Engine, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		envName := c.Param("name")
		if strings.HasPrefix(envName, "internal") {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "cannot modify internal environments"})
		}

		var body struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		}
		if err := c.Bind(&body); err != nil || body.Key == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "key is required"})
		}

		exists, err := s.EnvironmentExists(envName)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		if !exists {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "environment not found"})
		}

		recordAction(s, c, "secrets.set", body.Key, envName)

		if err := sec.Put(envName, body.Key, body.Value); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{
			"status": "saved", "environment": envName, "key": body.Key,
		})
	}
}

// DELETE /environments/:name/secrets  { "key": "DB_HOST" }
func deleteEnvVar(sec *secrets.Engine, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		envName := c.Param("name")
		if strings.HasPrefix(envName, "internal") {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "cannot modify internal environments"})
		}

		var body struct {
			Key string `json:"key"`
		}
		if err := c.Bind(&body); err != nil || body.Key == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "key is required"})
		}

		recordAction(s, c, "secrets.delete", body.Key, envName)

		if err := sec.Delete(envName, body.Key); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{
			"status": "deleted", "environment": envName, "key": body.Key,
		})
	}
}

// GET /environments/:name/secrets
func listEnvVars(sec *secrets.Engine, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		envName := c.Param("name")
		if strings.HasPrefix(envName, "internal") {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "cannot access internal environments"})
		}

		exists, err := s.EnvironmentExists(envName)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		if !exists {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "environment not found"})
		}

		names, err := sec.List(envName)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{"environment": envName, "keys": names})
	}
}

// ---------------------------------------------------------------------------
// Status, Logs, Actions
// ---------------------------------------------------------------------------

// GET /status
func status(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		recordAction(s, c, "status", "", "")
		return c.JSON(http.StatusOK, mgr.ResourceStatus())
	}
}

// GET /logs?limit=50&environment=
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
		entries, err := s.RecentLogs(limit, env)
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

// GET /actions?limit=50&environment=
func actions(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		env := c.QueryParam("environment")
		limit := 50
		if v := c.QueryParam("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				limit = n
			}
		}
		entries, err := s.RecentActions(limit, env)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, entries)
	}
}
