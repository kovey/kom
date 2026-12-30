package service

import (
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/kovey/debug-go/debug"
	"github.com/kovey/kom/internal/metrics"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

const (
	// Net_Tcp is the listener network used by Bind.
	Net_Tcp = "tcp"
	// Net_Addr is the listener address format used by Bind.
	Net_Addr = "%s:%d"
)

// Init creates the package-level gRPC server with governance interceptors,
// health checking and optional reflection.
func Init(opts ...Options) {
	o := defaultOptions()
	if len(opts) > 0 {
		o = normalizeOptions(opts[0])
	}

	stateMu.Lock()
	defer stateMu.Unlock()

	currentOpts = o
	metricRegistry = metrics.Default()
	limiter = newTokenBucket(o.RateLimitQPS)
	healthSrv = health.NewServer()
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)

	serverOpts := []grpc.ServerOption{
		grpc.MaxRecvMsgSize(o.MaxRecvMsgSize),
		grpc.MaxSendMsgSize(o.MaxSendMsgSize),
		grpc.ChainUnaryInterceptor(
			recoveryUnary, containerUnary, timeoutUnary, authUnary,
			inflightUnary, rateLimitUnary, metricsUnary, loggerUnary,
		),
		grpc.ChainStreamInterceptor(
			recoveryStream, containerStream, timeoutStreamCall, authStream,
			inflightStream, rateLimitStream, metricsStream, loggerStream,
		),
	}
	if o.TLS != nil {
		serverOpts = append(serverOpts, grpc.Creds(credentials.NewTLS(o.TLS)))
	}

	srv := grpc.NewServer(serverOpts...)
	healthpb.RegisterHealthServer(srv, healthSrv)
	if o.Reflection {
		reflection.Register(srv)
	}
	for _, sv := range svs.svs {
		if sv == nil || sv.Desc() == nil {
			continue
		}
		srv.RegisterService(sv.Desc(), sv)
	}

	serv = srv
	started.Store(false)
	serving.Store(false)
	gracefulCalled = false
	stopped = false
	registered = false
	deregistered = false
	inflightCount.Store(0)
}

// OpenTracing toggles legacy grpc tracing for compatibility.
func OpenTracing(open string) {
	grpc.EnableTracing = open == "On"
}

// Register adds a service implementation. Registrations before Init are queued
// and registered during Init; registrations after Serve are rejected with a log.
func Register(sv ServiceInterface) {
	if sv == nil || sv.Desc() == nil {
		return
	}

	stateMu.Lock()
	defer stateMu.Unlock()
	if serv == nil {
		svs.add(sv)
		return
	}
	if started.Load() {
		debug.Erro("register service[%s] after serve is ignored", sv.Desc().ServiceName)
		return
	}
	svs.add(sv)
	serv.RegisterService(sv.Desc(), sv)
}

// Bind listens on host:port and returns the listener. Port 0 is allowed.
func Bind(host string, port int) (net.Listener, error) {
	return net.Listen(Net_Tcp, fmt.Sprintf(Net_Addr, host, port))
}

// Serve marks the server healthy and serves on lis.
func Serve(lis net.Listener) error {
	stateMu.RLock()
	srv := serv
	h := healthSrv
	stateMu.RUnlock()
	if srv == nil {
		return errors.New("service not initialized")
	}
	if lis == nil {
		return errors.New("listener is nil")
	}

	started.Store(true)
	serving.Store(true)
	if h != nil {
		h.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	}
	err := srv.Serve(lis)
	serving.Store(false)
	if h != nil {
		h.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
	}
	return err
}

// Listen binds host:port and serves until stopped.
func Listen(host string, port int) error {
	lis, err := Bind(host, port)
	if err != nil {
		return err
	}
	return Serve(lis)
}

// Serving reports whether the gRPC server is currently serving.
func Serving() bool {
	return serving.Load()
}

// GracefulStop stops accepting new RPCs and waits up to timeout for in-flight
// RPCs before forcing Stop. Repeated calls are safe.
func GracefulStop(timeout time.Duration) {
	stateMu.Lock()
	srv := serv
	h := healthSrv
	if srv == nil || gracefulCalled {
		stateMu.Unlock()
		return
	}
	gracefulCalled = true
	stateMu.Unlock()

	serving.Store(false)
	if h != nil {
		h.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
	}

	if timeout <= 0 {
		srv.GracefulStop()
		return
	}

	done := make(chan struct{})
	go func() {
		srv.GracefulStop()
		close(done)
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		// Force stop asynchronously: an in-flight handler that ignores
		// cancellation may make Stop block, which must not extend the
		// GracefulStop timeout budget.
		go srv.Stop()
	}
}

// Stop immediately stops the gRPC server. Repeated calls are safe.
func Stop() {
	stateMu.Lock()
	srv := serv
	h := healthSrv
	if srv == nil || stopped {
		stateMu.Unlock()
		return
	}
	stopped = true
	stateMu.Unlock()

	serving.Store(false)
	if h != nil {
		h.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
	}
	srv.Stop()
}
