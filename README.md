# Launcher

Lightweight Docker container orchestrator that runs as a Docker container itself. Exposes an authenticated API to launch containers with resource limits (CPU, RAM), timeouts, and execution logging.

## Quick Start

```bash
# Start with docker compose (generates a random API token on first run)
docker compose up -d

# Check logs for the generated token
docker compose logs launcher | grep "generated token"

# Or set your own token
API_TOKEN=mysecrettoken docker compose up -d
```

## API

All endpoints require `Authorization: Bearer <token>`.

### Launch a container

```bash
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
```

### List running containers

```bash
curl http://localhost:8080/containers -H "Authorization: Bearer $TOKEN"
```

### Pull an image

```bash
curl -X POST http://localhost:8080/images/pull \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"image": "alpine:latest"}'
```

### List local image tags

```bash
curl "http://localhost:8080/images/tags?image=alpine" -H "Authorization: Bearer $TOKEN"
```

### Resource status

```bash
curl http://localhost:8080/status -H "Authorization: Bearer $TOKEN"
```

### Execution logs

```bash
curl "http://localhost:8080/logs?limit=20" -H "Authorization: Bearer $TOKEN"
```

## Configuration

All configuration is via environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `API_TOKEN` | *(auto-generated)* | Bearer token for API auth |
| `PORT` | `8080` | HTTP listen port |
| `TOTAL_CPUS` | *(detected)* | Override available CPU cores |
| `TOTAL_MEM_MB` | *(detected)* | Override available memory (MB) |
| `MAX_CONTAINERS` | `0` (unlimited) | Max concurrent containers |
| `SHARED_CORES` | `false` | Allow CPU overcommit (shared core mode) |
| `DB_PATH` | `/data/launcher.db` | SQLite database path |

### Shared Core Mode

When `SHARED_CORES=true`, CPU allocation is not tracked globally — each container still gets its requested CPU limit enforced by Docker, but you can launch e.g. 10 one-core containers on a 4-core machine. Memory is always strictly accounted for regardless.

## Architecture

```
launcher/
├── main.go           # Entrypoint, graceful shutdown
├── config/           # Env-based config, CPU/RAM detection
├── store/            # SQLite logging (image, command, duration, exit code)
├── docker/           # Docker client, resource gating, container lifecycle
├── api/              # Echo HTTP server, Bearer auth, all endpoints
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
DB_PATH=./launcher.db ./launcher
```
