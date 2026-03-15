# Launcher

## Rules

- Do not use deprecated Docker SDK methods. Always check for newer alternatives (e.g. use `ImageInspect` not `ImageInspectWithRaw`).
- Database schema changes must be done via Goose migrations in `store/migrations/`. Never modify the schema inline. Create a new sequential migration file (e.g. `00004_description.sql`) with `-- +goose Up` and `-- +goose Down` blocks.
- Use `log/slog` (stdlib) for all logging. Never use `fmt.Printf`/`fmt.Println`/`fmt.Fprintf` for operational output. Use `slog.Info`, `slog.Warn`, `slog.Error` with structured key-value pairs.
- Do not add Echo's `middleware.Logger()`. API request logging is intentionally disabled — only log errors from request handling (not 4xx client errors like 404 or bad auth).
- When implementing new functionality, add corresponding tests in `*_test.go` files. Store and API handler logic should have unit tests. Docker-dependent code that requires a live daemon is exempt, but any pure logic (validation, resource calculations, query results) should be tested.
- When an API endpoint is added, removed, or updated, the CLI in `cli/` must be updated to match. This means adding/removing/updating the typed client method in `cli/client.go`, the corresponding command file (`cli/cmd_*.go`), and tests in `cli/client_test.go`.
