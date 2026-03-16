# Ergon

## Rules

- Do not use deprecated Docker SDK methods. Always check for newer alternatives (e.g. use `ImageInspect` not `ImageInspectWithRaw`).
- Database schema changes must be done via Goose migrations in `store/migrations/`. Never modify the schema inline. Create a new sequential migration file (e.g. `00004_description.sql`) with `-- +goose Up` and `-- +goose Down` blocks.
- Use `log/slog` (stdlib) for all logging. Never use `fmt.Printf`/`fmt.Println`/`fmt.Fprintf` for operational output. Use `slog.Info`, `slog.Warn`, `slog.Error` with structured key-value pairs.
- Do not add Echo's `middleware.Logger()`. API request logging is intentionally disabled — only log errors from request handling (not 4xx client errors like 404 or bad auth).
- Never return raw error messages from internal systems (Docker SDK, database, etc.) to API clients. Log the real error server-side with `slog.Error` and return a generic message. This applies to all status codes (4xx and 5xx), not just 500s.
- Every mutating API handler (create, update, delete, pull, revert, etc.) must include a `slog.Info` call on the success path with relevant structured fields (e.g. image, environment, container_id). No silent operations.
- When implementing new functionality, add corresponding tests in `*_test.go` files. Store and API handler logic should have unit tests. Docker-dependent code that requires a live daemon is exempt, but any pure logic (validation, resource calculations, query results) should be tested.
- When an API endpoint is added, removed, or updated, the CLI in `cli/` must be updated to match. This means adding/removing/updating the typed client method in `cli/client.go`, the corresponding command file (`cli/cmd_*.go`), and tests in `cli/client_test.go`.
- CLI commands must use positional arguments for the primary subject of the command (e.g. `images pull alpine:latest`, not `images pull --image alpine:latest`). Flags are for optional modifiers and configuration (e.g. `--environment`, `--memory`, `--interval`). Think: "verb noun" not "verb --noun".
- CLI errors must show the server's error message, never raw HTTP status codes. The client already parses `{"error": "..."}` responses — if that fails, show a generic message like "request failed", not "HTTP 409: ...".
- CLI output must be human-readable plain text — tables for lists, key-value pairs for single resources, short confirmation messages for mutations. Never dump raw JSON. Use the helpers in `cli/format.go` (`printTable`, `printKV`, `printOK`).
- When adding or changing API endpoints, CLI commands, config variables, or architecture (new packages), update `README.md` to match. Keep the API examples, configuration table, CLI usage, and architecture tree in sync with the code.
- When API endpoints are added, removed, or changed (new paths, changed request/response bodies, new query params, different status codes), update `openapi.yaml` to match. Keep schemas, paths, and response codes in sync with the handler code.
- Commit messages must be a single summary line only — no description body, no `Co-Authored-By` lines.
- All timestamps must be in UTC. Use `time.Now().UTC()` everywhere — never store, return, or compare times in local timezone. API responses use RFC3339 format. SQLite stores `DATETIME` columns in UTC.
- Never leak goroutines. Every goroutine must have a cancellation path (context, channel, or shutdown signal). Never pass `context.Background()` to a long-lived blocking call — derive from a cancellable parent so shutdown or cleanup can unblock it. Background loops must select on `ctx.Done()`.
- When bumping the version, update it in both `main.go` (server) and `cli/main.go` (CLI) — they must always match. Also update the `info.version` field in `openapi.yaml` to match. Add the changes since the last version bump to `CHANGELOG.md`.

## Building & Testing

The server and CLI are **separate Go modules** with independent `go.mod` files:

- **Server** (root): `go build ./...` and `go test ./...` from the repo root.
- **CLI** (`cli/`): `cd cli && go build ./...` and `cd cli && go test ./...` — this is a standalone module and is **not** included in root `go build ./...` or `go test ./...`.

Always build and test both modules when making cross-cutting changes. Running only `go test ./...` from the root will miss CLI compilation errors.
