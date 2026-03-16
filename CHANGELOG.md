# Changelog

## v1.5.0

- Remove environment scoping for images (images are now global)
- Add cron job scheduling for containers
- Improve command serialization for container runs and queued jobs
- Fix CLI cron commands and container watcher reliability
- Improve goroutine lifecycle management with proper cancellation
- Remove mutation of cores-used tracking from container operations
- Add dead letter queue for failed queue entries with CLI support

## v1.4.0

- Add --force flag to container run (skip resource checks, let Docker handle limits)
- Refactor Run into smaller functions (validateRequest, checkResources, acquireResources, createContainer)

## v1.3.0

- Add container run queue with FIFO scheduling

## v1.2.0

- Add healthz endpoint
- Switch to modernc sqlite (CGO-free)
- Change polling interval to 5s
- Add Go build cache to Docker image

## v1.1.0

- Improve shared CPU management
- Unify memory pool and fix shared CPU semantics

## v1.0.0

Initial release.

- Container lifecycle management (create, delete, revert)
- Image pulling with registry authentication
- Image polling for updates
- Environment-scoped containers with resource limits
- Shared and dedicated CPU core allocation
- Named containers with deduplication
- Container stdout/stderr log streaming
- Actions audit log with cursor pagination
- Goose-based database migrations
- Automatic container reconciliation on restart
- Structured logging with slog
- CLI with human-readable output
- Secret importing via CLI
- OpenAPI schema
- Constant-time API token validation
- Sanitized error responses
- DB file created with 0600 permissions
- Per-IP rate limiting and auth failure blocking
- Environment name regex validation
- TLS support with HTTPS-first CLI host normalization
- ARM Docker image support
- Cached Docker builds
