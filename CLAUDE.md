# Launcher

## Rules

- Do not use deprecated Docker SDK methods. Always check for newer alternatives (e.g. use `ImageInspect` not `ImageInspectWithRaw`).
- Database schema changes must be done via Goose migrations in `store/migrations/`. Never modify the schema inline. Create a new sequential migration file (e.g. `00004_description.sql`) with `-- +goose Up` and `-- +goose Down` blocks.
- Use `log/slog` (stdlib) for all logging. Never use `fmt.Printf`/`fmt.Println`/`fmt.Fprintf` for operational output. Use `slog.Info`, `slog.Warn`, `slog.Error` with structured key-value pairs.
- Do not add Echo's `middleware.Logger()`. API request logging is intentionally disabled — only log errors from request handling (not 4xx client errors like 404 or bad auth).
