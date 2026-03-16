# Ergon

Ergon (ἔργον — "work") is a lightweight, task-based container orchestrator for small ephemeral workloads. It runs as a Docker container itself and exposes an authenticated API to dispatch short-lived worker containers with resource limits (CPU, RAM), timeouts, and execution logging. Think of it as a minimal job runner: submit a task, Ergon spins up an isolated container, captures its output, and cleans up when it's done.

## Quick Start

```bash
# Start with docker compose (generates a random API token on every run)
docker compose up -d

# Check logs for the generated token
docker compose logs ergon | grep "generated token"

# Or set your own token
ERGON_API_TOKEN=mysecrettoken docker compose up -d
```

## API

All endpoints require `Authorization: Bearer <token>` unless noted otherwise.

### Health Check (unauthenticated)

```bash
# Simple liveness probe — no auth required
curl http://localhost:8080/healthz
```

### Containers

```bash
# Launch a container
curl -X POST http://localhost:8080/containers/run \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "image": "alpine:latest",
    "command": ["echo", "hello"],
    "timeout_sec": 60,
    "memory_mb": 256,
    "cpus": 1
  }'

# List running containers
curl http://localhost:8080/containers -H "Authorization: Bearer $TOKEN"

# Remove a container
curl -X DELETE http://localhost:8080/containers/<id> -H "Authorization: Bearer $TOKEN"

# Remove all containers
curl -X DELETE http://localhost:8080/containers -H "Authorization: Bearer $TOKEN"
```

### Queue

When resources are insufficient, containers can be queued to run automatically when capacity becomes available. The queue is strictly first-come-first-served (FIFO) across both dedicated and shared pools.

```bash
# Queue a container (returns immediately with a queue ID)
curl -X POST http://localhost:8080/containers/run \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "image": "alpine:latest",
    "command": ["echo", "hello"],
    "memory_mb": 256,
    "cpus": 1,
    "queue": true
  }'

# List queued items
curl http://localhost:8080/queue -H "Authorization: Bearer $TOKEN"

# Remove a specific queued item
curl -X DELETE http://localhost:8080/queue/<id> -H "Authorization: Bearer $TOKEN"

# Clear the entire queue
curl -X DELETE http://localhost:8080/queue -H "Authorization: Bearer $TOKEN"
```

### Crons

Cron jobs run containers on a schedule. They use either standard cron expressions or a minute interval. When resources are insufficient at trigger time, the container is automatically queued.

```bash
# Create a cron with a cron expression
curl -X POST http://localhost:8080/crons \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "hourly-cleanup",
    "schedule": "0 * * * *",
    "image": "alpine:latest",
    "command": ["sh", "-c", "echo cleanup"],
    "memory_mb": 256,
    "cpus": 1
  }'

# Create a cron with an interval (in seconds)
curl -X POST http://localhost:8080/crons \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "every-5min",
    "interval": "5m",
    "image": "alpine:latest",
    "command": ["echo", "tick"],
    "memory_mb": 128,
    "cpus": 1
  }'

# List crons (sorted by next run time)
curl http://localhost:8080/crons -H "Authorization: Bearer $TOKEN"

# Set next run time (timestamp or duration)
curl -X PUT http://localhost:8080/crons/hourly-cleanup/next \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"time": "14-30"}'

# Delete a cron
curl -X DELETE http://localhost:8080/crons/hourly-cleanup -H "Authorization: Bearer $TOKEN"
```

### Images

```bash
# List images
curl http://localhost:8080/images -H "Authorization: Bearer $TOKEN"

# Pull an image
curl -X POST http://localhost:8080/images/pull \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"image": "alpine:latest"}'

# Revert to previous image version
curl -X POST http://localhost:8080/images/revert \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"image": "alpine:latest"}'

# List local tags
curl "http://localhost:8080/images/tags?image=alpine" -H "Authorization: Bearer $TOKEN"
```

### Image Polls

```bash
# Create a poll
curl -X POST http://localhost:8080/images/polls \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"image": "myapp:latest", "interval_seconds": 300}'

# List polls
curl http://localhost:8080/images/polls -H "Authorization: Bearer $TOKEN"

# Update poll interval
curl -X PUT http://localhost:8080/images/polls \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"image": "myapp:latest", "interval_seconds": 600}'

# Delete a poll
curl -X DELETE http://localhost:8080/images/polls \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"image": "myapp:latest"}'
```

### Registries

```bash
# Add/update registry credentials
curl -X PUT http://localhost:8080/registries \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"host": "ghcr.io", "username": "user", "password": "token"}'

# List configured registries
curl http://localhost:8080/registries -H "Authorization: Bearer $TOKEN"

# Remove registry credentials
curl -X DELETE http://localhost:8080/registries \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"host": "ghcr.io"}'
```

### Environments & Secrets

```bash
# Create an environment
curl -X POST http://localhost:8080/environments \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "staging"}'

# List environments
curl http://localhost:8080/environments -H "Authorization: Bearer $TOKEN"

# Delete an environment
curl -X DELETE http://localhost:8080/environments/staging -H "Authorization: Bearer $TOKEN"

# Set a secret
curl -X PUT http://localhost:8080/environments/staging/secrets \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"key": "DB_HOST", "value": "db.internal"}'

# List secret keys
curl http://localhost:8080/environments/staging/secrets -H "Authorization: Bearer $TOKEN"

# Delete a secret
curl -X DELETE http://localhost:8080/environments/staging/secrets \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"key": "DB_HOST"}'
```

### Status & Logs

```bash
# Resource status
curl http://localhost:8080/status -H "Authorization: Bearer $TOKEN"

# Execution logs
curl "http://localhost:8080/logs?limit=20" -H "Authorization: Bearer $TOKEN"

# Container output (stdout/stderr)
curl http://localhost:8080/logs/<id>/output -H "Authorization: Bearer $TOKEN"

# Action audit log
curl "http://localhost:8080/actions?limit=10" -H "Authorization: Bearer $TOKEN"
```

## Timestamps

All timestamps in the API, logs, and database are in **UTC** (RFC3339 format). The `/healthz` and `/status` endpoints include a `time` field with the current server time in UTC.

## Configuration

All configuration is via environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `ERGON_API_TOKEN` | *(auto-generated)* | Bearer token for API auth |
| `ERGON_PORT` | `8080` | HTTP listen port |
| `ERGON_TOTAL_CPUS` | *(detected)* | Override available CPU cores |
| `ERGON_TOTAL_MEM_MB` | *(detected)* | Override available memory (MB) |
| `ERGON_DEDICATED_CPUS` | `ERGON_TOTAL_CPUS` | Physical cores for dedicated pool (exclusive per container) |
| `ERGON_SHARED_CPUS` | `0` | Physical cores for shared pool (logical cap = this * cores per core) |
| `ERGON_SHARED_CORES_PER_CORE` | `4` | How many shared CPUs fit on one physical core |
| `ERGON_MAX_MEM_PER_CONTAINER_MB` | `0` (unlimited) | Per-container memory cap (MB) |
| `ERGON_MAX_CONTAINERS` | `0` (unlimited) | Max concurrent containers |
| `ERGON_LOG_OUTPUT_MAX_LINES` | `500` | Max lines captured per stream (stdout/stderr) |
| `ERGON_LOG_OUTPUT_MAX_BYTES` | `512000` | Max bytes captured per stream (stdout/stderr) |
| `ERGON_ENCRYPTION_KEY` | *(ephemeral)* | Hex-encoded 32-byte key for secret encryption (see below) |
| `ERGON_DB_PATH` | `/data/ergon.db` | SQLite database path |
| `ERGON_TLS_CERT` | *(none)* | Path to TLS certificate file (enables HTTPS) |
| `ERGON_TLS_KEY` | *(none)* | Path to TLS private key file (must be set with TLS_CERT) |

### Encryption Key

Ergon encrypts all secrets (stored via `ergon secrets set`) at rest using AES-256-GCM. This requires a 32-byte key provided as 64 hex characters via the `ERGON_ENCRYPTION_KEY` environment variable.

**If you do not set `ERGON_ENCRYPTION_KEY`, Ergon generates a random ephemeral key on every start. This means all stored secrets become unreadable after a restart.** You must set a persistent key for any non-throwaway deployment.

Generate a key:

```bash
# Using openssl
openssl rand -hex 32

# Using python
python3 -c "import secrets; print(secrets.token_hex(32))"
```

Then set it:

```bash
# In .env or docker-compose.yml environment section
ERGON_ENCRYPTION_KEY=your64hexchars

# Or inline
ERGON_ENCRYPTION_KEY=$(openssl rand -hex 32) docker compose up -d
```

Store this key securely. If you lose it, existing secrets cannot be decrypted.

### Resource Pools

Resources are split between two pools: **dedicated** and **shared**. Both pools draw from the same physical cores, and `dedicated + shared` may exceed `total_cpus`.

- **Dedicated pool**: CPUs are exclusively reserved per container. A container requesting 2 CPUs gets 2 physical cores that no other container can use.
- **Shared pool**: Multiple shared CPUs are packed onto a single physical core. `ERGON_SHARED_CORES_PER_CORE` controls how many shared CPUs fit on one physical core (default: 4).
- **Memory**: Tracked as a single pool against `ERGON_TOTAL_MEM_MB`. Optionally cap per-container memory with `ERGON_MAX_MEM_PER_CONTAINER_MB`.

The physical core constraint is: `dedicated_allocated + ceil(shared_allocated / cores_per_core) <= total_cpus`. If a dedicated core is in use, it cannot be used for shared tasks, and vice versa. `dedicated + shared` may exceed `total_cpus`.

By default, all resources go to dedicated and the shared pool is disabled. Set one pool's values to `0` to disable it entirely. Both CPU pools cannot be `0`.

Example — overlapping pools on an 8-core machine:
```
ERGON_TOTAL_CPUS=8  ERGON_DEDICATED_CPUS=6  ERGON_SHARED_CPUS=4  ERGON_SHARED_CORES_PER_CORE=4
```
Here 4 shared physical cores at 4-per-core = 16 logical shared CPUs. Pools overlap (6+4 > 8), but the physical constraint holds: `dedicated_allocated + ceil(shared_allocated / 4) <= 8`. You can use all 6 dedicated (if no shared), or all 16 shared CPUs using 4 physical cores (if no dedicated), or a mix.

When launching a container, specify `"pool": "shared"` in the request body to use the shared pool. Default is `"dedicated"`.

## CLI

### Install

```bash
go install ./cli
```

This installs the `ergon` binary to your `$GOBIN` (usually `~/go/bin`).

### Configure

Store your connection settings so you don't need to pass them every time:

```bash
ergon auth set --host http://localhost:8080 --token $TOKEN
ergon auth show
```

You can also use environment variables (`ERGON_HOST`, `ERGON_API_TOKEN`) or flags (`--host`, `--token`) per-command.

### Usage

```bash
# Health check (no auth needed)
ergon healthz

# Server status
ergon status

# Run a container
ergon containers run alpine:latest --memory 256 --cpus 1 -- echo hello

# List running containers
ergon containers list

# Remove a container
ergon containers rm <container-id>

# Force-run a container, ignoring all resource limits
ergon containers run alpine:latest --memory 256 --cpus 1 --force -- echo hello

# Queue a container to run when resources are available
ergon containers run alpine:latest --memory 256 --cpus 1 --queue -- echo hello

# Cron jobs
ergon crons add my-job alpine:latest --interval 5m --memory 256 --cpus 1 -- echo hello
ergon crons add hourly-job alpine:latest --schedule "0 * * * *" --memory 128 --cpus 1
ergon crons add forced-job alpine:latest --interval 10m --memory 512 --cpus 2 --force
ergon crons list
ergon crons set-next my-job 14-30           # next 14:30 UTC
ergon crons set-next my-job 5m              # 5 minutes from now
ergon crons set-next my-job 2026-04-01-09-00  # exact timestamp
ergon crons rm my-job

# List queued items
ergon queue list

# Remove a queued item
ergon queue rm <queue-id>

# Clear the queue
ergon queue clear

# Pull an image
ergon images pull alpine:latest

# List image tags
ergon images tags alpine

# Manage environments
ergon environments list
ergon environments create staging
ergon environments rm staging

# Manage secrets within an environment
ergon secrets list staging
ergon secrets set staging DB_HOST db.internal
ergon secrets import staging secrets.env

# Manage private registries
ergon registries list
ergon registries add ghcr.io --username user --password token
ergon registries rm ghcr.io

# Set up image polling
ergon images polls list
ergon images polls create myapp:latest --interval 300

# View logs
ergon logs --limit 20
ergon actions --limit 10
```

## Architecture

```
ergon/
├── main.go           # Entrypoint, graceful shutdown
├── config/           # Env-based config, CPU/RAM detection
├── store/            # SQLite persistence via Goose migrations
├── docker/           # Docker client, resource gating, container lifecycle
├── api/              # Echo HTTP server, Bearer auth, all endpoints
├── cli/              # CLI client (ergon binary)
├── secrets/          # AES-256-GCM encryption engine
├── timeutil/         # Time parsing (implied-next timestamps, duration strings)
├── Dockerfile        # Multi-stage alpine build
└── docker-compose.yml
```

- Containers are labelled `managed-by=ergon` so only ergon-created containers appear in listings
- Containers are removed by the watcher goroutine after capturing output
- A background goroutine per container watches for completion, enforces timeouts, records logs, and releases resources
- `restart: always` in compose ensures the ergon recovers from crashes
- SQLite WAL mode ensures the database survives unclean shutdowns

## Development

```bash
# Run tests
go test ./...

# Build
go build -o ergon .

# Run locally (requires Docker)
ERGON_DB_PATH=./ergon.db ./ergon
```
