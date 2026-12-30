package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/kovey/cli-go/v2/app"
	"github.com/kovey/debug-go/debug"
	"github.com/kovey/discovery/etcd"
	"github.com/kovey/discovery/krpc"
	"github.com/kovey/kom/internal"
	"github.com/kovey/kom/internal/metrics"
	"github.com/kovey/kom/service"
	"google.golang.org/grpc"
)

const (
	defaultShutdownTimeout = 15 * time.Second
	httpShutdownTimeout    = 5 * time.Second
)

var (
	registerCenter   = service.RegisterToCenter
	deregisterCenter = service.Shutdown
	gracefulStop     = service.GracefulStop
)

func (s *server) start(a app.AppInterface) (err error) {
	if s.cfg == nil {
		cfg, cfgErr := loadConfig()
		if cfgErr != nil {
			return cfgErr
		}
		s.cfg = cfg
	}
	defer s.shutdown()

	if s.e != nil {
		if err = s.e.OnBefore(a); err != nil {
			return err
		}
	}

	service.Init(service.Options{
		Version:        s.cfg.Version,
		AuthToken:      s.cfg.AuthToken,
		RequestTimeout: s.cfg.RequestTimeout,
		MaxRecvMsgSize: s.cfg.MaxRecvMsgSize,
		MaxSendMsgSize: s.cfg.MaxSendMsgSize,
		RateLimitQPS:   s.cfg.RateLimitQPS,
		MaxInflight:    s.cfg.MaxInflight,
		TLS:            s.cfg.TLS,
		Reflection:     s.cfg.Reflection,
		LogPayload:     s.cfg.LogPayload,
		LogMaxBody:     s.cfg.LogMaxBody,
	})

	lis, err := service.Bind(s.cfg.Host, s.cfg.Port)
	if err != nil {
		return err
	}

	if s.cfg.EtcdOpen {
		if err = s.registerToCenter(); err != nil {
			_ = lis.Close()
			return err
		}
	}

	if err = s.startHTTPServers(); err != nil {
		_ = lis.Close()
		return err
	}

	if s.e != nil {
		if err = s.e.OnAfter(a); err != nil {
			_ = lis.Close()
			return err
		}
	}

	s.runChildren(a)
	s.runOther(a)
	s.ready.Store(true)
	debug.Info("app[%s] listen on [%s:%d]", appNameOf(a), s.cfg.Host, s.cfg.Port)
	if serveErr := service.Serve(lis); serveErr != nil && !errors.Is(serveErr, grpc.ErrServerStopped) {
		debug.Erro("serve error: %s", serveErr)
		return serveErr
	}
	return nil
}

func appNameOf(a app.AppInterface) string {
	if a == nil {
		return "kom"
	}
	return a.Name()
}

func (s *server) registerToCenter() error {
	conf := etcd.Config{
		Endpoints:   s.cfg.Endpoints,
		DialTimeout: s.cfg.EtcdTimeout,
		Username:    s.cfg.EtcdUsername,
		Password:    s.cfg.EtcdPassword,
		Namespace:   s.cfg.EtcdNamespace,
	}
	local := &krpc.Local{
		Host:    s.cfg.Host,
		Port:    s.cfg.Port,
		Name:    krpc.ServiceName(s.cfg.Name),
		Group:   s.cfg.Group,
		Weight:  int64(s.cfg.Weight),
		Version: s.cfg.Version,
	}
	if err := registerCenter(conf, int64(s.cfg.TTL), local); err != nil {
		return err
	}
	s.registered = true
	return nil
}

func (s *server) startHTTPServers() error {
	if s.cfg.PprofOpen {
		srv, err := startPprof(s.cfg)
		if err != nil {
			return err
		}
		s.pprof = srv
	}
	if s.cfg.TestOpen {
		srv, err := internal.StartAdmin(service.Tests(), internal.AdminOptions{
			Host:         s.cfg.TestHost,
			Port:         s.cfg.TestPort,
			Token:        s.cfg.AdminToken,
			MaxBodyBytes: s.cfg.TestBodyLimit,
		})
		if err != nil {
			return err
		}
		s.httpServers = append(s.httpServers, srv)
	}
	if s.cfg.MetricsOpen {
		srv, err := internal.StartProbe(internal.ProbeOptions{
			Host:    s.cfg.MetricsHost,
			Port:    s.cfg.MetricsPort,
			Token:   s.cfg.MetricsToken,
			Metrics: metrics.Default().Handler(),
			Health:  func() bool { return s.healthy.Load() },
			Ready:   func() bool { return s.ready.Load() },
		})
		if err != nil {
			return err
		}
		s.httpServers = append(s.httpServers, srv)
	}
	return nil
}

func (s *server) runChildren(a app.AppInterface) {
	if a == nil {
		return
	}
	a.RunChild(func(ai app.AppInterface) {
		ctx := ai.Context()
		if ctx == nil {
			return
		}
		<-ctx.Done()
		s.shutdown()
	})
}

func (s *server) runOther(a app.AppInterface) {
	if s.e == nil {
		return
	}
	if err := s.e.OnRun(a); err != nil {
		debug.Erro("run event.OnRun failure, error: %s", err)
	}
}

func (s *server) shutdown() {
	s.shutdownOnce.Do(func() {
		s.ready.Store(false)
		s.healthy.Store(false)

		if err := deregisterCenter(); err != nil {
			debug.Erro("deregister center failure, error: %s", err)
		}

		timeout := defaultShutdownTimeout
		if s.cfg != nil {
			timeout = s.cfg.ShutdownTimeout
		}
		gracefulStop(timeout)

		s.shutdownHTTPServers()
		if err := internal.Shutdown(); err != nil {
			debug.Erro("shutdown internal servers failure, error: %s", err)
		}

		if s.e != nil {
			if hook, ok := s.e.(ShutdownHook); ok {
				hook.OnShutdown()
			}
		}
	})
}

func (s *server) shutdownHTTPServers() {
	if s.pprof != nil {
		shutdownOne(s.pprof)
	}
	for _, srv := range s.httpServers {
		shutdownOne(srv)
	}
}

func shutdownOne(srv *http.Server) {
	if srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), httpShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		debug.Erro("shutdown http server failure, error: %s", err)
	}
}
