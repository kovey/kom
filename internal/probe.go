package internal

import (
	"net/http"
	"time"

	"github.com/kovey/kom/internal/metrics"
)

// ProbeOptions configures the probe and metrics HTTP endpoint.
type ProbeOptions struct {
	Host         string
	Port         int
	Token        string
	Metrics      http.Handler
	Health       func() bool
	Ready        func() bool
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
}

// StartProbe starts /metrics, /healthz and /readyz on an independent ServeMux.
func StartProbe(opts ProbeOptions) (*http.Server, error) {
	return startHTTPServer(newProbeMux(opts), opts.Host, opts.Port, opts.ReadTimeout, opts.WriteTimeout, opts.IdleTimeout)
}

func newProbeMux(opts ProbeOptions) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", probeHandler(opts.Health))
	mux.HandleFunc("/readyz", probeHandler(opts.Ready))

	metricsHandler := opts.Metrics
	if metricsHandler == nil {
		metricsHandler = metrics.Default().Handler()
	}
	mux.Handle("/metrics", requireAdminToken(metricsHandler, opts.Token))
	return mux
}

func probeHandler(check func() bool) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if check != nil && !check() {
			writeText(w, http.StatusServiceUnavailable, "unavailable")
			return
		}
		writeText(w, http.StatusOK, "ok")
	}
}
