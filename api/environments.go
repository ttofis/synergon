package api

import (
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/labstack/echo/v4"

	"launcher/secrets"
	"launcher/store"
)

var validEnvName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

// POST /environments  { "name": "staging" }
func createEnvironment(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body struct {
			Name string `json:"name"`
		}
		if err := c.Bind(&body); err != nil || body.Name == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "name is required"})
		}
		if !validEnvName.MatchString(body.Name) {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "name must match [a-zA-Z0-9][a-zA-Z0-9_-]*"})
		}

		if err := s.CreateEnvironment(body.Name); err != nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}

		recordAction(s, c, "environments.create", body.Name, body.Name)
		slog.Info("environment created", "environment", body.Name)
		return c.JSON(http.StatusCreated, map[string]string{"status": "created", "environment": body.Name})
	}
}

// GET /environments
func listEnvironments(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		envs, err := s.ListEnvironments()
		if err != nil {
			return internalError(c, "failed to list environments", err)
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
		slog.Info("environment deleted", "environment", name)
		return c.JSON(http.StatusOK, map[string]string{"status": "deleted", "environment": name})
	}
}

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
			return internalError(c, "failed to check environment", err)
		}
		if !exists {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "environment not found"})
		}

		recordAction(s, c, "secrets.set", body.Key, envName)

		if err := sec.Put(envName, body.Key, body.Value); err != nil {
			return internalError(c, "failed to save secret", err)
		}
		slog.Info("secret set", "environment", envName, "key", body.Key)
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
			return internalError(c, "failed to delete secret", err)
		}
		slog.Info("secret deleted", "environment", envName, "key", body.Key)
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
			return internalError(c, "failed to check environment", err)
		}
		if !exists {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "environment not found"})
		}

		names, err := sec.List(envName)
		if err != nil {
			return internalError(c, "failed to list secrets", err)
		}
		return c.JSON(http.StatusOK, map[string]any{"environment": envName, "keys": names})
	}
}
