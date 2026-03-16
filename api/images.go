package api

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"

	"ergon/docker"
	"ergon/store"
)

// GET /images
func listImages(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		images, err := s.ListImages()
		if err != nil {
			return internalError(c, "failed to list images", err)
		}
		return c.JSON(http.StatusOK, map[string]any{"images": images})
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

		recordAction(s, c, "images.pull", body.Image, "global")

		digest, err := mgr.PullImage(c.Request().Context(), body.Image)
		if err != nil {
			return internalError(c, "failed to pull image", err)
		}
		slog.Info("image pulled", "image", body.Image, "digest", digest)
		return c.JSON(http.StatusOK, map[string]string{
			"status": "pulled", "image": body.Image, "digest": digest,
		})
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

		recordAction(s, c, "images.revert", body.Image, "global")

		digest, err := mgr.RevertImage(c.Request().Context(), body.Image)
		if err != nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		slog.Info("image reverted", "image", body.Image, "digest", digest)
		return c.JSON(http.StatusOK, map[string]string{
			"status": "reverted", "image": body.Image, "digest": digest,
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
			return internalError(c, "failed to list image tags", err)
		}
		return c.JSON(http.StatusOK, map[string]any{"image": img, "tags": tags})
	}
}

// POST /images/polls  { "image": "alpine:latest", "interval_sec": 600 }
func createImagePoll(mgr *docker.Manager, s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body struct {
			Image       string `json:"image"`
			IntervalSec int    `json:"interval_sec"`
		}
		if err := c.Bind(&body); err != nil || body.Image == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "image is required"})
		}
		if body.IntervalSec <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "interval_sec must be > 0"})
		}

		// Image must have been pulled first
		allowed, err := s.IsImageAllowed(body.Image)
		if err != nil {
			return internalError(c, "failed to check image status", err)
		}
		if !allowed {
			return c.JSON(http.StatusConflict, map[string]string{"error": "image must be pulled before creating a poll"})
		}

		recordAction(s, c, "images.polls.create", body.Image, "global")

		if err := s.CreateImagePoll(body.Image, body.IntervalSec); err != nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		slog.Info("image poll created", "image", body.Image, "interval_sec", body.IntervalSec)
		return c.JSON(http.StatusCreated, map[string]any{
			"status": "created", "image": body.Image, "interval_sec": body.IntervalSec,
		})
	}
}

// GET /images/polls
func listImagePolls(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		polls, err := s.ListImagePolls()
		if err != nil {
			return internalError(c, "failed to list image polls", err)
		}
		return c.JSON(http.StatusOK, map[string]any{"polls": polls})
	}
}

// PUT /images/polls  { "image": "alpine:latest", "interval_sec": 300 }
func updateImagePoll(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body struct {
			Image       string `json:"image"`
			IntervalSec int    `json:"interval_sec"`
		}
		if err := c.Bind(&body); err != nil || body.Image == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "image is required"})
		}
		if body.IntervalSec <= 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "interval_sec must be > 0"})
		}

		recordAction(s, c, "images.polls.update", body.Image, "global")

		if err := s.UpdateImagePoll(body.Image, body.IntervalSec); err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": err.Error()})
		}
		slog.Info("image poll updated", "image", body.Image, "interval_sec", body.IntervalSec)
		return c.JSON(http.StatusOK, map[string]any{
			"status": "updated", "image": body.Image, "interval_sec": body.IntervalSec,
		})
	}
}

// DELETE /images/polls  { "image": "alpine:latest" }
func deleteImagePoll(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		var body struct {
			Image string `json:"image"`
		}
		if err := c.Bind(&body); err != nil || body.Image == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "image is required"})
		}

		recordAction(s, c, "images.polls.delete", body.Image, "global")

		if err := s.DeleteImagePoll(body.Image); err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": err.Error()})
		}
		slog.Info("image poll deleted", "image", body.Image)
		return c.JSON(http.StatusOK, map[string]string{
			"status": "deleted", "image": body.Image,
		})
	}
}
