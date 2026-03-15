# Launcher

Lightweight Docker container orchestrator that runs as a Docker container itself. Exposes an authenticated API to launch containers with resource limits (CPU, RAM), timeouts, and execution logging.

## Quick Start

```bash
# Start with docker compose (generates a random API token on first run)
docker compose up -d

# Check logs for the generated token
docker compose logs launcher | grep "generated token"

# Or set your own token
LAUNCHER_API_TOKEN=mysecrettoken docker compose up -d
```

## API

All endpoints require `Authorization: Bearer <token>`.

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

## Configuration

All configuration is via environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `LAUNCHER_API_TOKEN` | *(auto-generated)* | Bearer token for API auth |
| `LAUNCHER_PORT` | `8080` | HTTP listen port |
| `LAUNCHER_TOTAL_CPUS` | *(detected)* | Override available CPU cores |
| `LAUNCHER_TOTAL_MEM_MB` | *(detected)* | Override available memory (MB) |
| `LAUNCHER_DEDICATED_CPUS` | `LAUNCHER_TOTAL_CPUS` | Cores for dedicated pool (exclusive per container) |
| `LAUNCHER_SHARED_CPUS` | `0` | Cores for shared pool (overcommit allowed) |
| `LAUNCHER_DEDICATED_MEM_MB` | `LAUNCHER_TOTAL_MEM_MB` | MB for dedicated pool |
| `LAUNCHER_SHARED_MEM_MB` | `0` | MB for shared pool |
| `LAUNCHER_MAX_CONTAINERS` | `0` (unlimited) | Max concurrent containers |
| `LAUNCHER_LOG_OUTPUT_MAX_LINES` | `500` | Max lines captured per stream (stdout/stderr) |
| `LAUNCHER_LOG_OUTPUT_MAX_BYTES` | `512000` | Max bytes captured per stream (stdout/stderr) |
| `LAUNCHER_ENCRYPTION_KEY` | *(ephemeral)* | Hex-encoded 32-byte key for secret encryption (see below) |
| `LAUNCHER_DB_PATH` | `/data/launcher.db` | SQLite database path |
| `LAUNCHER_TLS_CERT` | *(none)* | Path to TLS certificate file (enables HTTPS) |
| `LAUNCHER_TLS_KEY` | *(none)* | Path to TLS private key file (must be set with TLS_CERT) |

### Encryption Key

Launcher encrypts all secrets (stored via `launcher secrets set`) at rest using AES-256-GCM. This requires a 32-byte key provided as 64 hex characters via the `LAUNCHER_ENCRYPTION_KEY` environment variable.

**If you do not set `LAUNCHER_ENCRYPTION_KEY`, Launcher generates a random ephemeral key on every start. This means all stored secrets become unreadable after a restart.** You must set a persistent key for any non-throwaway deployment.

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
LAUNCHER_ENCRYPTION_KEY=your64hexchars

# Or inline
LAUNCHER_ENCRYPTION_KEY=$(openssl rand -hex 32) docker compose up -d
```

Store this key securely. If you lose it, existing secrets cannot be decrypted.

### Resource Pools

Resources are split between two pools: **dedicated** and **shared**.

- **Dedicated pool**: CPUs and memory are exclusively reserved per container. A container requesting 2 CPUs gets 2 cores that no other container can use.
- **Shared pool**: Memory is strictly accounted for, but CPUs can be overcommitted. You can run 10 one-core containers on a 4-core shared pool — each gets its CPU limit enforced by Docker, but they share the cores.

By default, all resources go to dedicated and the shared pool is disabled. Set one pool's values to `0` to disable it entirely. Both pools cannot be `0`. The sum of dedicated + shared must not exceed the total.

Example — 50/50 split on an 8-core, 16GB machine:
```
LAUNCHER_DEDICATED_CPUS=4  LAUNCHER_SHARED_CPUS=4
LAUNCHER_DEDICATED_MEM_MB=8192  LAUNCHER_SHARED_MEM_MB=8192
```

When launching a container, specify `"pool": "shared"` in the request body to use the shared pool. Default is `"dedicated"`.

## CLI

### Install

```bash
go install ./cli
```

This installs the `launcher` binary to your `$GOBIN` (usually `~/go/bin`).

### Configure

Store your connection settings so you don't need to pass them every time:

```bash
launcher auth set --host http://localhost:8080 --token $TOKEN
launcher auth show
```

You can also use environment variables (`LAUNCHER_HOST`, `LAUNCHER_API_TOKEN`) or flags (`--host`, `--token`) per-command.

### Usage

```bash
# Server status
launcher status

# Run a container
launcher containers run alpine:latest --memory 256 --cpus 1 -- echo hello

# List running containers
launcher containers list

# Remove a container
launcher containers rm <container-id>

# Pull an image
launcher images pull alpine:latest

# List image tags
launcher images tags alpine

# Manage environments
launcher environments list
launcher environments create staging
launcher environments rm staging

# Manage secrets within an environment
launcher secrets list staging
launcher secrets set staging DB_HOST db.internal
launcher secrets import staging secrets.env

# Manage private registries
launcher registries list
launcher registries add ghcr.io --username user --password token
launcher registries rm ghcr.io

# Set up image polling
launcher images polls list
launcher images polls create myapp:latest --interval 300

# View logs
launcher logs --limit 20
launcher actions --limit 10
```

## Architecture

```
launcher/
├── main.go           # Entrypoint, graceful shutdown
├── config/           # Env-based config, CPU/RAM detection
├── store/            # SQLite persistence via Goose migrations
├── docker/           # Docker client, resource gating, container lifecycle
├── api/              # Echo HTTP server, Bearer auth, all endpoints
├── cli/              # CLI client (launcher binary)
├── secrets/          # AES-256-GCM encryption engine
├── Dockerfile        # Multi-stage alpine build
└── docker-compose.yml
```

- Containers are labelled `managed-by=launcher` so only launcher-created containers appear in listings
- Containers use `AutoRemove: true` — Docker cleans them up after exit
- A background goroutine per container watches for completion, enforces timeouts, records logs, and releases resources
- `restart: always` in compose ensures the launcher recovers from crashes
- SQLite WAL mode ensures the database survives unclean shutdowns

## Development

```bash
# Run tests
go test ./...

# Build
go build -o launcher .

# Run locally (requires Docker)
LAUNCHER_DB_PATH=./launcher.db ./launcher
```
