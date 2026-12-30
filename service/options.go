package service

import (
	"crypto/tls"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kovey/kom/internal/metrics"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
)

// Options configures the gRPC server and its governance interceptors.
type Options struct {
	Version        string
	AuthToken      string
	RequestTimeout time.Duration
	MaxRecvMsgSize int
	MaxSendMsgSize int
	RateLimitQPS   float64
	MaxInflight    int
	TLS            *tls.Config
	Reflection     bool
	LogPayload     bool
	LogMaxBody     int
}

const (
	defaultVersion        = "dev"
	defaultRequestTimeout = 10 * time.Second
	defaultMaxMsgSize     = 4 << 20
	defaultLogMaxBody     = 1024
)

func defaultOptions() Options {
	return Options{
		Version:        defaultVersion,
		RequestTimeout: defaultRequestTimeout,
		MaxRecvMsgSize: defaultMaxMsgSize,
		MaxSendMsgSize: defaultMaxMsgSize,
		LogMaxBody:     defaultLogMaxBody,
	}
}

func normalizeOptions(o Options) Options {
	if o.Version == "" {
		o.Version = defaultVersion
	}
	if o.RequestTimeout <= 0 {
		o.RequestTimeout = defaultRequestTimeout
	}
	if o.MaxRecvMsgSize <= 0 {
		o.MaxRecvMsgSize = defaultMaxMsgSize
	}
	if o.MaxSendMsgSize <= 0 {
		o.MaxSendMsgSize = defaultMaxMsgSize
	}
	if o.LogMaxBody <= 0 {
		o.LogMaxBody = defaultLogMaxBody
	}
	if o.RateLimitQPS < 0 {
		o.RateLimitQPS = 0
	}
	if o.MaxInflight < 0 {
		o.MaxInflight = 0
	}
	return o
}

var (
	stateMu        sync.RWMutex
	currentOpts    = defaultOptions()
	serv           *grpc.Server
	healthSrv      *health.Server
	metricRegistry = metrics.Default()
	limiter        *tokenBucket
	started        atomic.Bool
	serving        atomic.Bool
	gracefulCalled bool
	stopped        bool
	registered     bool
	deregistered   bool
	inflightCount  atomic.Int64
)

func getOptions() Options {
	stateMu.RLock()
	defer stateMu.RUnlock()
	return currentOpts
}

func getLimiter() *tokenBucket {
	stateMu.RLock()
	defer stateMu.RUnlock()
	return limiter
}

func getMetricRegistry() *metrics.Registry {
	stateMu.RLock()
	defer stateMu.RUnlock()
	if metricRegistry == nil {
		return metrics.Default()
	}
	return metricRegistry
}

// resetForTest clears package-level state so tests can run in isolation.
func resetForTest() {
	stateMu.Lock()
	defer stateMu.Unlock()
	currentOpts = defaultOptions()
	serv = nil
	healthSrv = nil
	metricRegistry = metrics.Default()
	limiter = nil
	started.Store(false)
	serving.Store(false)
	gracefulCalled = false
	stopped = false
	registered = false
	deregistered = false
	inflightCount.Store(0)
	svs = newServices()
}
