package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

	"launcher/docker"
	"launcher/secrets"
	"launcher/store"
)

// PUT /registries
func setRegistryAuth(mgr *docker.Manager, sec *secrets.Engine, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body docker.RegistryCredentials
		if err := c.Bind(&body); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		}
		if body.Host == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "host is required"})
		}
		if strings.Contains(body.Host, "/") {
			return c.JSON(http.StatusBadRequest, map[string]string{
				"error": "host must be a registry hostname only (e.g. registry.digitalocean.com), not a repository path",
			})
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
			slog.Error("registry auth test failed", "host", body.Host, "error", err)
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "registry authentication failed"})
		}

		creds, _ := json.Marshal(body)
		if err := sec.Put("internal-registries", "registry:"+body.Host, string(creds)); err != nil {
			slog.Error("failed to store registry credentials", "host", body.Host, "error", err)
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to store credentials"})
		}
		slog.Info("registry auth set", "host", body.Host)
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
		slog.Info("registry auth deleted", "host", body.Host)
		return c.JSON(http.StatusOK, map[string]string{"status": "deleted", "registry": body.Host})
	}
}

// GET /registries
func listRegistries(sec *secrets.Engine, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		recordAction(s, c, "registries.list", "", "")

		names, err := sec.List("internal-registries")
		if err != nil {
			return internalError(c, "failed to list registries", err)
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
