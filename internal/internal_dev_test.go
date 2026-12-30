package internal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kovey/kom/internal/meta"
	"google.golang.org/grpc"
)

type demoReq struct {
	Name string `json:"name"`
}

type demoSvc struct{}

func (d *demoSvc) Desc() *grpc.ServiceDesc {
	return &grpc.ServiceDesc{
		ServiceName: "demo.Echo",
		Methods: []grpc.MethodDesc{
			{MethodName: "Say"},
			{MethodName: "Add"},
			{MethodName: "Boomy"},
		},
	}
}

func (d *demoSvc) Say(ctx context.Context, name string) (string, error) {
	return "hello " + name, nil
}

func (d *demoSvc) Add(a, b int) int { return a + b }

func (d *demoSvc) Boomy() string { panic("boom") }

var _ meta.ServiceInterface = (*demoSvc)(nil)

func newTestServ() *Serv {
	s := NewServ()
	s.Version = "test-version"
	s.Register(&demoSvc{})
	return s
}

func TestServConcurrentAccess(t *testing.T) {
	s := NewServ()
	s.Version = "v1"
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Register(&demoSvc{})
			if s.Get("demo.Echo") == nil {
				t.Error("Get returned nil after Register")
			}
			_ = s.snapshot()
		}()
	}
	wg.Wait()
	if s.Get("missing") != nil {
		t.Fatal("Get missing should be nil")
	}
	if len(s.Structs) != 10 {
		t.Fatalf("Structs = %d, want 10", len(s.Structs))
	}
}

func TestAdminMuxTokenAndRoutes(t *testing.T) {
	s := newTestServ()
	handler := newAdminMux(s, AdminOptions{Token: "secret-token"})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token status = %d, want 401", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("401 Content-Type = %q", ct)
	}

	// Bearer token allows index.
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bearer status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html" {
		t.Fatalf("index Content-Type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "test-version") {
		t.Fatalf("index body missing version: %q", rec.Body.String()[:120])
	}

	// X-Admin-Token allows list.
	req = httptest.NewRequest("GET", "/ko/rpc?q=Echo", nil)
	req.Header.Set("X-Admin-Token", "secret-token")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/html" {
		t.Fatalf("list status = %d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), "demo.Echo") {
		t.Fatalf("list body missing filtered service")
	}

	// Filter with no match still renders.
	req = httptest.NewRequest("GET", "/ko/rpc?q=nomatch", nil)
	req.Header.Set("X-Admin-Token", "secret-token")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty list status = %d", rec.Code)
	}

	// Unfiltered list.
	req = httptest.NewRequest("GET", "/ko/rpc", nil)
	req.Header.Set("X-Admin-Token", "secret-token")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "demo.Echo") {
		t.Fatalf("list status = %d", rec.Code)
	}
}

func TestAdminInterfaceHandler(t *testing.T) {
	s := newTestServ()
	handler := newAdminMux(s, AdminOptions{})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/ko/rpc/interface?q=demo.Echo&m=Say", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/html" {
		t.Fatalf("interface status = %d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), "Say") {
		t.Fatalf("interface body missing method name")
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/ko/rpc/interface?q=missing&m=Say", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing service status = %d, want 404", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/ko/rpc/interface?q=demo.Echo&m=missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing method status = %d, want 404", rec.Code)
	}
}

func doBody(t *testing.T, handler http.Handler, method, url string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestAdminDoHandler(t *testing.T) {
	s := newTestServ()
	handler := newAdminMux(s, AdminOptions{MaxBodyBytes: 1 << 10})

	say := s.Get("demo.Echo").Get("Say")
	nameArg := say.InArgs[1].ArgName
	payload, _ := json.Marshal(map[string]string{nameArg: `"world"`})

	rec := doBody(t, handler, "POST", "/ko/rpc/do?q=demo.Echo&m=Say", payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("do status = %d body=%q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("do Content-Type = %q", ct)
	}
	var outs []*meta.RunOutArg
	if err := json.Unmarshal(rec.Body.Bytes(), &outs); err != nil {
		t.Fatalf("do response not json: %v body=%q", err, rec.Body.String())
	}
	if len(outs) != 2 || outs[0].Value != "hello world" || outs[1].Value != "nil" {
		t.Fatalf("do outs = %#v", outs)
	}

	// Unknown service and method.
	if rec := doBody(t, handler, "POST", "/ko/rpc/do?q=nope&m=Say", payload); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown service status = %d", rec.Code)
	}
	if rec := doBody(t, handler, "POST", "/ko/rpc/do?q=demo.Echo&m=nope", payload); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown method status = %d", rec.Code)
	}

	// Invalid JSON.
	if rec := doBody(t, handler, "POST", "/ko/rpc/do?q=demo.Echo&m=Say", []byte("{")); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json status = %d", rec.Code)
	}

	// ParseArgs failure.
	add := s.Get("demo.Echo").Get("Add")
	badArgs, _ := json.Marshal(map[string]string{add.InArgs[0].ArgName: "not-int", add.InArgs[1].ArgName: "1"})
	if rec := doBody(t, handler, "POST", "/ko/rpc/do?q=demo.Echo&m=Add", badArgs); rec.Code != http.StatusBadRequest {
		t.Fatalf("ParseArgs error status = %d body=%q", rec.Code, rec.Body.String())
	}

	// Call failure (panic recovered inside meta.Call).
	if rec := doBody(t, handler, "POST", "/ko/rpc/do?q=demo.Echo&m=Boomy", []byte("{}")); rec.Code != http.StatusInternalServerError {
		t.Fatalf("Call failure status = %d body=%q", rec.Code, rec.Body.String())
	}

	// Success int addition.
	goodArgs, _ := json.Marshal(map[string]string{add.InArgs[0].ArgName: "2", add.InArgs[1].ArgName: "3"})
	rec = doBody(t, handler, "POST", "/ko/rpc/do?q=demo.Echo&m=Add", goodArgs)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "5") {
		t.Fatalf("Add status = %d body=%q", rec.Code, rec.Body.String())
	}
}

func TestAdminDoBodyLimit(t *testing.T) {
	s := newTestServ()
	handler := newAdminMux(s, AdminOptions{MaxBodyBytes: 8})
	rec := doBody(t, handler, "POST", "/ko/rpc/do?q=demo.Echo&m=Boomy", []byte(`{"a":"too-big-body"}`))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("body limit status = %d, want 413", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("413 Content-Type = %q", ct)
	}
}

func TestAdminMuxNilServ(t *testing.T) {
	handler := newAdminMux(nil, AdminOptions{})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("nil serv index status = %d", rec.Code)
	}
}

func TestTemplatesCompiled(t *testing.T) {
	if indexTpl == nil || listTpl == nil || interfaceTpl == nil {
		t.Fatal("templates must be precompiled")
	}
}

func TestProbeMux(t *testing.T) {
	opts := ProbeOptions{Token: "metrics-token"}
	handler := newProbeMux(opts)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("healthz nil handler = %d %q", rec.Code, rec.Body.String())
	}

	opts.Health = func() bool { return false }
	opts.Ready = func() bool { return true }
	handler = newProbeMux(opts)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("healthz false = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("readyz true = %d", rec.Code)
	}

	opts.Ready = func() bool { return false }
	handler = newProbeMux(opts)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz false = %d", rec.Code)
	}

	// Metrics requires token, probes are exempt.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("metrics no token = %d, want 401", rec.Code)
	}
	req := httptest.NewRequest("GET", "/metrics", nil)
	req.Header.Set("Authorization", "Bearer metrics-token")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics with token = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("metrics Content-Type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "kom_requests_total") {
		t.Fatalf("metrics body missing counter: %q", rec.Body.String())
	}

	// Custom metrics handler is used when provided.
	opts.Metrics = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "custom_metric 1")
	})
	opts.Token = ""
	handler = newProbeMux(opts)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Body.String() != "custom_metric 1" {
		t.Fatalf("custom metrics body = %q", rec.Body.String())
	}
}

func TestStartAdminAndProbeShutdownIdempotent(t *testing.T) {
	s := newTestServ()
	srv, err := StartAdmin(s, AdminOptions{Host: "127.0.0.1", Port: 0, Token: "t"})
	if err != nil {
		t.Fatalf("StartAdmin error: %v", err)
	}
	if srv == nil || srv.ReadTimeout != defaultReadTimeout || srv.WriteTimeout != defaultWriteTimeout || srv.IdleTimeout != defaultIdleTimeout {
		t.Fatalf("StartAdmin timeouts not configured: %#v", srv)
	}

	probe, err := StartProbe(ProbeOptions{Host: "127.0.0.1", Port: 0, Token: "t", ReadTimeout: -1})
	if err != nil {
		t.Fatalf("StartProbe error: %v", err)
	}
	if probe == nil {
		t.Fatal("StartProbe returned nil server")
	}

	if err := Shutdown(); err != nil {
		t.Fatalf("Shutdown error: %v", err)
	}
	if err := Shutdown(); err != nil {
		t.Fatalf("second Shutdown error: %v", err)
	}
}

func TestStartAdminInvalidPort(t *testing.T) {
	if _, err := StartAdmin(newTestServ(), AdminOptions{Host: "127.0.0.1", Port: -1}); err == nil {
		t.Fatal("expected listen error")
	}
	if _, err := StartProbe(ProbeOptions{Host: "127.0.0.1", Port: -1}); err == nil {
		t.Fatal("expected probe listen error")
	}
}

func freeAdminPort(t *testing.T) int {
	t.Helper()
	for i := 0; i < 20; i++ {
		lis, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		port := lis.Addr().(*net.TCPAddr).Port
		_ = lis.Close()
		if port > adminPortOffset {
			return port
		}
	}
	t.Fatal("failed to find suitable port")
	return 0
}

func TestRunWrapper(t *testing.T) {
	port := freeAdminPort(t)
	t.Setenv("SERV_PORT", strconv.Itoa(port-adminPortOffset))
	s := newTestServ()
	Run(s)
	t.Cleanup(func() { _ = Shutdown() })

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("admin status = %d", resp.StatusCode)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("admin server did not start")
}

func TestAuthHelper(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	if !checkAdminToken(req, "") {
		t.Fatal("empty token should allow")
	}
	if checkAdminToken(req, "tok") {
		t.Fatal("missing header should reject")
	}
	req.Header.Set("Authorization", "Basic tok")
	if checkAdminToken(req, "tok") {
		t.Fatal("basic auth should reject")
	}
	req.Header.Set("Authorization", "Bearer wrong")
	if checkAdminToken(req, "tok") {
		t.Fatal("wrong bearer should reject")
	}
	req.Header.Set("Authorization", "Bearer tok")
	if !checkAdminToken(req, "tok") {
		t.Fatal("correct bearer should allow")
	}
	req.Header.Set("X-Admin-Token", "tok")
	req.Header.Set("Authorization", "")
	if !checkAdminToken(req, "tok") {
		t.Fatal("correct x-admin-token should allow")
	}
}

func TestWriteHelpersAndRecover(t *testing.T) {
	rec := httptest.NewRecorder()
	writeText(rec, http.StatusBadRequest, "bad")
	if rec.Code != http.StatusBadRequest || rec.Header().Get("Content-Type") != "text/plain" {
		t.Fatalf("writeText = %d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}

	rec = httptest.NewRecorder()
	wrapped := withRecover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(errors.New("panic"))
	}))
	wrapped.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("recover status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	renderTemplate(rec, indexTpl, &Serv{Version: "x"})
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/html" {
		t.Fatalf("renderTemplate = %d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
}
