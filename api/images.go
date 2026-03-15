package api

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"

	"launcher/docker"
	"launcher/store"
)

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
		slog.Info("image pulled", "image", body.Image, "digest", digest, "environment", body.Environment)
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
		slog.Info("image reverted", "image", body.Image, "digest", digest, "environment", body.Environment)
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
		slog.Info("image poll created", "image", body.Image, "environment", body.Environment, "interval_sec", body.IntervalSec)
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
		slog.Info("image poll updated", "image", body.Image, "environment", body.Environment, "interval_sec", body.IntervalSec)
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
		slog.Info("image poll deleted", "image", body.Image, "environment", body.Environment)
		return c.JSON(http.StatusOK, map[string]string{
			"status": "deleted", "image": body.Image, "environment": body.Environment,
		})
	}
}
