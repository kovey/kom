# Changelog

## v0.3.0 (2026-12-30)

> **Version note:** this release is published as **v0.3.0**, not v2.0.x. The Go module path is
> `github.com/kovey/kom` (no `/v2` suffix), so Go module semantic versioning requires a `v0.x` tag
> continuing the existing `v0.2.x` release line; a `v2.x` tag cannot be resolved by the Go module
> system. The previously unpublished `v2.0.0` / `v2.0.1` / `v2.0.2` headings have been merged into
> this single entry (the `v2.0.0` mentioned below is the cli-go dependency version).

### Migration / Breaking changes

- Migrated the dependency from `github.com/kovey/cli-go` v1 to `github.com/kovey/cli-go/v2` v2.0.0; `github.com/kovey/debug-go` upgraded to v0.1.8.
- The `server` package now uses the cli-go v2 API: `app.New` / `SetServ` / `Run`, `app.TypeString` / `app.CommandStart` / `app.ErrNotRestart`, and `v2/env`.
- Removed all cli-go v1 imports and the v1 compatibility layer.

### Production hardening

- Panic recovery: panics are no longer swallowed as successful responses — they uniformly return `codes.Internal`, and a missing log context no longer causes a secondary panic.
- Trace/span: span ids are generated with `crypto/rand`; added W3C-compatible `TraceId` and `ParseTraceparent`; `Decode*` helpers return errors/zero values instead of panicking on malformed input.
- Lifecycle ordering: listen before registering with the registry (etcd), deregister before `GracefulStop` (with timeout-based asynchronous force stop), and invoke the `OnShutdown` hook last; health status transitions `NOT_SERVING` → `SERVING` → `NOT_SERVING`.
- `internal/meta` reflection fixes: pointer/value argument and return handling, default values, `TypeName`, and empty service name protection.
- `tools.Cdk` fixed: uses `crypto/rand` with rejection sampling and handles invalid arguments and capacity limits.
- Centralized configuration parsing and validation: port ranges, timezone, TLS certificate files, etcd endpoints/timeout, request/shutdown timeouts and message size limits — invalid configuration fails at startup; non-loopback endpoints for pprof/admin/metrics require a token.
- pprof, admin console and metrics are disabled by default and bind to `127.0.0.1` by default, with a dedicated `ServeMux`, token authentication, request body size limits, and HTTP read/write/idle timeouts. Admin HTML templates are precompiled and response header ordering is fixed.
- gRPC governance capabilities: health check (`/grpc.health.v1.Health/`), toggleable reflection, TLS/mTLS, message size limits, default request timeout, auth, max inflight concurrency protection, token-bucket QPS rate limiting, and Prometheus text metrics (`kom_requests_total`, `kom_request_duration_seconds`); HTTP probes `/healthz`, `/readyz`, `/metrics`.
- Unary/stream interceptor chain: recovery → container → timeout → auth → inflight → ratelimit → metrics → logger.

### Security upgrades

- Go toolchain upgraded to Go 1.26.12: `go.mod` declares `go 1.26.12`, Dockerfile base image updated to `golang:1.26.12`, CI (`actions/setup-go`) and README requirements synced to 1.26.12. Fixes standard library vulnerabilities in `crypto/tls`, `crypto/x509`, `encoding/asn1`, `html/template`, `net/http`, `net/textproto`, and `mime/multipart` (fixed across go1.26.6 ~ go1.26.12).
- `google.golang.org/grpc` upgraded from v1.64.0 to v1.86.0, fixing gRPC auth bypass, OOM and panic vulnerabilities.
- `golang.org/x/net` upgraded from v0.22.0 to v0.65.0, fixing x/net HTTP/2 DoS vulnerabilities.
- `go.etcd.io/etcd/client/v3`, `go.etcd.io/etcd/api/v3` and `go.etcd.io/etcd/client/pkg/v3` upgraded from v3.5.9 to v3.5.37 (all three kept at the same version); `go mod tidy` converges `go.sum` with no v3.5.9 leftovers. Fixes GO-2026-6107 (Unbounded TLS handshake goroutines in `go.etcd.io/etcd/client/pkg/v3`, fixed in v3.5.33), which no longer appears in `govulncheck -show verbose ./...`. `go.yaml.in/yaml/v3` v3.0.5 is added transitively (indirect dependency of etcd, not a direct requirement in `go.mod`); no new direct modules are added to `go.mod`.
- Transitive dependencies converged via `go mod tidy`: `golang.org/x/sys` v0.33.0 → v0.51.0, `golang.org/x/text` v0.14.0 → v0.45.0, `golang.org/x/term` v0.32.0 → v0.49.0, `google.golang.org/protobuf` v1.33.0 → v1.36.12, and `google.golang.org/genproto/googleapis/api` / `.../rpc` → v0.0.0-20260921155816-b14227669459.
- `govulncheck ./...` exits 0 under the go1.26.12 toolchain: symbol-level vulnerabilities are all cleared (24 in the previous round) and the module-level advisory is gone.
- Fixed the `Fatalf` format verb in tools tests (`%q` → `%v`); `go vet ./...` reports zero warnings.

### Testing & tooling

- Added tests for `context`, `internal`, `internal/meta`, `internal/metrics`, `server`, `service`, `tools` and `cmd/kom`; total coverage is 93.8%.
- Added `Makefile` (`fmt`, `vet`, `test`, `test-race`, `cover` with ≥70% threshold, `check`, `build`), `Dockerfile` (`golang:1.26.12`), `coverage/.gitkeep`, and improved `.env.example`.
- Added GitHub Actions workflows:
  - `.github/workflows/ci.yml`: `push` to `master`/`main` and `pull_request` — `go mod download`, gofmt check, `go vet ./...`, `go test -race ./...`, coverage ≥ 70% check, and `go build ./...`; concurrency group cancels older runs on the same branch; minimal permissions (`contents: read`).
  - `.github/workflows/security.yml`: `push`/`pull_request`, weekly schedule (cron `0 3 * * 1`) and `workflow_dispatch` — installs pinned `govulncheck@v1.11.0` and runs `govulncheck ./...`.
  - `.github/workflows/release.yml`: triggered by `v*` tags — matrix build of static `linux/amd64` and `linux/arm64` `cmd/kom` binaries (`CGO_ENABLED=0`, `-trimpath -ldflags="-s -w"`), `.sha256` checksum files generated and verified before publishing, then creates the GitHub Release via `gh release create`.

### Documentation

- README fully rewritten in English: architecture, configuration table, security, governance capabilities, cli-go v2 migration, development/testing, GitHub Actions workflows, and security upgrades.
