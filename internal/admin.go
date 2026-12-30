package internal

import (
	"net/http"
	"time"
)

// AdminOptions configures the admin HTTP console.
type AdminOptions struct {
	Host         string
	Port         int
	Token        string
	MaxBodyBytes int64
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
}

// StartAdmin starts the admin console on an independent ServeMux.
func StartAdmin(s *Serv, opts AdminOptions) (*http.Server, error) {
	return startHTTPServer(newAdminMux(s, opts), opts.Host, opts.Port, opts.ReadTimeout, opts.WriteTimeout, opts.IdleTimeout)
}

const defaultMaxBodyBytes int64 = 1 << 20

func (o AdminOptions) bodyLimit() int64 {
	if o.MaxBodyBytes <= 0 {
		return defaultMaxBodyBytes
	}
	return o.MaxBodyBytes
}

func newAdminMux(s *Serv, opts AdminOptions) http.Handler {
	if s == nil {
		s = NewServ()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		handleIndex(w, r, s)
	})
	mux.HandleFunc("/ko/rpc", func(w http.ResponseWriter, r *http.Request) {
		handleList(w, r, s)
	})
	mux.HandleFunc("/ko/rpc/interface", func(w http.ResponseWriter, r *http.Request) {
		handleInterface(w, r, s)
	})
	mux.HandleFunc("/ko/rpc/do", func(w http.ResponseWriter, r *http.Request) {
		handleDo(w, r, s, opts.bodyLimit())
	})

	var handler http.Handler = withRecover(mux)
	return requireAdminToken(handler, opts.Token)
}
