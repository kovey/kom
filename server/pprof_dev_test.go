package server

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDevPprofMuxAuth(t *testing.T) {
	mux := newPprofMux("")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/debug/pprof/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("pprof index status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Types of profiles") && !strings.Contains(rec.Body.String(), "profile") {
		t.Fatalf("pprof index body unexpected: %q", rec.Body.String()[:80])
	}

	authed := newPprofMux("dev-token")
	rec = httptest.NewRecorder()
	authed.ServeHTTP(rec, httptest.NewRequest("GET", "/debug/pprof/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("pprof without token status = %d, want 401", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("401 Content-Type = %q", ct)
	}

	req := httptest.NewRequest("GET", "/debug/pprof/", nil)
	req.Header.Set("Authorization", "Bearer dev-token")
	rec = httptest.NewRecorder()
	authed.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pprof bearer status = %d", rec.Code)
	}

	req = httptest.NewRequest("GET", "/debug/pprof/", nil)
	req.Header.Set("X-Admin-Token", "dev-token")
	rec = httptest.NewRecorder()
	authed.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pprof x-admin-token status = %d", rec.Code)
	}

	req = httptest.NewRequest("GET", "/debug/pprof/", nil)
	req.Header.Set("X-Admin-Token", "wrong")
	rec = httptest.NewRecorder()
	authed.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("pprof wrong token status = %d", rec.Code)
	}

	req = httptest.NewRequest("GET", "/unknown", nil)
	req.Header.Set("X-Admin-Token", "dev-token")
	rec = httptest.NewRecorder()
	authed.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("pprof unknown path status = %d, want 404", rec.Code)
	}

	req = httptest.NewRequest("GET", "/debug/pprof/cmdline", nil)
	req.Header.Set("X-Admin-Token", "dev-token")
	rec = httptest.NewRecorder()
	authed.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pprof cmdline status = %d", rec.Code)
	}
}

func TestDevStartPprof(t *testing.T) {
	port := devFreePort(t)
	cfg := &serverConfig{PprofHost: "127.0.0.1", PprofPort: port, AdminToken: "tok"}
	srv, err := startPprof(cfg)
	if err != nil {
		t.Fatalf("startPprof error: %v", err)
	}
	if srv.ReadTimeout != pprofReadTimeout || srv.IdleTimeout != pprofIdleTimeout {
		t.Fatalf("pprof timeouts = %+v", srv)
	}

	req, _ := http.NewRequest("GET", "http://127.0.0.1:"+strconv.Itoa(port)+"/debug/pprof/", nil)
	req.Header.Set("X-Admin-Token", "tok")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get pprof error: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pprof status = %d", resp.StatusCode)
	}

	if err := srv.Close(); err != nil {
		t.Fatalf("pprof close error: %v", err)
	}

	bad := &serverConfig{PprofHost: "127.0.0.1", PprofPort: -1}
	if _, err := startPprof(bad); err == nil {
		t.Fatal("startPprof invalid port expected error")
	}
}

func TestDevStartHTTPServersErrorPaths(t *testing.T) {
	oldDereg, oldGraceful := deregisterCenter, gracefulStop
	defer func() {
		deregisterCenter = oldDereg
		gracefulStop = oldGraceful
	}()
	gracefulStop = func(time.Duration) {}
	deregisterCenter = func() error { return nil }

	s := newServer(nil)
	s.cfg = &serverConfig{PprofOpen: true, PprofHost: "127.0.0.1", PprofPort: -1}
	if err := s.startHTTPServers(); err == nil {
		t.Fatal("pprof listen error expected")
	}

	s = newServer(nil)
	s.cfg = &serverConfig{TestOpen: true, TestHost: "127.0.0.1", TestPort: -1}
	if err := s.startHTTPServers(); err == nil {
		t.Fatal("admin listen error expected")
	}

	s = newServer(nil)
	s.cfg = &serverConfig{MetricsOpen: true, MetricsHost: "127.0.0.1", MetricsPort: -1}
	if err := s.startHTTPServers(); err == nil {
		t.Fatal("probe listen error expected")
	}
}
