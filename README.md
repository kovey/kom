# kom

`kom` is a gRPC-based Go microservice scaffold that provides production capabilities such as service lifecycle management, config validation, health checks, reflection, TLS/mTLS, authentication, rate limiting, Prometheus metrics, probes, and an admin console.

## Requirements

- Go 1.26.12 or a later patched release (`go.mod` declares `go 1.26.12`; the Dockerfile base image is `golang:1.26.12`).

## Architecture and package responsibilities

```text
kom
├── env.go                 # Environment variables constants (APP_* / SERV_* / ETCD_*, etc.)
├── context/               # Trace context, span/trace id encoding/decoding and W3C traceparent parsing
├── tools/                 # Common tools: CDK generation, time and JSON serialization
├── internal/
│   ├── meta/              # Reflection-based service metadata (methods/params/return values)
│   ├── html/              # Admin console HTML template text
│   ├── metrics/           # Prometheus text metrics registry
│   ├── serv.go            # Concurrency-safe service metadata catalog
│   ├── admin*.go          # Admin console HTTP server and handlers (dedicated ServeMux)
│   ├── probe.go           # /healthz /readyz /metrics probes
│   └── auth.go            # Admin console/probe token authentication
├── service/               # gRPC service lifecycle and governance interceptors
│   ├── options.go         # Options and package-level state
│   ├── server.go          # Init/Bind/Serve/Listen/Stop/GracefulStop/Shutdown
│   ├── register.go        # etcd register and deregister
│   ├── recovery.go        # Panic recovery (returns codes.Internal)
│   ├── container.go       # trace/span context injection
│   ├── timeout.go         # Default request timeout
│   ├── auth.go            # Token authentication
│   ├── limit.go           # Concurrency cap and token bucket rate limiting
│   ├── metrics.go         # Request count and latency metrics
│   └── logger.go          # Structured request logging
├── server/                # User-facing service entry point (cli-go v2)
│   ├── config.go / config_validate.go / config_tls.go  # Config parsing and validation
│   ├── server.go / lifecycle.go                       # Lifecycle and shutdown order
│   ├── event.go                                       # EventInterface / EventBase / ShutdownHook
│   ├── pprof.go                                       # pprof service on a dedicated mux
│   └── run.go                                         # CLI entry point
└── cmd/kom/               # Minimal runnable entry point
```

## Quick start

Implement `server.EventInterface` (you can embed `server.EventBase` to reuse the default implementation), then call `server.Run`:

```go
package main

import (
	"github.com/kovey/cli-go/v2/app"
	"github.com/kovey/kom/server"
)

type myEvent struct {
	server.EventBase
}

func (e *myEvent) OnBefore(a app.AppInterface) error {
	// Runs before the service is initialized, e.g. to register dependencies
	return nil
}

func (e *myEvent) OnRun(a app.AppInterface) error {
	// Runs after the service starts listening
	return nil
}

func (e *myEvent) OnShutdown() {
	// Runs after the service shuts down gracefully (optional interface server.ShutdownHook)
}

func main() {
	server.Run(&myEvent{})
}
```

Starting the service and common commands:

```bash
cp .env.example .env
go run ./cmd/kom start
go run ./cmd/kom create --path=/path/to/.env
go run ./cmd/kom --version
```

Registering a gRPC service:

```go
import (
	"github.com/kovey/kom/service"
	"google.golang.org/grpc"
)

type svc struct{}

func (s *svc) Desc() *grpc.ServiceDesc { /* generated ServiceDesc */ }

func init() {
	service.Register(&svc{})
}
```

## Environment variables

| Variable | Default | Description |
|----------|---------|-------------|
| `APP_NAME` | program name | Application name |
| `APP_TIME_ZONE` | `UTC` | Time zone; startup fails on an invalid value |
| `DEBUG_LEVEL` | `info` | Log level |
| `DEBUG_SHOW_FILE` | `1` | Whether to output the file name and line number |
| `DEBUG_FORMAT` | `text` | JSON logging is enabled when set to `json` |
| `DEBUG_ASYNC_OPEN` | `Off` | Whether to enable asynchronous logging |
| `LOG_DIR` | empty | Asynchronous log directory |
| `LOG_MAX` | `1024` | Number of async log files to keep |
| `SERV_HOST` | `0.0.0.0` | gRPC listen address |
| `SERV_PORT` | `8081` | gRPC listen port; valid range 1..65535 |
| `SERV_TTL` | `10` | etcd lease in seconds; `<=0` falls back to the default |
| `SERV_NAME` | `kom` | Service name |
| `SERV_GROUP` | `default` | Service group |
| `SERV_WEIGHT` | `1` | Registration weight, must be `>=0` |
| `SERV_VERSION` | `dev` | Service version |
| `SERV_MAX_RECV_SIZE` | `4194304` | Maximum received message size in bytes; invalid values fall back to the default |
| `SERV_MAX_SEND_SIZE` | `4194304` | Maximum sent message size in bytes; invalid values fall back to the default |
| `SERV_REQUEST_TIMEOUT` | `10` | Default request timeout in seconds; `<=0` falls back to the default |
| `SERV_SHUTDOWN_TIMEOUT` | `15` | Graceful shutdown wait in seconds; `<=0` falls back to the default |
| `SERV_RATE_LIMIT_QPS` | `0` | QPS rate limit; `<=0` disables it |
| `SERV_MAX_INFLIGHT` | `0` | Maximum concurrent requests; `<=0` disables it |
| `SERV_REFLECTION_OPEN` | `false` | Whether to enable gRPC reflection |
| `SERV_LOG_PAYLOAD` | `false` | Whether to log request/response bodies (truncated per `SERV_LOG_MAX_BODY`) |
| `SERV_LOG_MAX_BODY` | `1024` | Maximum bytes logged for request/response bodies |
| `SERV_AUTH_TOKEN` | empty | gRPC service auth token (`authorization: Bearer <token>` or `x-api-token`; empty disables authentication) |
| `SERV_TLS_OPEN` | `false` | Whether to enable TLS |
| `SERV_TLS_CERT` | empty | Server certificate path (required when TLS is enabled) |
| `SERV_TLS_KEY` | empty | Server private key path (required when TLS is enabled) |
| `SERV_TLS_CA` | empty | CA certificate path (required for mutual TLS) |
| `SERV_TLS_CLIENT_AUTH` | `false` | Whether to require and verify client certificates (mTLS) |
| `APP_ETCD_OPEN` | `false` | Whether to register with etcd |
| `ETCD_ENDPOINTS` | empty | etcd addresses, comma-separated (must not be empty when enabled) |
| `ETCD_TIMEOUT` | `30` | etcd timeout in seconds (must be `>0` when enabled) |
| `ETCD_USERNAME` | empty | etcd username |
| `ETCD_PASSWORD` | empty | etcd password |
| `ETCD_NAMESPACE` | `default` | etcd namespace |
| `APP_PPROF_OPEN` | `false` | Whether to enable pprof |
| `APP_PPROF_HOST` | `127.0.0.1` | pprof bind address |
| `APP_PPROF_PORT` | `SERV_PORT+10001` | pprof port |
| `APP_TEST_OPEN` | `false` | Whether to enable the admin console |
| `APP_TEST_HOST` | `127.0.0.1` | Admin console bind address |
| `APP_TEST_PORT` | `SERV_PORT+10000` | Admin console port |
| `APP_TEST_BODY_LIMIT` | `1048576` | Maximum admin console request body size in bytes |
| `APP_ADMIN_TOKEN` | empty | Admin console/pprof auth token |
| `SERV_METRICS_OPEN` | `false` | Whether to enable metrics and probes |
| `SERV_METRICS_HOST` | `127.0.0.1` | Metrics and probe bind address |
| `SERV_METRICS_PORT` | `SERV_PORT+10002` | Metrics and probe port |
| `SERV_METRICS_TOKEN` | falls back to `APP_ADMIN_TOKEN` | `/metrics` auth token |

## Security notes

- `pprof`, the admin console, and the metrics probe are all disabled by default.
- By default only the loopback address `127.0.0.1` is bound; if you need a non-loopback address, you must configure `APP_ADMIN_TOKEN` (metrics may use `SERV_METRICS_TOKEN`), otherwise config validation fails immediately.
- The admin console and pprof use their own `http.ServeMux` and are never registered on `http.DefaultServeMux`; requests can be authenticated with `Authorization: Bearer <token>` or `X-Admin-Token`.
- Admin console request bodies are limited to 1MiB by default; larger requests return `413`.
- Every HTTP server has read, write, and idle timeouts configured.
- TLS and reflection are disabled by default; in production, enable TLS/mTLS and inject certificates and tokens through environment variables or a secret management service. Never write credentials into code or commit them to the repository.
- The repository's tests do not use a real etcd, external networks, or fixed ports, and contain no hardcoded secrets or private keys.

## Governance features

- **gRPC Health**: `/grpc.health.v1.Health/Check`; `NOT_SERVING` before startup, `SERVING` after `Serve` begins, and back to `NOT_SERVING` on shutdown.
- **Reflection**: gRPC reflection is registered when `SERV_REFLECTION_OPEN=true`.
- **TLS/mTLS**: configured via `SERV_TLS_*`, with a minimum of TLS 1.2.
- **Authentication**: when `Options.AuthToken` is non-empty, `authorization: Bearer <token>` or `x-api-token` is verified; health checks are exempt.
- **Rate limiting and concurrency protection**: token bucket rate limiting plus a maximum concurrent request guard; excess requests return `ResourceExhausted`.
- **Metrics and probes**: `/metrics` exposes the Prometheus text metrics `kom_requests_total` and `kom_request_duration_seconds`; `/healthz` and `/readyz` return `200 ok` or `503 unavailable`.
- **Lifecycle order**: startup listens successfully first and then registers with the service center; shutdown deregisters first, then stops gracefully (forced stop after timeout), and finally calls `ShutdownHook.OnShutdown`.

## cli-go v2 migration

- Module paths: `github.com/kovey/cli-go/v2` v2.0.0; `github.com/kovey/debug-go` v0.1.8.
- Use `app.New` to create the application, `cli.SetServ(serv)` to bind the service, and `cli.Run()` to start; the v1 `app.NewApp` is no longer used.
- Use the v2 symbols `app.TypeString`, `app.CommandStart`, `app.ErrNotRestart`, etc.; the `env` package is now `github.com/kovey/cli-go/v2/env`.
- `.env` is loaded automatically by v2 during `app.New` (if present); `server.Init` no longer requires a `.env` file.
- Unknown subcommands return an error and do not start the service; the `create` subcommand returns an explicit error when no event implementation is provided.

## Development and testing

```bash
make build       # go build ./...
make vet         # go vet ./...
make test        # go test ./...
make test-race   # go test -race ./...
make cover       # generate coverage/cover.out and verify total coverage >= 70%
make check       # fmt + vet + test + cover + build
```

### GitHub Actions workflows

The workflows live in `.github/workflows/` and all use Go 1.26.12, declare permissions solely with the built-in `GITHUB_TOKEN`, hardcode no credentials, and pin every action to a fixed version tag (no mutable branches).

| File | Triggers | Main tasks | Permissions |
|------|----------|------------|-------------|
| `ci.yml` | `push` to `master`/`main`, `pull_request` | go mod download, gofmt check, `go vet ./...`, `go test -race ./...`, coverage check (≥70%), `go build ./...`; concurrent runs on the same branch automatically cancel older runs (`concurrency`) | `contents: read` |
| `security.yml` | `push` to `master`/`main`, `pull_request`, weekly schedule (cron `0 3 * * 1`), manual `workflow_dispatch` | Install the pinned `govulncheck@v1.11.0` and run `govulncheck ./...` for dependency vulnerability scanning | `contents: read` |
| `release.yml` | Pushing `v*` tags only | Matrix build of static `cmd/kom` binaries for `linux/amd64` and `linux/arm64` (`CGO_ENABLED=0`, `-trimpath -ldflags="-s -w"`), generate `.sha256` checksum files, verify them in the `publish` job, then create a GitHub Release via `gh release create` | top-level `contents: read`, `publish` job `contents: write` |

## Security upgrades

- The Go toolchain requires Go 1.26.12+, fixing vulnerabilities in the standard library `crypto/tls`, `crypto/x509`, `encoding/asn1`, `html/template`, `net/http`, `net/textproto`, and `mime/multipart` (fixed across go1.26.6 ~ go1.26.12).
- `google.golang.org/grpc` upgraded to v1.86.0 (fixes gRPC auth bypass, OOM, and panic vulnerabilities).
- `golang.org/x/net` upgraded to v0.65.0 (fixes x/net HTTP/2 DoS vulnerabilities).
- `go.etcd.io/etcd/client/v3`, `go.etcd.io/etcd/api/v3`, and `go.etcd.io/etcd/client/pkg/v3` upgraded to v3.5.37 (fixes GO-2026-6107: Unbounded TLS handshake goroutines).
