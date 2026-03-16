package api

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"ergon/config"
	"ergon/docker"
	"ergon/secrets"
	"ergon/store"
)

// recordAction is a helper that inserts an action and returns its ID.
func recordAction(s *store.Store, c echo.Context, action, detail, environment string) int64 {
	id, err := s.InsertAction(action, detail, c.RealIP(), environment)
	if err != nil {
		slog.Error("failed to record action", "action", action, "error", err)
	}
	return id
}

// internalError logs the real error and returns a generic message to the client.
func internalError(c echo.Context, msg string, err error) error {
	slog.Error(msg, "error", err, "path", c.Path(), "ip", c.RealIP())
	return c.JSON(http.StatusInternalServerError, map[string]string{"error": msg})
}

func New(ctx context.Context, cfg *config.Config, mgr *docker.Manager, s *store.Store, sec *secrets.Engine) *echo.Echo {
	e := echo.New()
	e.HideBanner = true

	e.Use(middleware.Recover())

	// Global rate limit: 1000 req/s per IP with burst of 1000.
	e.Use(middleware.RateLimiter(middleware.NewRateLimiterMemoryStoreWithConfig(
		middleware.RateLimiterMemoryStoreConfig{Rate: 1000, Burst: 1000, ExpiresIn: 5 * time.Minute},
	)))

	// Auth failure tracker: block IP after 5 failures within 1 minute for 5 minutes.
	tracker := newAuthTracker(ctx, 5, 1*time.Minute, 5*time.Minute)
	e.Use(authBlockMiddleware(tracker))

	// Auth: bearer token
	// Unauthenticated health check
	e.GET("/healthz", healthz())

	api := e.Group("", tokenAuth(cfg.APIToken, tracker))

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

	// Queue
	api.GET("/queue", listQueue(s))
	api.DELETE("/queue/:id", deleteQueueItem(s))
	api.DELETE("/queue", clearQueue(s))

	// Dead-letter queue
	api.GET("/dead-letters", listDeadLetters(s))
	api.DELETE("/dead-letters/:id", deleteDeadLetter(s))
	api.DELETE("/dead-letters", clearDeadLetters(s))

	// Crons
	api.POST("/crons", createCron(s))
	api.GET("/crons", listCrons(s))
	api.DELETE("/crons/:name", deleteCron(s))
	api.PUT("/crons/:name/next", setCronNext(s))

	// Status
	api.GET("/status", status(mgr))

	// Logs
	api.GET("/logs", logs(s))
	api.GET("/logs/:id/output", logOutput(s))

	// Actions
	api.GET("/actions", actions(s))

	return e
}

// tokenAuth validates the Authorization: Bearer <token> header.
// Failed attempts are recorded in the tracker for IP-based blocking.
func tokenAuth(token string, tracker *authTracker) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			auth := c.Request().Header.Get("Authorization")
			if auth == "" || len(auth) < 8 || auth[:7] != "Bearer " {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "missing or invalid Authorization header"})
			}
			if subtle.ConstantTimeCompare([]byte(auth[7:]), []byte(token)) == 0 {
				tracker.recordFailure(c.RealIP())
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "invalid token"})
			}
			return next(c)
		}
	}
}
