# Load-Balancing Reverse Proxy in Go

A concurrent HTTP reverse proxy that spreads requests over several backends, takes failed ones out of rotation, and lets you add or remove backends while it runs. It uses only the Go standard library.

## Features

- **Two load-balancing strategies:** round-robin and least-connections, behind one interface
- **Failover:** if a backend refuses the connection, it is taken out and the same request goes to another one
- **Health checks:** all backends are checked in parallel every 30 seconds, and return once they respond again
- **Admin API** on a separate local port: status, add and remove backends without a restart
- **Timeouts and cancellation** through `context`
- **Graceful shutdown** on Ctrl+C or SIGTERM
- **Tested with the race detector**, including requests during health and pool changes

## How it works

```
client -> :8080 proxy -> load balancer -> healthy backend
                              |
admin  -> :8081 API ----> server pool <---- health checker (every 30 s)
```

| Situation | What happens |
|---|---|
| Backend refuses the connection | Marked down, request retried on another backend |
| Connection breaks after it was accepted | 502, **no retry**: the backend may have acted on the request already |
| No answer within 5 seconds | 504 |
| No healthy backend left | 503 |

## Run it

You need Go 1.25.5 or later. Start each command in its own terminal:

```bash
go run ./cmd/testbackend 9001
go run ./cmd/testbackend 9002
go run .                        # proxy on :8080, admin API on localhost:8081
```

Then try it:

```bash
curl http://localhost:8080/        # run it twice: the backends alternate
curl http://localhost:8081/status
```

Stop one backend and send more requests: all of them still succeed.

## Test it

```bash
go test -race ./...
go test -bench . ./internal/proxy
```

## Configuration

Edit `config.json`:

```json
{
  "strategy": "round-robin",
  "backends": ["http://localhost:9001", "http://localhost:9002"]
}
```

`strategy` is `round-robin` or `least-conn`.

## Admin API

```bash
curl http://localhost:8081/status
curl -X POST http://localhost:8081/backends -d '{"url": "http://localhost:9003"}'
curl -X DELETE "http://localhost:8081/backends?url=http://localhost:9003"
```

## Code layout

| Path | Role |
|---|---|
| `main.go` | Configuration, both servers, shutdown |
| `internal/proxy` | Forwards requests, retries, maps errors to status codes |
| `internal/balancer` | Load-balancing strategies |
| `internal/pool` | Backends and their state |
| `internal/health` | Periodic health checks |
| `internal/admin` | Admin API |
| `cmd/testbackend` | Small server for trying the proxy |

## Design notes

- **State is atomic.** Handlers, the health checker and the admin API touch the same backends at the same time, so their status and counters can only be reached through atomic operations.
- **Round-robin counts over healthy backends only.** Skipping dead ones while counting would give the whole share of a dead backend to its neighbour.
- **A request counts as open until its body is sent**, not just until the headers arrive. Otherwise least-connections would not see slow downloads.

## Known limits

- The admin API has no authentication, so it listens on localhost only.
- No TLS, caching or weighted backends.
- The 5-second timeout covers the whole response, so it does not suit long downloads or streams.
