# kom

`kom` 是一个基于 gRPC 的 Go 微服务脚手架，提供服务生命周期管理、配置校验、健康检查、反射、TLS/mTLS、鉴权、限流、Prometheus 指标、探针与管理台等生产能力。

## 环境要求（Requirements）

- Go 1.26.12 或更高修复版本（`go.mod` 声明 `go 1.26.12`，Dockerfile 基础镜像 `golang:1.26.12`）。

## 架构与包职责

```text
kom
├── env.go                 # 环境变量常量（APP_* / SERV_* / ETCD_* 等）
├── context/               # 追踪上下文、span/trace id 编解码与 W3C traceparent 解析
├── tools/                 # 通用工具：CDK 生成、时间与 JSON 序列化
├── internal/
│   ├── meta/              # 基于反射的服务元数据（方法/参数/返回值）
│   ├── html/              # 管理台 HTML 模板文本
│   ├── metrics/           # Prometheus 文本指标注册表
│   ├── serv.go            # 并发安全的服务元数据目录
│   ├── admin*.go          # 管理台 HTTP 服务与处理器（独立 ServeMux）
│   ├── probe.go           # /healthz /readyz /metrics 探针
│   └── auth.go            # 管理台/探针 token 鉴权
├── service/               # gRPC 服务生命周期与治理拦截器
│   ├── options.go         # Options 与包级状态
│   ├── server.go          # Init/Bind/Serve/Listen/Stop/GracefulStop/Shutdown
│   ├── register.go        # etcd 注册与反注册
│   ├── recovery.go        # panic 恢复（返回 codes.Internal）
│   ├── container.go       # trace/span 上下文注入
│   ├── timeout.go         # 默认请求超时
│   ├── auth.go            # token 鉴权
│   ├── limit.go           # 并发上限与令牌桶限流
│   ├── metrics.go         # 请求计数与耗时指标
│   └── logger.go          # 结构化请求日志
├── server/                # 面向使用者的服务入口（cli-go v2）
│   ├── config.go / config_validate.go / config_tls.go  # 配置解析与校验
│   ├── server.go / lifecycle.go                       # 生命周期与关闭顺序
│   ├── event.go                                       # EventInterface / EventBase / ShutdownHook
│   ├── pprof.go                                       # 独立 mux 的 pprof 服务
│   └── run.go                                         # CLI 启动入口
└── cmd/kom/               # 最小可运行入口
```

## 快速开始

实现 `server.EventInterface`（可直接嵌入 `server.EventBase` 复用默认实现），然后调用 `server.Run`：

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
	// 在服务初始化前执行，例如注册依赖
	return nil
}

func (e *myEvent) OnRun(a app.AppInterface) error {
	// 服务监听后执行
	return nil
}

func (e *myEvent) OnShutdown() {
	// 服务优雅关闭后执行（可选接口 server.ShutdownHook）
}

func main() {
	server.Run(&myEvent{})
}
```

启动与常用命令：

```bash
cp .env.example .env
go run ./cmd/kom start
go run ./cmd/kom create --path=/path/to/.env
go run ./cmd/kom --version
```

注册 gRPC 服务：

```go
import (
	"github.com/kovey/kom/service"
	"google.golang.org/grpc"
)

type svc struct{}

func (s *svc) Desc() *grpc.ServiceDesc { /* 生成的 ServiceDesc */ }

func init() {
	service.Register(&svc{})
}
```

## 环境变量配置

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `APP_NAME` | 程序名 | 应用名称 |
| `APP_TIME_ZONE` | `UTC` | 时区，非法值启动失败 |
| `DEBUG_LEVEL` | `info` | 日志级别 |
| `DEBUG_SHOW_FILE` | `1` | 是否输出文件名与行号 |
| `DEBUG_FORMAT` | `text` | `json` 时启用 JSON 日志 |
| `DEBUG_ASYNC_OPEN` | `Off` | 是否开启异步日志 |
| `LOG_DIR` | 空 | 异步日志目录 |
| `LOG_MAX` | `1024` | 异步日志保留数量 |
| `SERV_HOST` | `0.0.0.0` | gRPC 监听地址 |
| `SERV_PORT` | `8081` | gRPC 监听端口，合法范围 1..65535 |
| `SERV_TTL` | `10` | etcd 租约秒数，`<=0` 回落默认值 |
| `SERV_NAME` | `kom` | 服务名 |
| `SERV_GROUP` | `default` | 服务分组 |
| `SERV_WEIGHT` | `1` | 注册权重，须 `>=0` |
| `SERV_VERSION` | `dev` | 服务版本 |
| `SERV_MAX_RECV_SIZE` | `4194304` | 最大接收消息字节数，非法值回落默认 |
| `SERV_MAX_SEND_SIZE` | `4194304` | 最大发送消息字节数，非法值回落默认 |
| `SERV_REQUEST_TIMEOUT` | `10` | 默认请求超时秒数，`<=0` 回落默认 |
| `SERV_SHUTDOWN_TIMEOUT` | `15` | 优雅关闭等待秒数，`<=0` 回落默认 |
| `SERV_RATE_LIMIT_QPS` | `0` | QPS 限流，`<=0` 关闭 |
| `SERV_MAX_INFLIGHT` | `0` | 最大并发请求数，`<=0` 关闭 |
| `SERV_REFLECTION_OPEN` | `false` | 是否启用 gRPC reflection |
| `SERV_LOG_PAYLOAD` | `false` | 是否记录请求/响应体（会按 `SERV_LOG_MAX_BODY` 截断） |
| `SERV_LOG_MAX_BODY` | `1024` | 请求/响应日志最大字节数 |
| `SERV_AUTH_TOKEN` | 空 | gRPC 服务鉴权 token（`authorization: Bearer <token>` 或 `x-api-token`，空则关闭鉴权） |
| `SERV_TLS_OPEN` | `false` | 是否启用 TLS |
| `SERV_TLS_CERT` | 空 | 服务端证书路径（TLS 开启时必填） |
| `SERV_TLS_KEY` | 空 | 服务端私钥路径（TLS 开启时必填） |
| `SERV_TLS_CA` | 空 | CA 证书路径（双向认证时必填） |
| `SERV_TLS_CLIENT_AUTH` | `false` | 是否要求并校验客户端证书（mTLS） |
| `APP_ETCD_OPEN` | `false` | 是否向 etcd 注册 |
| `ETCD_ENDPOINTS` | 空 | etcd 地址，逗号分隔（开启时不能为空） |
| `ETCD_TIMEOUT` | `30` | etcd 超时秒数（开启时须 `>0`） |
| `ETCD_USERNAME` | 空 | etcd 用户名 |
| `ETCD_PASSWORD` | 空 | etcd 密码 |
| `ETCD_NAMESPACE` | `default` | etcd 命名空间 |
| `APP_PPROF_OPEN` | `false` | 是否开启 pprof |
| `APP_PPROF_HOST` | `127.0.0.1` | pprof 绑定地址 |
| `APP_PPROF_PORT` | `SERV_PORT+10001` | pprof 端口 |
| `APP_TEST_OPEN` | `false` | 是否开启管理台 |
| `APP_TEST_HOST` | `127.0.0.1` | 管理台绑定地址 |
| `APP_TEST_PORT` | `SERV_PORT+10000` | 管理台端口 |
| `APP_TEST_BODY_LIMIT` | `1048576` | 管理台请求体上限字节数 |
| `APP_ADMIN_TOKEN` | 空 | 管理台/pprof 鉴权 token |
| `SERV_METRICS_OPEN` | `false` | 是否开启指标与探针 |
| `SERV_METRICS_HOST` | `127.0.0.1` | 指标与探针绑定地址 |
| `SERV_METRICS_PORT` | `SERV_PORT+10002` | 指标与探针端口 |
| `SERV_METRICS_TOKEN` | 回退 `APP_ADMIN_TOKEN` | `/metrics` 鉴权 token |

## 安全说明

- `pprof`、管理台、metrics 探针默认全部关闭。
- 默认只绑定回环地址 `127.0.0.1`；如需绑定非回环地址，必须配置 `APP_ADMIN_TOKEN`（metrics 可用 `SERV_METRICS_TOKEN`），否则配置校验直接失败。
- 管理台、pprof 使用独立 `http.ServeMux`，不会注册到 `http.DefaultServeMux`；请求可用 `Authorization: Bearer <token>` 或 `X-Admin-Token` 鉴权。
- 管理台请求体默认限制 1MiB，超限返回 `413`。
- 所有 HTTP 服务都配置了读、写、空闲超时。
- 默认关闭 TLS 与 reflection；生产环境建议开启 TLS/mTLS 并通过环境变量或密钥管理服务注入证书与 token，不要把凭据写入代码或提交到仓库。
- 仓库中的测试不使用真实 etcd、外网或固定端口，也不包含硬编码密钥或私钥。

## 治理能力

- **gRPC Health**：`/grpc.health.v1.Health/Check`，启动前 `NOT_SERVING`，`Serve` 开始后 `SERVING`，关闭时回到 `NOT_SERVING`。
- **Reflection**：`SERV_REFLECTION_OPEN=true` 时注册 gRPC reflection。
- **TLS/mTLS**：通过 `SERV_TLS_*` 配置，最低 TLS 1.2。
- **鉴权**：`Options.AuthToken` 非空时校验 `authorization: Bearer <token>` 或 `x-api-token`，健康检查豁免。
- **限流与并发保护**：令牌桶限流与最大并发请求保护，超限返回 `ResourceExhausted`。
- **指标与探针**：`/metrics` 输出 Prometheus 文本指标 `kom_requests_total` 与 `kom_request_duration_seconds`；`/healthz`、`/readyz` 返回 `200 ok` 或 `503 unavailable`。
- **生命周期顺序**：启动先成功监听再注册服务中心；关闭先反注册，再优雅停止（超时后强制停止），最后调用 `ShutdownHook.OnShutdown`。

## cli-go v2 迁移说明

- 模块路径：`github.com/kovey/cli-go/v2` v2.0.0；`github.com/kovey/debug-go` v0.1.8。
- 使用 `app.New` 创建应用、`cli.SetServ(serv)` 绑定服务、`cli.Run()` 启动；不再使用 v1 的 `app.NewApp`。
- 使用 `app.TypeString`、`app.CommandStart`、`app.ErrNotRestart` 等 v2 符号；`env` 包改为 `github.com/kovey/cli-go/v2/env`。
- `.env` 由 v2 在 `app.New` 时自动加载（若存在），`server.Init` 不再强制要求 `.env` 文件。
- 未知子命令返回错误，不会启动服务；`create` 子命令在无事件实现时返回明确错误。

## 开发与测试

```bash
make build       # go build ./...
make vet         # go vet ./...
make test        # go test ./...
make test-race   # go test -race ./...
make cover       # 生成 coverage/cover.out 并校验总覆盖率 >= 70%
make check       # fmt + vet + test + cover + build
```

### GitHub Actions workflows

工作流位于 `.github/workflows/`，统一使用 Go 1.26.12，仅使用内置 `GITHUB_TOKEN` 声明权限，不硬编码任何凭据；所有 action 均引用固定版本标签（不使用可变分支）。

| 文件 | 触发条件 | 主要任务 | 权限 |
|------|----------|----------|------|
| `ci.yml` | `push` 到 `master`/`main`、`pull_request` | go mod download、gofmt 检查、`go vet ./...`、`go test -race ./...`、覆盖率检查（≥70%）、`go build ./...`；同一分支并发运行自动取消旧任务（`concurrency`） | `contents: read` |
| `security.yml` | `push` 到 `master`/`main`、`pull_request`、每周定时（cron `0 3 * * 1`）、手动 `workflow_dispatch` | 安装固定版本 `govulncheck@v1.11.0` 并执行 `govulncheck ./...` 做依赖漏洞扫描 | `contents: read` |
| `release.yml` | 仅推送 `v*` tag | 矩阵构建 `linux/amd64`、`linux/arm64` 的 `cmd/kom` 静态二进制（`CGO_ENABLED=0`，`-trimpath -ldflags="-s -w"`），生成 `.sha256` 校验文件，在 `publish` job 校验后通过 `gh release create` 创建 GitHub Release | 顶层 `contents: read`，`publish` job `contents: write` |

## 安全升级说明

- Go 工具链要求 Go 1.26.12+，修复标准库 `crypto/tls`、`crypto/x509`、`encoding/asn1`、`html/template`、`net/http`、`net/textproto`、`mime/multipart` 中的漏洞（修复于 go1.26.6 ~ go1.26.12）。
- `google.golang.org/grpc` 升级到 v1.86.0（修复 gRPC 鉴权绕过、OOM 与 panic 类漏洞）。
- `golang.org/x/net` 升级到 v0.65.0（修复 x/net HTTP/2 DoS 类漏洞）。
- `go.etcd.io/etcd/client/v3`、`go.etcd.io/etcd/api/v3`、`go.etcd.io/etcd/client/pkg/v3` 升级到 v3.5.37（修复 GO-2026-6107：Unbounded TLS handshake goroutines）。
