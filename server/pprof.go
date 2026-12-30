package server

import (
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"net/http/pprof"
	"strconv"
	"strings"
	"time"

	"github.com/kovey/debug-go/debug"
)

const (
	pprofReadTimeout = 10 * time.Second
	pprofIdleTimeout = 60 * time.Second
)

func newPprofMux(token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	if token == "" {
		return mux
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !checkPprofToken(r, token) {
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("unauthorized"))
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func checkPprofToken(r *http.Request, token string) bool {
	if candidate := r.Header.Get("X-Admin-Token"); candidate != "" &&
		subtle.ConstantTimeCompare([]byte(candidate), []byte(token)) == 1 {
		return true
	}
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		candidate := strings.TrimPrefix(auth, "Bearer ")
		return subtle.ConstantTimeCompare([]byte(candidate), []byte(token)) == 1
	}
	return false
}

func startPprof(cfg *serverConfig) (*http.Server, error) {
	listener, err := net.Listen("tcp", net.JoinHostPort(cfg.PprofHost, strconv.Itoa(cfg.PprofPort)))
	if err != nil {
		return nil, err
	}

	srv := &http.Server{
		Handler:           newPprofMux(cfg.AdminToken),
		ReadHeaderTimeout: pprofReadTimeout,
		ReadTimeout:       pprofReadTimeout,
		WriteTimeout:      pprofReadTimeout,
		IdleTimeout:       pprofIdleTimeout,
	}
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			debug.Erro("pprof server serve error: %s", err)
		}
	}()

	return srv, nil
}
