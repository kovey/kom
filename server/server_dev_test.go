package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kovey/cli-go/v2/app"
	"github.com/kovey/debug-go/debug"
	"github.com/kovey/discovery/etcd"
	"github.com/kovey/discovery/krpc"
	"github.com/kovey/kom/service"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

type devMockApp struct {
	name     string
	ctx      context.Context
	children []func(app.AppInterface)
}

func (m *devMockApp) Flag(string, any, app.Type, string, ...string)     {}
func (m *devMockApp) FlagLong(string, any, app.Type, string, ...string) {}
func (m *devMockApp) FlagNonValueLong(string, string, ...string)        {}
func (m *devMockApp) FlagNonValue(string, string, ...string)            {}
func (m *devMockApp) FlagArg(string, string, ...string)                 {}
func (m *devMockApp) Get(...string) (*app.Flag, error) {
	return nil, errors.New("not implemented")
}
func (m *devMockApp) Arg(int, app.Type) (*app.Flag, error) {
	return nil, errors.New("not implemented")
}
func (m *devMockApp) Context() context.Context {
	if m.ctx != nil {
		return m.ctx
	}
	return context.Background()
}
func (m *devMockApp) RunChild(call func(app.AppInterface)) { m.children = append(m.children, call) }
func (m *devMockApp) UsageWhenErr()                        {}
func (m *devMockApp) CleanCommandLineWith(app.CleanFlag)   {}
func (m *devMockApp) Name() string {
	if m.name == "" {
		return "devmock"
	}
	return m.name
}
func (m *devMockApp) SetDebugLevel(debug.DebugType) {}

func devFreePorts(t *testing.T, count int) []int {
	t.Helper()
	listeners := make([]net.Listener, 0, count)
	ports := make([]int, 0, count)
	for i := 0; i < count; i++ {
		lis, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		listeners = append(listeners, lis)
		ports = append(ports, lis.Addr().(*net.TCPAddr).Port)
	}
	for _, lis := range listeners {
		_ = lis.Close()
	}
	return ports
}

func devFreePort(t *testing.T) int {
	t.Helper()
	return devFreePorts(t, 1)[0]
}

func TestDevStartBindError(t *testing.T) {
	devClearEnv(t)
	oldDereg, oldGraceful := deregisterCenter, gracefulStop
	defer func() {
		deregisterCenter = oldDereg
		gracefulStop = oldGraceful
	}()
	deregisterCenter = func() error { return nil }
	gracefulStop = func(time.Duration) {}

	s := newServer(nil)
	s.cfg = &serverConfig{Host: "127.0.0.1", Port: -1, ShutdownTimeout: time.Second}
	if err := s.start(&devMockApp{}); err == nil {
		t.Fatal("bind error expected")
	}
}

func TestDevStartOnBeforeError(t *testing.T) {
	devClearEnv(t)
	order := &devOrder{}
	oldDereg, oldGraceful := deregisterCenter, gracefulStop
	defer func() {
		deregisterCenter = oldDereg
		gracefulStop = oldGraceful
	}()
	deregisterCenter = func() error {
		order.add("deregister")
		return nil
	}
	gracefulStop = func(time.Duration) { order.add("graceful") }

	boom := errors.New("before boom")
	s := newServer(&devEvent{order: order, beforeErr: boom})
	s.cfg = &serverConfig{Host: "127.0.0.1", Port: devFreePort(t), ShutdownTimeout: time.Second}
	err := s.start(&devMockApp{})
	if !errors.Is(err, boom) {
		t.Fatalf("start err = %v, want before boom", err)
	}
	if order.index("onshutdown") < 0 {
		t.Fatalf("shutdown hook not called on error path: %v", order.list())
	}
}

func TestDevStartOnAfterError(t *testing.T) {
	devClearEnv(t)
	order := &devOrder{}
	oldDereg, oldGraceful := deregisterCenter, gracefulStop
	defer func() {
		deregisterCenter = oldDereg
		gracefulStop = oldGraceful
	}()
	deregisterCenter = func() error {
		order.add("deregister")
		return nil
	}
	gracefulStop = func(time.Duration) { order.add("graceful") }

	boom := errors.New("after boom")
	s := newServer(&devEvent{order: order, afterErr: boom})
	s.cfg = &serverConfig{Host: "127.0.0.1", Port: devFreePort(t), ShutdownTimeout: time.Second}
	err := s.start(&devMockApp{})
	if !errors.Is(err, boom) {
		t.Fatalf("start err = %v, want after boom", err)
	}
	if order.index("before") < 0 || order.index("after") < 0 || order.index("run") >= 0 {
		t.Fatalf("lifecycle order = %v", order.list())
	}
}

func TestDevStartHTTPErrorCleanup(t *testing.T) {
	devClearEnv(t)
	order := &devOrder{}
	oldDereg, oldGraceful := deregisterCenter, gracefulStop
	defer func() {
		deregisterCenter = oldDereg
		gracefulStop = oldGraceful
	}()
	deregisterCenter = func() error { return nil }
	gracefulStop = func(time.Duration) { order.add("graceful") }

	s := newServer(&devEvent{order: order})
	s.cfg = &serverConfig{Host: "127.0.0.1", Port: devFreePort(t), PprofOpen: true, PprofHost: "127.0.0.1", PprofPort: -1, ShutdownTimeout: time.Second}
	if err := s.start(&devMockApp{}); err == nil {
		t.Fatal("pprof error expected")
	}
	if order.index("graceful") < 0 {
		t.Fatalf("shutdown not called after http start error: %v", order.list())
	}
}

func TestDevFullStartIntegration(t *testing.T) {
	devClearEnv(t)
	ports := devFreePorts(t, 4)
	port, pprofPort, adminPort, metricsPort := ports[0], ports[1], ports[2], ports[3]
	t.Setenv("SERV_HOST", "127.0.0.1")
	t.Setenv("SERV_PORT", fmt.Sprintf("%d", port))
	t.Setenv("APP_ETCD_OPEN", "true")
	t.Setenv("ETCD_ENDPOINTS", "127.0.0.1:2379")
	t.Setenv("ETCD_TIMEOUT", "1")
	t.Setenv("APP_PPROF_OPEN", "true")
	t.Setenv("APP_PPROF_HOST", "127.0.0.1")
	t.Setenv("APP_PPROF_PORT", fmt.Sprintf("%d", pprofPort))
	t.Setenv("APP_TEST_OPEN", "true")
	t.Setenv("APP_TEST_HOST", "127.0.0.1")
	t.Setenv("APP_TEST_PORT", fmt.Sprintf("%d", adminPort))
	t.Setenv("APP_ADMIN_TOKEN", "dev-admin-token")
	t.Setenv("SERV_METRICS_OPEN", "true")
	t.Setenv("SERV_METRICS_HOST", "127.0.0.1")
	t.Setenv("SERV_METRICS_PORT", fmt.Sprintf("%d", metricsPort))
	t.Setenv("SERV_REFLECTION_OPEN", "true")
	t.Setenv("SERV_SHUTDOWN_TIMEOUT", "2")

	order := &devOrder{}
	oldRegister, oldDereg, oldGraceful := registerCenter, deregisterCenter, gracefulStop
	defer func() {
		registerCenter = oldRegister
		deregisterCenter = oldDereg
		gracefulStop = oldGraceful
	}()

	var dialOK bool
	registerCenter = func(conf etcd.Config, ttl int64, local *krpc.Local) error {
		order.add("register")
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 500*time.Millisecond)
		if err != nil {
			order.add("register-dial-failed")
			return err
		}
		dialOK = true
		_ = conn.Close()
		return nil
	}
	deregisterCenter = func() error {
		order.add("deregister")
		return nil
	}
	gracefulStop = func(timeout time.Duration) {
		order.add("graceful")
		service.GracefulStop(timeout)
	}

	ev := &devEvent{order: order, version: "v-int", author: "dev"}
	s := newServer(ev)
	cli := app.New("devapp", app.WithoutEnv())
	cli.SetServ(s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		runDone <- cli.RunContext(ctx, []string{"start"})
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if s.Ready(nil) == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server not ready, order=%v", order.list())
		}
		time.Sleep(10 * time.Millisecond)
	}

	if !dialOK {
		t.Fatal("registerCenter called before listener was dialable")
	}
	if order.index("before") < 0 || order.index("register") < 0 || order.index("after") < 0 || order.index("run") < 0 {
		t.Fatalf("start order = %v", order.list())
	}
	if !(order.index("before") < order.index("register") && order.index("register") < order.index("after") && order.index("after") < order.index("run")) {
		t.Fatalf("unexpected startup order: %v", order.list())
	}

	// gRPC health check.
	conn, err := grpc.NewClient(fmt.Sprintf("passthrough:///127.0.0.1:%d", port),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc client error: %v", err)
	}
	defer conn.Close()
	healthClient := healthpb.NewHealthClient(conn)
	healthDeadline := time.Now().Add(3 * time.Second)
	for {
		checkCtx, checkCancel := context.WithTimeout(context.Background(), time.Second)
		resp, err := healthClient.Check(checkCtx, &healthpb.HealthCheckRequest{})
		checkCancel()
		if err == nil && resp.Status == healthpb.HealthCheckResponse_SERVING {
			break
		}
		if time.Now().After(healthDeadline) {
			t.Fatalf("grpc health not serving: resp=%v err=%v", resp, err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Admin console with token.
	adminReq, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/", adminPort), nil)
	adminReq.Header.Set("Authorization", "Bearer dev-admin-token")
	adminResp, err := http.DefaultClient.Do(adminReq)
	if err != nil {
		t.Fatalf("admin request error: %v", err)
	}
	_ = adminResp.Body.Close()
	if adminResp.StatusCode != http.StatusOK {
		t.Fatalf("admin status = %d", adminResp.StatusCode)
	}

	// Probe endpoints.
	for _, path := range []string{"/healthz", "/readyz"} {
		resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d%s", metricsPort, path))
		if err != nil {
			t.Fatalf("probe %s error: %v", path, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("probe %s status = %d", path, resp.StatusCode)
		}
	}
	metricsReq, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/metrics", metricsPort), nil)
	metricsReq.Header.Set("X-Admin-Token", "dev-admin-token")
	metricsResp, err := http.DefaultClient.Do(metricsReq)
	if err != nil {
		t.Fatalf("metrics request error: %v", err)
	}
	metricsBody, _ := io.ReadAll(metricsResp.Body)
	_ = metricsResp.Body.Close()
	if metricsResp.StatusCode != http.StatusOK || !strings.Contains(string(metricsBody), "kom_requests_total") {
		t.Fatalf("metrics status=%d body=%q", metricsResp.StatusCode, string(metricsBody))
	}

	// pprof endpoint with token.
	pprofReq, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/debug/pprof/", pprofPort), nil)
	pprofReq.Header.Set("X-Admin-Token", "dev-admin-token")
	pprofResp, err := http.DefaultClient.Do(pprofReq)
	if err != nil {
		t.Fatalf("pprof request error: %v", err)
	}
	_ = pprofResp.Body.Close()
	if pprofResp.StatusCode != http.StatusOK {
		t.Fatalf("pprof status = %d", pprofResp.StatusCode)
	}

	// Cancel and wait for shutdown.
	cancel()
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("RunContext returned error: %v", err)
		}
	case <-time.After(6 * time.Second):
		t.Fatalf("RunContext did not return, order=%v", order.list())
	}

	items := order.list()
	if order.count("onshutdown") != 1 {
		t.Fatalf("OnShutdown calls = %d, order=%v", order.count("onshutdown"), items)
	}
	if !(order.index("deregister") >= 0 && order.index("deregister") < order.index("graceful") && order.index("graceful") < order.index("onshutdown")) {
		t.Fatalf("shutdown order = %v", items)
	}
	if err := s.Ready(nil); err == nil {
		t.Fatal("Ready should error after shutdown")
	}
	if err := s.Health(nil); err == nil {
		t.Fatal("Health should error after shutdown")
	}
	_ = fmt.Sprintf("")
}
