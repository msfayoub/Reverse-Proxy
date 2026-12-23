# Load-Balancing Reverse Proxy in Go

A concurrent HTTP reverse proxy that spreads requests over several backends, takes failed ones out of rotation, and lets you add or remove backends while it runs. It uses only the Go standard library.

## Features

- **Two load-balancing strategies:** round-robin and least-connections, behind one interface
- **Health checks:** every backend is checked every 30 seconds; a refused connection takes it out immediately
- **Admin API** on a separate port: status, add and remove backends without a restart
- **Timeouts and cancellation** through `context`, with 502, 503 and 504 responses for the different failures
- **Graceful shutdown** on Ctrl+C or SIGTERM

## How it works

```
client -> :8080 proxy -> load balancer -> healthy backend
                              |
admin  -> :8081 API ----> server pool <---- health checker (every 30 s)
```

| Situation | Response |
|---|---|
| Backend refuses the connection | 502, and the backend is marked down |
| Backend takes longer than 5 seconds | 504 |
| No healthy backend | 503 |

## Run it

You need Go 1.25.5 or later. Start each command in its own terminal, from the `ReverseProxy` folder:

```bash
go run Backends/backend1.go   # test backend on :9001
go run Backends/backend2.go   # test backend on :9002
go run main.go                # proxy on :8080, admin API on :8081
```

On Windows, `start-all.bat` starts all three. Then try it:

```bash
curl http://localhost:8080/        # run it twice: the backends alternate
curl http://localhost:8081/status
```

Stop one backend and send more requests: after one failed request, all traffic goes to the other one. [TESTING.md](ReverseProxy/TESTING.md) has more scenarios.

## Configuration

Edit `ReverseProxy/config.json`:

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
curl -X POST http://localhost:8081/Backends -d '{"url": "http://localhost:9003"}'
curl -X DELETE "http://localhost:8081/Backends?url=http://localhost:9003"
```

## Code layout

| Path | Role |
|---|---|
| `main.go` | Configuration, both servers, shutdown |
| `internal/proxy` | Forwards requests and handles errors |
| `internal/balancer` | Load-balancing strategies |
| `internal/pool` | Backends and their state |
| `health` | Periodic health checks |
| `admin` | Admin API |

## Known limits

- The admin API has no authentication, so keep port 8081 private.
- Failed requests are not retried on another backend.
- There are no automated tests yet.
