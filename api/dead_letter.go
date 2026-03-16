package api

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"

	"ergon/store"
)

// GET /dead-letters?environment=
func listDeadLetters(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		env := c.QueryParam("environment")
		items, err := s.ListDeadLetters(env)
		if err != nil {
			return internalError(c, "failed to list dead-letter queue", err)
		}
		if items == nil {
			items = []store.DeadLetterItem{}
		}
		return c.JSON(http.StatusOK, items)
	}
}

// DELETE /dead-letters/:id
func deleteDeadLetter(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		idStr := c.Param("id")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid dead-letter ID"})
		}

		recordAction(s, c, "dead-letter.delete", idStr, "")

		deleted, err := s.DeleteDeadLetter(id)
		if err != nil {
			return internalError(c, "failed to delete dead-letter item", err)
		}
		if !deleted {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "dead-letter item not found"})
		}
		slog.Info("dead-letter item deleted", "dead_letter_id", id)
		return c.JSON(http.StatusOK, map[string]any{"status": "deleted", "dead_letter_id": id})
	}
}

// DELETE /dead-letters?environment=
func clearDeadLetters(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		env := c.QueryParam("environment")
		recordAction(s, c, "dead-letter.clear", "", env)

		count, err := s.ClearDeadLetters(env)
		if err != nil {
			return internalError(c, "failed to clear dead-letter queue", err)
		}
		slog.Info("dead-letter queue cleared", "environment", env, "count", count)
		return c.JSON(http.StatusOK, map[string]any{"status": "cleared", "count": count})
	}
}
