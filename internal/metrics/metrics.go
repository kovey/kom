package metrics

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type latencyStat struct {
	count uint64
	sum   float64
}

// Registry collects request counters and latency observations in Prometheus
// text exposition format.
type Registry struct {
	mu       sync.Mutex
	requests map[string]map[string]uint64
	latency  map[string]*latencyStat
}

// NewRegistry creates an empty Registry.
func NewRegistry() *Registry {
	return &Registry{
		requests: make(map[string]map[string]uint64),
		latency:  make(map[string]*latencyStat),
	}
}

var defaultRegistry = NewRegistry()

// Default returns the process-wide registry.
func Default() *Registry {
	return defaultRegistry
}

// IncRequest increments the request counter for method and code.
func (r *Registry) IncRequest(method, code string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	codes, ok := r.requests[method]
	if !ok {
		codes = make(map[string]uint64)
		r.requests[method] = codes
	}
	codes[code]++
}

// ObserveLatency records a request latency in seconds for method.
func (r *Registry) ObserveLatency(method string, seconds float64) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	stat, ok := r.latency[method]
	if !ok {
		stat = &latencyStat{}
		r.latency[method] = stat
	}
	stat.count++
	stat.sum += seconds
}

// Handler returns an HTTP handler exposing the registry in Prometheus text
// format.
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		body := r.render()
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, body)
	})
}

func (r *Registry) render() string {
	if r == nil {
		r = Default()
	}

	r.mu.Lock()
	methods := make([]string, 0, len(r.requests))
	for method := range r.requests {
		methods = append(methods, method)
	}
	sort.Strings(methods)

	latMethods := make([]string, 0, len(r.latency))
	for method := range r.latency {
		latMethods = append(latMethods, method)
	}
	sort.Strings(latMethods)

	var b strings.Builder
	b.WriteString("# HELP kom_requests_total Total number of RPC requests.\n")
	b.WriteString("# TYPE kom_requests_total counter\n")
	for _, method := range methods {
		codes := make([]string, 0, len(r.requests[method]))
		for code := range r.requests[method] {
			codes = append(codes, code)
		}
		sort.Strings(codes)
		for _, code := range codes {
			fmt.Fprintf(&b, "kom_requests_total{code=\"%s\",method=\"%s\"} %d\n", escapeLabel(code), escapeLabel(method), r.requests[method][code])
		}
	}

	b.WriteString("# HELP kom_request_duration_seconds RPC request latency in seconds.\n")
	b.WriteString("# TYPE kom_request_duration_seconds summary\n")
	for _, method := range latMethods {
		stat := r.latency[method]
		fmt.Fprintf(&b, "kom_request_duration_seconds_sum{method=\"%s\"} %s\n", escapeLabel(method), strconv.FormatFloat(stat.sum, 'g', -1, 64))
		fmt.Fprintf(&b, "kom_request_duration_seconds_count{method=\"%s\"} %d\n", escapeLabel(method), stat.count)
	}
	r.mu.Unlock()

	return b.String()
}

func escapeLabel(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return replacer.Replace(value)
}
