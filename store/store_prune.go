package store

import (
	"context"
	"log/slog"
	"time"
)

// ---------------------------------------------------------------------------
// Pruning
// ---------------------------------------------------------------------------

// PruneOlderThan deletes logs older than the given duration.
func (s *Store) PruneOlderThan(d time.Duration) (int64, error) {
	cutoff := time.Now().UTC().Add(-d)
	res, err := s.db.Exec(`DELETE FROM container_logs WHERE started_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	s.db.Exec(`DELETE FROM actions WHERE created_at < ?`, cutoff)
	return res.RowsAffected()
}

// StartPruneLoop runs a background goroutine that prunes logs older than maxAge
// every interval. Cancel the context to stop it.
func (s *Store) StartPruneLoop(ctx context.Context, interval, maxAge time.Duration) {
	if n, err := s.PruneOlderThan(maxAge); err != nil {
		slog.Error("prune failed", "error", err)
	} else if n > 0 {
		slog.Info("pruned old log entries", "count", n)
	}

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if n, err := s.PruneOlderThan(maxAge); err != nil {
					slog.Error("prune failed", "error", err)
				} else if n > 0 {
					slog.Info("pruned old log entries", "count", n)
				}
			}
		}
	}()
}
