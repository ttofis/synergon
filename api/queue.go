package api

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"

	"ergon/store"
)

// GET /queue?environment=
func listQueue(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		env := c.QueryParam("environment")
		items, err := s.ListQueue(env)
		if err != nil {
			return internalError(c, "failed to list queue", err)
		}
		if items == nil {
			items = []store.QueueItem{}
		}
		return c.JSON(http.StatusOK, items)
	}
}

// DELETE /queue/:id
func deleteQueueItem(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		idStr := c.Param("id")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid queue ID"})
		}

		recordAction(s, c, "queue.delete", idStr, "")

		deleted, err := s.DeleteQueueItem(id)
		if err != nil {
			return internalError(c, "failed to delete queue item", err)
		}
		if !deleted {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "queue item not found"})
		}
		slog.Info("queue item deleted", "queue_id", id)
		return c.JSON(http.StatusOK, map[string]any{"status": "deleted", "queue_id": id})
	}
}

// DELETE /queue?environment=
func clearQueue(s *store.Store) echo.HandlerFunc {
	return func(c echo.Context) error {
		env := c.QueryParam("environment")
		recordAction(s, c, "queue.clear", "", env)

		count, err := s.ClearQueue(env)
		if err != nil {
			return internalError(c, "failed to clear queue", err)
		}
		slog.Info("queue cleared", "environment", env, "count", count)
		return c.JSON(http.StatusOK, map[string]any{"status": "cleared", "count": count})
	}
}
