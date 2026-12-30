# Changelog

## v2.0.2

### 安全升级

- etcd 客户端三件套 `go.etcd.io/etcd/client/v3`、`go.etcd.io/etcd/api/v3`、`go.etcd.io/etcd/client/pkg/v3` 由 v3.5.9 升级到 v3.5.37（三者版本保持一致），`go mod tidy` 收敛 `go.sum`，不再残留 v3.5.9。
- 修复 GO-2026-6107（Unbounded TLS handshake goroutines in `go.etcd.io/etcd/client/pkg/v3`，修复版本 v3.5.33）：上一轮该通告作为模块级漏洞仍在依赖图中，升级后 `govulncheck -show verbose ./...` 不再出现该通告。
- 依赖图中新增 `go.yaml.in/yaml/v3` v3.0.5（`go.etcd.io/etcd/client/pkg/v3` 的间接依赖，未进入 `go.mod` 的直接依赖清单，不参与构建），`go.mod` 的 require 清单无新增模块。

## v2.0.1

### 安全升级

- Go 工具链升级到 go1.26.12：`go.mod` 声明 `go 1.26.12`，Dockerfile 基础镜像更新为 `golang:1.26.12`，CI（`actions/setup-go`）与 README 环境要求同步为 1.26.12 / Go 1.26.12+。修复标准库 `crypto/tls`、`crypto/x509`、`encoding/asn1`、`html/template`、`net/http`、`net/textproto`、`mime/multipart` 中的漏洞（修复于 go1.26.6 ~ go1.26.12）。
- `google.golang.org/grpc` 由 v1.64.0 升级到 v1.86.0，修复 gRPC 鉴权绕过、OOM 与 panic 类漏洞。
- `golang.org/x/net` 由 v0.22.0 升级到 v0.65.0，修复 x/net HTTP/2 DoS 类漏洞。
- 间接依赖经 `go mod tidy` 收敛：`golang.org/x/sys` v0.33.0 → v0.51.0、`golang.org/x/text` v0.14.0 → v0.45.0、`golang.org/x/term` v0.32.0 → v0.49.0、`google.golang.org/protobuf` v1.33.0 → v1.36.12、`google.golang.org/genproto/googleapis/api` 与 `.../rpc` 更新至 v0.0.0-20260921155816-b14227669459。
- `govulncheck ./...` 在 go1.26.12 工具链下退出码 0，符号级漏洞全部消除（上一轮 24 条）。
- 修正 `tools` 测试中 `Fatalf` 的格式化动词（`%q` → `%v`），`go vet ./...` 零告警。

## v2.0.0

### 迁移与依赖

- 依赖从 `github.com/kovey/cli-go` v1 迁移至 `github.com/kovey/cli-go/v2` v2.0.0，`github.com/kovey/debug-go` 升级至 v0.1.8。
- `server` 包改用 v2 的 `app.New`/`SetServ`/`Run`、`app.TypeString`/`app.CommandStart`/`app.ErrNotRestart` 与 `v2/env` API。
- 移除全部 cli-go v1 导入与兼容层。

### 治理能力

- gRPC 健康检查（`/grpc.health.v1.Health/`），启动前 `NOT_SERVING`、就绪后 `SERVING`、关闭时切回 `NOT_SERVING`。
- 可开关的 gRPC reflection、TLS/mTLS、消息大小上限、默认请求超时。
- Unary/Stream 拦截器链：recovery → container → timeout → auth → inflight → ratelimit → metrics → logger。
- 基于令牌桶的 QPS 限流与最大并发请求保护。
- Prometheus 文本指标 `kom_requests_total` 与 `kom_request_duration_seconds`，HTTP 探针 `/healthz`、`/readyz`、`/metrics`。
- 修复 panic 被吞为成功响应的问题：统一返回 `codes.Internal`，日志上下文缺失时不会二次 panic。

### 配置与安全

- 集中解析与校验环境变量：端口范围、时区、TLS 证件文件、etcd endpoints/timeout、超时与消息大小，非法配置启动阶段失败。
- pprof 与管理台默认关闭且默认绑定 `127.0.0.1`；使用独立 `ServeMux`；token 鉴权；请求体大小限制；HTTP 读写空闲超时。
- 非回环地址开启 pprof/管理台/metrics 时必须配置 token，否则启动校验失败。
- 健康状态、启动顺序（先监听再注册）与关闭顺序（先反注册、再优雅停止、最后调用 `OnShutdown`）修复。

### 上下文与工具

- 追踪上下文使用 `crypto/rand` 生成 span id，新增 W3C 兼容 `TraceId` 与 `ParseTraceparent`，`Decode*` 对非法输入不再 panic。
- `tools.Cdk` 改用 `crypto/rand` 拒绝采样并处理非法参数与容量上限。
- `internal/meta` 反射层修复指针/值类型入参与出参、默认值、`TypeName`、空服务名保护等问题。
- HTML 管理台模板预编译并修复响应头设置顺序。

### 测试与工程化

- 新增 context、internal、internal/meta、internal/metrics、server、service、tools 测试，总覆盖率 ≥ 70%。
- 新增 Makefile、Dockerfile、GitHub Actions CI、CHANGELOG，重写 README 与 `.env.example`。
