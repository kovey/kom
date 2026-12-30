package service

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kovey/discovery/etcd"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type devEcho interface {
	Ping(context.Context, *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error)
}

type devEchoServer struct {
	name    string
	entered chan struct{}
	release chan struct{}
}

func (s *devEchoServer) Ping(ctx context.Context, req *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	if s.entered != nil {
		close(s.entered)
	}
	if s.release != nil {
		<-s.release
	}
	return &healthpb.HealthCheckResponse{Status: healthpb.HealthCheckResponse_SERVING}, nil
}

func (s *devEchoServer) Desc() *grpc.ServiceDesc {
	name := s.name
	if name == "" {
		name = "dev.Echo"
	}
	return &grpc.ServiceDesc{
		ServiceName: name,
		HandlerType: (*devEcho)(nil),
		Methods:     []grpc.MethodDesc{{MethodName: "Ping", Handler: devPingHandler}},
		Metadata:    "dev.proto",
	}
}

func devPingHandler(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
	in := &healthpb.HealthCheckRequest{}
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(devEcho).Ping(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: srv, FullMethod: "/dev.Echo/Ping"}
	handler := func(ctx context.Context, req any) (any, error) {
		return srv.(devEcho).Ping(ctx, req.(*healthpb.HealthCheckRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func devWaitFor(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", msg)
}

func devServeServer(t *testing.T, opts Options, svrs ...ServiceInterface) (string, *grpc.Server, func()) {
	t.Helper()
	resetForTest()
	Init(opts)
	for _, sv := range svrs {
		Register(sv)
	}
	lis, err := Bind("127.0.0.1", 0)
	if err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- Serve(lis)
	}()
	devWaitFor(t, 2*time.Second, Serving, "server serving")

	cleanup := func() {
		GracefulStop(time.Second)
		select {
		case err := <-errCh:
			if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
				t.Errorf("Serve returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Errorf("Serve did not return after GracefulStop")
		}
		resetForTest()
	}
	return lis.Addr().String(), serv, cleanup
}

func devDial(t *testing.T, addr string, opts ...grpc.DialOption) *grpc.ClientConn {
	t.Helper()
	all := append([]grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}, opts...)
	conn, err := grpc.NewClient("passthrough:///"+addr, all...)
	if err != nil {
		t.Fatalf("NewClient error: %v", err)
	}
	return conn
}

func TestDevServiceLifecycleAndHealth(t *testing.T) {
	resetForTest()
	defer resetForTest()

	Init(Options{Reflection: true})
	statusBefore, err := healthSrv.Check(context.Background(), &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("health check before serve error: %v", err)
	}
	if statusBefore.Status != healthpb.HealthCheckResponse_NOT_SERVING {
		t.Fatalf("status before serve = %v, want NOT_SERVING", statusBefore.Status)
	}
	if Serving() {
		t.Fatal("Serving should be false before Serve")
	}

	// Register after Init, before Serve.
	Register(&devEchoServer{})
	info := serv.GetServiceInfo()
	if _, ok := info["dev.Echo"]; !ok {
		t.Fatalf("dev.Echo not registered after Init: %v", info)
	}
	if !devHasReflection(info) {
		t.Fatalf("reflection service not registered: %v", info)
	}

	lis, err := Bind("127.0.0.1", 0)
	if err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	errCh := make(chan error, 1)
	go func() { errCh <- Serve(lis) }()
	devWaitFor(t, 2*time.Second, Serving, "serving")

	conn := devDial(t, lis.Addr().String())
	defer conn.Close()
	healthClient := healthpb.NewHealthClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	resp, err := healthClient.Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("grpc health Check error: %v", err)
	}
	if resp.Status != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("grpc health = %v, want SERVING", resp.Status)
	}

	var pingResp healthpb.HealthCheckResponse
	if err := conn.Invoke(ctx, "/dev.Echo/Ping", &healthpb.HealthCheckRequest{}, &pingResp); err != nil {
		t.Fatalf("Ping invoke error: %v", err)
	}

	// Registering after Serve must not panic and must be ignored.
	before := len(svs.svs)
	Register(&devEchoServer{})
	if len(svs.svs) != before {
		t.Fatalf("Register after Serve appended service: %d -> %d", before, len(svs.svs))
	}

	GracefulStop(time.Second)
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Fatalf("Serve error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not return")
	}
	if Serving() {
		t.Fatal("Serving should be false after GracefulStop")
	}
	statusAfter, err := healthSrv.Check(context.Background(), &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("health check after stop error: %v", err)
	}
	if statusAfter.Status != healthpb.HealthCheckResponse_NOT_SERVING {
		t.Fatalf("status after stop = %v, want NOT_SERVING", statusAfter.Status)
	}

	// Repeated GracefulStop and Stop are safe.
	GracefulStop(time.Second)
	Stop()
	Stop()
}

func devHasReflection(info map[string]grpc.ServiceInfo) bool {
	for name := range info {
		if strings.Contains(name, "reflection") {
			return true
		}
	}
	return false
}

func TestDevReflectionDisabled(t *testing.T) {
	resetForTest()
	defer resetForTest()
	Init(Options{})
	info := serv.GetServiceInfo()
	if devHasReflection(info) {
		t.Fatalf("reflection registered while disabled: %v", info)
	}
	if _, ok := info["grpc.health.v1.Health"]; !ok {
		t.Fatalf("health service missing: %v", info)
	}
	if healthSrv == nil {
		t.Fatal("healthSrv nil")
	}
	// Serve with nil listener returns error.
	if err := Serve(nil); err == nil {
		t.Fatal("Serve(nil) should error")
	}
}

func TestDevInitRegisterQueuedAndOptions(t *testing.T) {
	resetForTest()
	defer resetForTest()
	Register(&devEchoServer{})
	Init(Options{RequestTimeout: -1, MaxRecvMsgSize: -1, MaxSendMsgSize: -1, LogMaxBody: -1})
	info := serv.GetServiceInfo()
	if _, ok := info["dev.Echo"]; !ok {
		t.Fatalf("queued service not registered: %v", info)
	}
	opts := getOptions()
	if opts.Version != "dev" || opts.RequestTimeout != defaultRequestTimeout || opts.MaxRecvMsgSize != defaultMaxMsgSize || opts.LogMaxBody != defaultLogMaxBody {
		t.Fatalf("normalized options = %+v", opts)
	}
	Register(nil)
	Register(&devNilDesc{})
}

type devNilDesc struct{}

func (d *devNilDesc) Desc() *grpc.ServiceDesc { return nil }

func TestDevServeWithoutInit(t *testing.T) {
	resetForTest()
	defer resetForTest()
	if err := Serve(nil); err == nil {
		t.Fatal("Serve without Init should error")
	}
	if err := Listen("127.0.0.1", -1); err == nil {
		t.Fatal("Listen invalid port should error")
	}
	if _, err := Bind("127.0.0.1", -1); err == nil {
		t.Fatal("Bind invalid port should error")
	}
	Stop()
	GracefulStop(time.Second)
	Shutdown()
}

func TestDevShutdownIdempotent(t *testing.T) {
	resetForTest()
	defer resetForTest()

	if err := Shutdown(); err != nil {
		t.Fatalf("Shutdown before register = %v", err)
	}
	if err := RegisterToCenter(etcd.Config{}, 10, nil); err == nil {
		t.Fatal("RegisterToCenter nil local should error")
	}

	old := registerShutdown
	calls := 0
	registerShutdown = func() { calls++ }
	defer func() { registerShutdown = old }()

	stateMu.Lock()
	registered = true
	deregistered = false
	stateMu.Unlock()

	if err := Shutdown(); err != nil {
		t.Fatalf("Shutdown error: %v", err)
	}
	if err := Shutdown(); err != nil {
		t.Fatalf("second Shutdown error: %v", err)
	}
	if calls != 1 {
		t.Fatalf("registerShutdown calls = %d, want 1", calls)
	}
}

func TestDevBaseAndOpenTracing(t *testing.T) {
	desc := &grpc.ServiceDesc{ServiceName: "base"}
	base := NewBase(desc)
	if base.Desc() != desc {
		t.Fatal("Base.Desc mismatch")
	}
	if Tests() == nil {
		t.Fatal("Tests() nil")
	}
	OpenTracing("On")
	if !grpc.EnableTracing {
		t.Fatal("EnableTracing should be true")
	}
	OpenTracing("Off")
	if grpc.EnableTracing {
		t.Fatal("EnableTracing should be false")
	}
}

type devTLSBundle struct {
	server *tls.Config
	client *tls.Config
	plain  *tls.Config
}

func devGenerateTLS(t *testing.T) *devTLSBundle {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("ca key: %v", err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "dev-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("ca cert: %v", err)
	}
	caCert, _ := x509.ParseCertificate(caDER)
	pool := x509.NewCertPool()
	pool.AddCert(caCert)

	serverCert := devIssueCert(t, caCert, caKey, big.NewInt(2), "server", []string{"test.local"}, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth})
	clientCert := devIssueCert(t, caCert, caKey, big.NewInt(3), "client", nil, []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth})

	return &devTLSBundle{
		server: &tls.Config{
			Certificates: []tls.Certificate{serverCert},
			ClientCAs:    pool,
			ClientAuth:   tls.RequireAndVerifyClientCert,
			MinVersion:   tls.VersionTLS12,
		},
		client: &tls.Config{
			RootCAs:      pool,
			Certificates: []tls.Certificate{clientCert},
			ServerName:   "test.local",
			MinVersion:   tls.VersionTLS12,
		},
		plain: &tls.Config{
			RootCAs:    pool,
			ServerName: "test.local",
			MinVersion: tls.VersionTLS12,
		},
	}
}

func devIssueCert(t *testing.T, ca *x509.Certificate, caKey *ecdsa.PrivateKey, serial *big.Int, cn string, dns []string, usages []x509.ExtKeyUsage) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  usages,
		DNSNames:     dns,
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatalf("issue cert: %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func TestDevTLSAndMTLS(t *testing.T) {
	bundle := devGenerateTLS(t)
	addr, _, cleanup := devServeServer(t, Options{TLS: bundle.server}, &devEchoServer{})
	defer cleanup()

	// TLS with client certificate succeeds.
	tlsConn, err := grpc.NewClient("passthrough:///"+addr,
		grpc.WithTransportCredentials(credentials.NewTLS(bundle.client)))
	if err != nil {
		t.Fatalf("NewClient tls: %v", err)
	}
	defer tlsConn.Close()
	devWaitFor(t, 2*time.Second, func() bool {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		_, err := healthpb.NewHealthClient(tlsConn).Check(ctx, &healthpb.HealthCheckRequest{})
		return err == nil
	}, "tls health check")

	// TLS without client certificate fails (mTLS).
	noCertConn, err := grpc.NewClient("passthrough:///"+addr,
		grpc.WithTransportCredentials(credentials.NewTLS(bundle.plain)))
	if err != nil {
		t.Fatalf("NewClient noCert: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_, err = healthpb.NewHealthClient(noCertConn).Check(ctx, &healthpb.HealthCheckRequest{})
	cancel()
	_ = noCertConn.Close()
	if err == nil {
		t.Fatal("mTLS without client cert should fail")
	}

	// Plaintext fails.
	plainConn := devDial(t, addr)
	defer plainConn.Close()
	ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
	_, err = healthpb.NewHealthClient(plainConn).Check(ctx, &healthpb.HealthCheckRequest{})
	cancel()
	if err == nil {
		t.Fatal("plaintext connection to TLS server should fail")
	}
}

func TestDevAuthInflightAndRateLimitIntegration(t *testing.T) {
	echo := &devEchoServer{entered: make(chan struct{}), release: make(chan struct{})}
	addr, _, cleanup := devServeServer(t, Options{AuthToken: "dev-token", MaxInflight: 1}, echo)

	conn := devDial(t, addr)
	defer conn.Close()

	// Health is exempt from auth.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{}); err != nil {
		t.Fatalf("health check should bypass auth: %v", err)
	}

	// Wrong token returns Unauthenticated.
	badCtx, badCancel := context.WithTimeout(context.Background(), 2*time.Second)
	badCtx = metadata.AppendToOutgoingContext(badCtx, "authorization", "Bearer wrong")
	var pingResp healthpb.HealthCheckResponse
	err := conn.Invoke(badCtx, "/dev.Echo/Ping", &healthpb.HealthCheckRequest{}, &pingResp)
	badCancel()
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("wrong token code = %v, want Unauthenticated", status.Code(err))
	}

	// First valid request holds inflight slot.
	firstDone := make(chan error, 1)
	go func() {
		firstCtx, firstCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer firstCancel()
		firstCtx = metadata.AppendToOutgoingContext(firstCtx, "x-api-token", "dev-token")
		var resp healthpb.HealthCheckResponse
		firstDone <- conn.Invoke(firstCtx, "/dev.Echo/Ping", &healthpb.HealthCheckRequest{}, &resp)
	}()
	select {
	case <-echo.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first request did not enter handler")
	}

	secondCtx, secondCancel := context.WithTimeout(context.Background(), 2*time.Second)
	secondCtx = metadata.AppendToOutgoingContext(secondCtx, "x-api-token", "dev-token")
	var secondResp healthpb.HealthCheckResponse
	err = conn.Invoke(secondCtx, "/dev.Echo/Ping", &healthpb.HealthCheckRequest{}, &secondResp)
	secondCancel()
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("second concurrent request code = %v, want ResourceExhausted", status.Code(err))
	}

	close(echo.release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first request error: %v", err)
	}
	_ = conn.Close()
	cleanup()

	// Rate limit integration.
	rateAddr, _, rateCleanup := devServeServer(t, Options{RateLimitQPS: 0.001}, &devEchoServer{})
	defer rateCleanup()
	rateConn := devDial(t, rateAddr)
	defer rateConn.Close()
	rateCtx, rateCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer rateCancel()
	var rateResp healthpb.HealthCheckResponse
	if err := rateConn.Invoke(rateCtx, "/dev.Echo/Ping", &healthpb.HealthCheckRequest{}, &rateResp); err != nil {
		t.Fatalf("first rate-limited request error: %v", err)
	}
	err = rateConn.Invoke(rateCtx, "/dev.Echo/Ping", &healthpb.HealthCheckRequest{}, &rateResp)
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("second rate-limited request code = %v, want ResourceExhausted", status.Code(err))
	}
}

func TestDevGracefulStopTimeout(t *testing.T) {
	resetForTest()
	defer resetForTest()

	Init(Options{RequestTimeout: 0})
	echo := &devEchoServer{entered: make(chan struct{}), release: make(chan struct{})}
	Register(echo)
	lis, err := Bind("127.0.0.1", 0)
	if err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	errCh := make(chan error, 1)
	go func() { errCh <- Serve(lis) }()
	devWaitFor(t, 2*time.Second, Serving, "serving")

	conn := devDial(t, lis.Addr().String())
	invokeDone := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var resp healthpb.HealthCheckResponse
		invokeDone <- conn.Invoke(ctx, "/dev.Echo/Ping", &healthpb.HealthCheckRequest{}, &resp)
	}()
	select {
	case <-echo.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not start")
	}

	begin := time.Now()
	GracefulStop(50 * time.Millisecond)
	elapsed := time.Since(begin)
	if elapsed < 30*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("GracefulStop timeout elapsed = %s", elapsed)
	}

	close(echo.release)
	select {
	case <-invokeDone:
	case <-time.After(2 * time.Second):
		t.Fatal("blocked invoke did not finish")
	}
	_ = conn.Close()
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Fatalf("Serve error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not return after timeout stop")
	}
	GracefulStop(0)
}

func TestDevConcurrentRegister(t *testing.T) {
	resetForTest()
	defer resetForTest()
	Init(Options{})
	defer Stop()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			Register(&devEchoServer{name: "dev.Concurrent" + string(rune('A'+i))})
			_ = Tests()
		}(i)
	}
	wg.Wait()
}
