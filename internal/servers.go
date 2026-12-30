package internal

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/kovey/debug-go/debug"
)

const (
	defaultReadTimeout  = 10 * time.Second
	defaultWriteTimeout = 10 * time.Second
	defaultIdleTimeout  = 60 * time.Second
	shutdownTimeout     = 5 * time.Second
	defaultHost         = "127.0.0.1"
)

type serverRegistry struct {
	mu      sync.Mutex
	servers []*http.Server
}

var httpServers = &serverRegistry{}

func (r *serverRegistry) add(srv *http.Server) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.servers = append(r.servers, srv)
}

func (r *serverRegistry) drain() []*http.Server {
	r.mu.Lock()
	defer r.mu.Unlock()
	servers := r.servers
	r.servers = nil
	return servers
}

func normalizeTimeout(value, fallback time.Duration) time.Duration {
	if value <= 0 {
		return fallback
	}
	return value
}

func startHTTPServer(handler http.Handler, host string, port int, readTimeout, writeTimeout, idleTimeout time.Duration) (*http.Server, error) {
	if host == "" {
		host = defaultHost
	}
	read := normalizeTimeout(readTimeout, defaultReadTimeout)
	write := normalizeTimeout(writeTimeout, defaultWriteTimeout)
	idle := normalizeTimeout(idleTimeout, defaultIdleTimeout)

	listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: read,
		ReadTimeout:       read,
		WriteTimeout:      write,
		IdleTimeout:       idle,
	}
	httpServers.add(srv)
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			debug.Erro("http server serve error: %s", err)
		}
	}()

	return srv, nil
}

// Shutdown gracefully stops all admin and probe HTTP servers registered by this
// package. It is idempotent and returns the first error observed.
func Shutdown() error {
	servers := httpServers.drain()
	var firstErr error
	for _, srv := range servers {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		err := srv.Shutdown(ctx)
		cancel()
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}

	return firstErr
}
