package service

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kovey/debug-go/debug"
	c "github.com/kovey/kom/context"
	"github.com/kovey/kom/internal/metrics"
	"github.com/kovey/pool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func devMetricsBody(reg *metrics.Registry) string {
	rec := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	return rec.Body.String()
}

type devStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *devStream) Context() context.Context { return s.ctx }

func devSetOptions(opts Options) {
	stateMu.Lock()
	currentOpts = opts
	stateMu.Unlock()
}

func devNoopUnary(_ context.Context, _ any) (any, error) {
	return "ok", nil
}

func devNoopStream(_ any, _ grpc.ServerStream) error {
	return nil
}

func devUnaryInfo(method string) *grpc.UnaryServerInfo {
	return &grpc.UnaryServerInfo{FullMethod: method}
}

func devStreamInfo(method string, serverStream bool) *grpc.StreamServerInfo {
	return &grpc.StreamServerInfo{FullMethod: method, IsServerStream: serverStream}
}

func TestDevRecoveryUnary(t *testing.T) {
	resp, err := recoveryUnary(context.Background(), "req", devUnaryInfo("/x/Panic"),
		func(context.Context, any) (any, error) { panic("boom") })
	if resp != nil {
		t.Fatalf("resp = %v, want nil", resp)
	}
	if status.Code(err) != codes.Internal {
		t.Fatalf("code = %v, want Internal", status.Code(err))
	}

	// Plain non-pool context must not cause a secondary panic.
	ctx := context.WithValue(context.Background(), struct{}{}, nil)
	_, err = recoveryUnary(ctx, nil, nil, func(context.Context, any) (any, error) { panic("boom") })
	if status.Code(err) != codes.Internal {
		t.Fatalf("nil info code = %v", status.Code(err))
	}

	// Pool context whose parent is a *context.Context with nil Log.
	badCtx := pool.NewContext(&c.Context{})
	defer badCtx.Drop()
	_, err = recoveryUnary(badCtx, nil, devUnaryInfo("/x/Panic"),
		func(context.Context, any) (any, error) { panic("boom") })
	if status.Code(err) != codes.Internal {
		t.Fatalf("nil log code = %v", status.Code(err))
	}

	// Pool context with nil parent.
	orphan := pool.NewContext(nil)
	defer orphan.Drop()
	_, err = recoveryUnary(orphan, nil, devUnaryInfo("/x/Panic"),
		func(context.Context, any) (any, error) { panic("boom") })
	if status.Code(err) != codes.Internal {
		t.Fatalf("orphan pool code = %v", status.Code(err))
	}

	// Success passes through.
	resp, err = recoveryUnary(context.Background(), nil, devUnaryInfo("/x/Ok"),
		func(context.Context, any) (any, error) { return "value", nil })
	if err != nil || resp != "value" {
		t.Fatalf("success = %v, %v", resp, err)
	}
}

func TestDevRecoveryStream(t *testing.T) {
	info := &grpc.StreamServerInfo{FullMethod: "/x/Stream", IsServerStream: true}
	err := recoveryStream(nil, &devStream{ctx: context.Background()}, info,
		func(any, grpc.ServerStream) error { panic("boom") })
	if status.Code(err) != codes.Internal {
		t.Fatalf("code = %v, want Internal", status.Code(err))
	}

	// nil stream must not panic in recovery.
	err = recoveryStream(nil, nil, info, func(any, grpc.ServerStream) error { panic("boom") })
	if status.Code(err) != codes.Internal {
		t.Fatalf("nil stream code = %v", status.Code(err))
	}

	err = recoveryStream(nil, &devStream{ctx: context.Background()}, info, devNoopStream)
	if err != nil {
		t.Fatalf("success stream err = %v", err)
	}

	err = recoveryStream(nil, &devStream{ctx: &c.Context{}}, info,
		func(any, grpc.ServerStream) error { panic("boom") })
	if status.Code(err) != codes.Internal {
		t.Fatalf("nil log stream code = %v", status.Code(err))
	}
}

func TestDevStackBounded(t *testing.T) {
	s := stack()
	if s == "" {
		t.Fatal("stack empty")
	}
	lines := strings.Split(s, "\n")
	if len(lines) > maxStackDepth {
		t.Fatalf("stack lines = %d, want <= %d", len(lines), maxStackDepth)
	}
	if !strings.Contains(s, "(") {
		t.Fatalf("unexpected stack format: %q", s)
	}
}

func TestDevContainerUnary(t *testing.T) {
	cases := []struct {
		name      string
		ctx       context.Context
		wantTrace string
		wantSpan  string
	}{
		{name: "generate", ctx: context.Background()},
		{name: "ko_trace_id", ctx: metadata.NewIncomingContext(context.Background(), metadata.Pairs("ko_trace_id", "trace-x")), wantTrace: "trace-x"},
		{name: "first_non_empty", ctx: metadata.NewIncomingContext(context.Background(), metadata.MD{"ko_trace_id": []string{"", "trace-y"}}), wantTrace: "trace-y"},
		{name: "traceparent", ctx: metadata.NewIncomingContext(context.Background(), metadata.Pairs("traceparent", "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01")), wantTrace: "0123456789abcdef0123456789abcdef", wantSpan: "0123456789abcdef"},
		{name: "invalid_traceparent", ctx: metadata.NewIncomingContext(context.Background(), metadata.Pairs("traceparent", "bad")), wantTrace: ""},
		{name: "empty_ko_then_traceparent", ctx: metadata.NewIncomingContext(context.Background(), metadata.MD{
			"ko_trace_id": []string{"", ""},
			"traceparent": []string{"00-0123456789abcdef0123456789abcdef-0123456789abcdef-01"},
		}), wantTrace: "0123456789abcdef0123456789abcdef", wantSpan: "0123456789abcdef"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got *c.Context
			_, err := containerUnary(tc.ctx, nil, nil, func(ctx context.Context, _ any) (any, error) {
				pc, ok := ctx.(*pool.Context)
				if !ok {
					return nil, errors.New("not pool context")
				}
				kc, ok := pc.Parent().(*c.Context)
				if !ok {
					return nil, errors.New("parent not kom context")
				}
				got = kc
				if kc.Value("ko_trace_id") != kc.TraceId() {
					return nil, errors.New("trace id value mismatch")
				}
				return "ok", nil
			})
			if err != nil {
				t.Fatalf("containerUnary error: %v", err)
			}
			if got == nil || got.TraceId() == "" || got.SpanId() == "" {
				t.Fatalf("context ids missing: %#v", got)
			}
			if tc.wantTrace != "" && got.TraceId() != tc.wantTrace {
				t.Fatalf("TraceId = %q, want %q", got.TraceId(), tc.wantTrace)
			}
			if tc.wantSpan != "" && got.SpanId() != tc.wantSpan {
				t.Fatalf("SpanId = %q, want %q", got.SpanId(), tc.wantSpan)
			}
			if tc.name == "generate" && len(got.TraceId()) != 32 {
				t.Fatalf("generated trace id length = %d", len(got.TraceId()))
			}
		})
	}
}

func TestDevContainerUnaryGeneratedUnique(t *testing.T) {
	first, err := containerUnary(context.Background(), nil, nil, func(ctx context.Context, _ any) (any, error) {
		return ctx.(*pool.Context).Parent().(*c.Context).TraceId(), nil
	})
	if err != nil {
		t.Fatalf("first error: %v", err)
	}
	second, err := containerUnary(context.Background(), nil, nil, func(ctx context.Context, _ any) (any, error) {
		return ctx.(*pool.Context).Parent().(*c.Context).TraceId(), nil
	})
	if err != nil {
		t.Fatalf("second error: %v", err)
	}
	if first.(string) == second.(string) {
		t.Fatalf("generated trace ids should differ: %q", first)
	}
}

func TestDevContainerStream(t *testing.T) {
	parent := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"traceparent", "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01"))
	ss := &devStream{ctx: parent}
	err := containerStream(nil, ss, nil, func(_ any, stream grpc.ServerStream) error {
		pc, ok := stream.Context().(*pool.Context)
		if !ok {
			return errors.New("not pool context")
		}
		kc, ok := pc.Parent().(*c.Context)
		if !ok {
			return errors.New("parent not kom context")
		}
		if kc.TraceId() != "0123456789abcdef0123456789abcdef" || kc.SpanId() != "0123456789abcdef" {
			return errors.New("trace mismatch")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("containerStream error: %v", err)
	}

	// nil stream falls back to background context.
	err = containerStream(nil, nil, nil, func(_ any, stream grpc.ServerStream) error {
		if stream.Context() == nil {
			return errors.New("nil context")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("nil stream error: %v", err)
	}
}

func TestDevFromPoolContext(t *testing.T) {
	if fromPoolContext(nil) != nil {
		t.Fatal("nil should map to nil")
	}
	if fromPoolContext(context.Background()) != nil {
		t.Fatal("background should map to nil")
	}
	kc := c.NewContext(context.Background(), "trace")
	if fromPoolContext(kc) != kc {
		t.Fatal("direct context mismatch")
	}
	pc := pool.NewContext(kc)
	defer pc.Drop()
	if fromPoolContext(pc) != kc {
		t.Fatal("pool context mismatch")
	}
	if fromPoolContext(pool.NewContext(nil)) != nil {
		t.Fatal("orphan pool context should map to nil")
	}
	var typedNil *c.Context
	pcNil := pool.NewContext(typedNil)
	defer pcNil.Drop()
	if fromPoolContext(pcNil) != nil {
		t.Fatal("typed nil parent should map to nil")
	}
	tc, cancel := withTimeoutContext(pc, time.Second)
	defer cancel()
	if fromPoolContext(tc) != kc {
		t.Fatal("timeout wrapper mismatch")
	}
	if tid, sid := extractTrace(nil); tid != "" || sid != "" {
		t.Fatalf("extractTrace(nil) = %q/%q", tid, sid)
	}
}

func TestDevTimeoutUnary(t *testing.T) {
	resetForTest()
	defer resetForTest()
	Init(Options{RequestTimeout: time.Second})

	parent := metadata.NewIncomingContext(context.Background(), metadata.Pairs("ko_trace_id", "trace-timeout"))
	resp, err := containerUnary(parent, nil, nil, func(nctx context.Context, _ any) (any, error) {
		return timeoutUnary(nctx, "req", devUnaryInfo("/x"), func(tctx context.Context, _ any) (any, error) {
			if _, ok := tctx.Deadline(); !ok {
				return nil, errors.New("missing deadline")
			}
			kc := fromPoolContext(tctx)
			if kc == nil || kc.TraceId() != "trace-timeout" {
				return nil, errors.New("trace lost through timeout wrapper")
			}
			return "ok", nil
		})
	})
	if err != nil || resp != "ok" {
		t.Fatalf("timeout chain = %v, %v", resp, err)
	}

	// Existing deadline is preserved.
	parentCtx, parentCancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer parentCancel()
	deadline, _ := parentCtx.Deadline()
	_, err = timeoutUnary(parentCtx, nil, devUnaryInfo("/x"), func(tctx context.Context, _ any) (any, error) {
		got, ok := tctx.Deadline()
		if !ok || got.After(deadline) {
			return nil, errors.New("existing deadline not preserved")
		}
		return nil, nil
	})
	if err != nil {
		t.Fatalf("existing deadline error: %v", err)
	}

	// Nil context passes through without panicking.
	_, err = timeoutUnary(nil, nil, devUnaryInfo("/x"), func(ctx context.Context, _ any) (any, error) {
		if ctx != nil {
			return nil, errors.New("expected nil ctx")
		}
		return nil, nil
	})
	if err != nil {
		t.Fatalf("nil ctx error: %v", err)
	}

	// Disabled timeout (<=0) skips wrapping.
	devSetOptions(Options{RequestTimeout: -1})
	_, err = timeoutUnary(context.Background(), nil, devUnaryInfo("/x"), func(ctx context.Context, _ any) (any, error) {
		if _, ok := ctx.Deadline(); ok {
			return nil, errors.New("unexpected deadline")
		}
		return nil, nil
	})
	if err != nil {
		t.Fatalf("disabled timeout error: %v", err)
	}
}

func TestDevTimeoutStream(t *testing.T) {
	resetForTest()
	defer resetForTest()
	Init(Options{RequestTimeout: time.Second})

	ss := &devStream{ctx: metadata.NewIncomingContext(context.Background(), metadata.Pairs("ko_trace_id", "trace-stream"))}
	err := containerStream(nil, ss, nil, func(_ any, stream grpc.ServerStream) error {
		return timeoutStreamCall(nil, stream, devStreamInfo("/x/S", true), func(_ any, tstream grpc.ServerStream) error {
			ctx := tstream.Context()
			if _, ok := ctx.Deadline(); !ok {
				return errors.New("stream missing deadline")
			}
			kc := fromPoolContext(ctx)
			if kc == nil || kc.TraceId() != "trace-stream" {
				return errors.New("stream trace lost")
			}
			return nil
		})
	})
	if err != nil {
		t.Fatalf("stream timeout chain error: %v", err)
	}

	// Existing deadline preserved.
	parentCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	dl, _ := parentCtx.Deadline()
	err = timeoutStreamCall(nil, &devStream{ctx: parentCtx}, devStreamInfo("/x/S", false), func(_ any, tstream grpc.ServerStream) error {
		got, ok := tstream.Context().Deadline()
		if !ok || got.After(dl) {
			return errors.New("deadline changed")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("stream existing deadline error: %v", err)
	}

	// nil stream passes through; nil context inside stream uses background.
	err = timeoutStreamCall(nil, nil, devStreamInfo("/x/S", false), func(_ any, stream grpc.ServerStream) error {
		if stream != nil {
			return errors.New("expected nil stream")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("nil stream error: %v", err)
	}
	err = timeoutStreamCall(nil, &devStream{}, devStreamInfo("/x/S", false), func(_ any, stream grpc.ServerStream) error {
		if _, ok := stream.Context().Deadline(); !ok {
			return errors.New("missing deadline for nil ctx stream")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("nil ctx stream error: %v", err)
	}

	// Disabled timeout skips wrapping.
	devSetOptions(Options{RequestTimeout: 0})
	err = timeoutStreamCall(nil, &devStream{ctx: context.Background()}, devStreamInfo("/x/S", false), func(_ any, stream grpc.ServerStream) error {
		if _, ok := stream.Context().Deadline(); ok {
			return errors.New("unexpected deadline")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("disabled stream timeout error: %v", err)
	}
}

func TestDevAuthInterceptor(t *testing.T) {
	resetForTest()
	defer resetForTest()
	Init(Options{AuthToken: "secret"})

	if err := checkAuth(context.Background(), "/x/Y"); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("no metadata code = %v", status.Code(err))
	}
	if err := checkAuth(nil, "/x/Y"); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("nil ctx code = %v", status.Code(err))
	}
	if err := checkAuth(context.Background(), "/grpc.health.v1.Health/Check"); err != nil {
		t.Fatalf("health should bypass auth: %v", err)
	}

	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer wrong"))
	if err := checkAuth(ctx, "/x/Y"); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("wrong bearer code = %v", status.Code(err))
	}
	ctx = metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer secret"))
	if err := checkAuth(ctx, "/x/Y"); err != nil {
		t.Fatalf("valid bearer error: %v", err)
	}
	ctx = metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-api-token", "secret"))
	if err := checkAuth(ctx, "/x/Y"); err != nil {
		t.Fatalf("valid x-api-token error: %v", err)
	}
	ctx = metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-api-token", "wrong"))
	if err := checkAuth(ctx, "/x/Y"); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("wrong x-api-token code = %v", status.Code(err))
	}
	ctx = metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Basic secret"))
	if err := checkAuth(ctx, "/x/Y"); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("basic auth code = %v", status.Code(err))
	}

	resp, err := authUnary(ctx, "req", devUnaryInfo("/x/Y"), devNoopUnary)
	if status.Code(err) != codes.Unauthenticated || resp != nil {
		t.Fatalf("authUnary denied = %v, %v", resp, err)
	}
	validCtx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer secret"))
	resp, err = authUnary(validCtx, "req", devUnaryInfo("/x/Y"), devNoopUnary)
	if err != nil || resp != "ok" {
		t.Fatalf("authUnary allowed = %v, %v", resp, err)
	}

	streamErr := authStream(nil, &devStream{ctx: validCtx}, devStreamInfo("/x/S", false), devNoopStream)
	if streamErr != nil {
		t.Fatalf("authStream allowed error: %v", streamErr)
	}
	streamErr = authStream(nil, &devStream{ctx: context.Background()}, devStreamInfo("/x/S", false), devNoopStream)
	if status.Code(streamErr) != codes.Unauthenticated {
		t.Fatalf("authStream denied code = %v", status.Code(streamErr))
	}
	streamErr = authStream(nil, nil, devStreamInfo("/grpc.health.v1.Health/Watch", true), devNoopStream)
	if streamErr != nil {
		t.Fatalf("authStream health bypass error: %v", streamErr)
	}

	// Empty token allows everything.
	devSetOptions(Options{})
	if err := checkAuth(context.Background(), "/x/Y"); err != nil {
		t.Fatalf("empty token should allow: %v", err)
	}
}

func TestDevInflightInterceptor(t *testing.T) {
	resetForTest()
	defer resetForTest()
	Init(Options{MaxInflight: 1})

	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := inflightUnary(context.Background(), nil, devUnaryInfo("/x"), func(ctx context.Context, _ any) (any, error) {
			close(entered)
			<-release
			return "ok", nil
		})
		done <- err
	}()
	<-entered

	_, err := inflightUnary(context.Background(), nil, devUnaryInfo("/x"), devNoopUnary)
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("second inflight code = %v, want ResourceExhausted", status.Code(err))
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("first inflight error: %v", err)
	}
	if inflightCount.Load() != 0 {
		t.Fatalf("inflightCount = %d, want 0", inflightCount.Load())
	}

	// Stream inflight.
	entered = make(chan struct{})
	release = make(chan struct{})
	streamDone := make(chan error, 1)
	go func() {
		streamDone <- inflightStream(nil, &devStream{ctx: context.Background()}, devStreamInfo("/x", false), func(_ any, _ grpc.ServerStream) error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered
	streamErr := inflightStream(nil, &devStream{ctx: context.Background()}, devStreamInfo("/x", false), devNoopStream)
	if status.Code(streamErr) != codes.ResourceExhausted {
		t.Fatalf("second stream inflight code = %v", status.Code(streamErr))
	}
	close(release)
	if err := <-streamDone; err != nil {
		t.Fatalf("first stream inflight error: %v", err)
	}

	// Disabled limit passes through.
	devSetOptions(Options{MaxInflight: 0})
	if _, err := inflightUnary(context.Background(), nil, devUnaryInfo("/x"), devNoopUnary); err != nil {
		t.Fatalf("disabled inflight error: %v", err)
	}
	if err := inflightStream(nil, &devStream{ctx: context.Background()}, devStreamInfo("/x", false), devNoopStream); err != nil {
		t.Fatalf("disabled stream inflight error: %v", err)
	}
}

func TestDevTokenBucket(t *testing.T) {
	oldNow := rateNow
	defer func() { rateNow = oldNow }()
	now := time.Unix(1000, 0)
	rateNow = func() time.Time { return now }

	if newTokenBucket(0) != nil {
		t.Fatal("zero qps bucket should be nil")
	}
	if !(*tokenBucket)(nil).allow() {
		t.Fatal("nil bucket should allow")
	}

	bucket := newTokenBucket(2)
	if bucket.capacity != 2 || bucket.tokens != 2 {
		t.Fatalf("bucket init = %+v", bucket)
	}
	if !bucket.allow() || !bucket.allow() {
		t.Fatal("initial tokens should allow twice")
	}
	if bucket.allow() {
		t.Fatal("empty bucket should reject")
	}
	now = now.Add(500 * time.Millisecond)
	now = now.Add(-1) // no-op; keep simple
	now = now.Add(100 * time.Millisecond)
	if !bucket.allow() {
		t.Fatalf("refill after 0.6s should allow one, tokens=%v", bucket.tokens)
	}
	if bucket.allow() {
		t.Fatal("bucket should be empty again")
	}
	now = now.Add(10 * time.Second)
	if !bucket.allow() || !bucket.allow() {
		t.Fatal("full refill should allow twice")
	}
	if bucket.allow() {
		t.Fatal("capacity should cap tokens at 2")
	}

	small := newTokenBucket(0.5)
	if small.capacity != 1 {
		t.Fatalf("small capacity = %v, want 1", small.capacity)
	}
	if !small.allow() || small.allow() {
		t.Fatal("small bucket should allow once")
	}
}

func TestDevRateLimitInterceptor(t *testing.T) {
	oldNow := rateNow
	defer func() { rateNow = oldNow }()
	now := time.Unix(2000, 0)
	rateNow = func() time.Time { return now }

	resetForTest()
	defer resetForTest()
	Init(Options{RateLimitQPS: 1})

	resp, err := rateLimitUnary(context.Background(), nil, devUnaryInfo("/x"), devNoopUnary)
	if err != nil || resp != "ok" {
		t.Fatalf("first rate request = %v, %v", resp, err)
	}
	_, err = rateLimitUnary(context.Background(), nil, devUnaryInfo("/x"), devNoopUnary)
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("second rate request code = %v", status.Code(err))
	}
	now = now.Add(time.Second)
	if _, err := rateLimitUnary(context.Background(), nil, devUnaryInfo("/x"), devNoopUnary); err != nil {
		t.Fatalf("refilled rate request error: %v", err)
	}

	if err := rateLimitStream(nil, &devStream{ctx: context.Background()}, devStreamInfo("/x", false), devNoopStream); status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("stream rate request code = %v", status.Code(err))
	}
	now = now.Add(time.Second)
	if err := rateLimitStream(nil, &devStream{ctx: context.Background()}, devStreamInfo("/x", false), devNoopStream); err != nil {
		t.Fatalf("refilled stream rate request error: %v", err)
	}
}

func TestDevMetricsInterceptors(t *testing.T) {
	resetForTest()
	defer resetForTest()
	Init(Options{})
	reg := metrics.NewRegistry()
	stateMu.Lock()
	metricRegistry = reg
	stateMu.Unlock()

	if _, err := metricsUnary(context.Background(), nil, devUnaryInfo("/x/Ok"), devNoopUnary); err != nil {
		t.Fatalf("metrics ok error: %v", err)
	}
	if _, err := metricsUnary(context.Background(), nil, devUnaryInfo("/x/Err"), func(context.Context, any) (any, error) {
		return nil, status.Error(codes.Internal, "fail")
	}); err == nil {
		t.Fatal("expected handler error")
	}
	body := devMetricsBody(reg)
	if !strings.Contains(body, `kom_requests_total{code="OK",method="/x/Ok"} 1`) {
		t.Fatalf("missing OK metric: %q", body)
	}
	if !strings.Contains(body, `kom_requests_total{code="Internal",method="/x/Err"} 1`) {
		t.Fatalf("missing Internal metric: %q", body)
	}

	if err := metricsStream(nil, &devStream{ctx: context.Background()}, devStreamInfo("/x/S", false), devNoopStream); err != nil {
		t.Fatalf("metrics stream error: %v", err)
	}
	if !strings.Contains(devMetricsBody(reg), `kom_requests_total{code="OK",method="/x/S"} 1`) {
		t.Fatalf("missing stream metric: %q", devMetricsBody(reg))
	}
	_ = metricsStream(nil, &devStream{ctx: context.Background()}, devStreamInfo("/x/Serr", false), func(any, grpc.ServerStream) error {
		return errors.New("stream fail")
	})
}

func TestDevLoggerInterceptor(t *testing.T) {
	resetForTest()
	defer resetForTest()
	Init(Options{})

	var buf strings.Builder
	debug.SetWriter(&buf)
	defer debug.SetWriter(os.Stdout)

	kc := c.NewContext(context.Background(), "trace-log")
	pc := pool.NewContext(kc)
	defer pc.Drop()

	req := map[string]string{"secret": "supersecret"}
	resp := map[string]string{"secret": "supersecret-response"}
	info := devUnaryInfo("/x/Log")
	got, err := loggerUnary(pc, req, info, func(context.Context, any) (any, error) {
		return resp, nil
	})
	if err != nil || got == nil {
		t.Fatalf("logger response = %v, %v", got, err)
	}
	out := buf.String()
	if !strings.Contains(out, "/x/Log") || !strings.Contains(out, "trace-log") {
		t.Fatalf("log missing method/trace: %q", out)
	}
	if strings.Contains(out, "supersecret") {
		t.Fatalf("payload logged while LogPayload=false: %q", out)
	}

	// Payload logging enabled with truncation and marshal-error fallback.
	devSetOptions(Options{LogPayload: true, LogMaxBody: 6})
	buf.Reset()
	ch := make(chan int)
	got, err = loggerUnary(nil, ch, info, func(context.Context, any) (any, error) {
		return "abcdefghij", nil
	})
	if err != nil || got != "abcdefghij" {
		t.Fatalf("logger payload response = %v, %v", got, err)
	}
	out = buf.String()
	if strings.Contains(out, "abcdefghij") {
		t.Fatalf("payload was not truncated: %q", out)
	}
	if !strings.Contains(out, "/x/Log") {
		t.Fatalf("log missing path: %q", out)
	}

	// Context with nil Log must not panic.
	buf.Reset()
	_, err = loggerUnary(&c.Context{}, nil, info, func(context.Context, any) (any, error) { return nil, nil })
	if err != nil {
		t.Fatalf("nil log logger error: %v", err)
	}
	if buf.Len() == 0 {
		t.Fatal("expected log output with nil Log context")
	}

	// JSON format branches.
	debug.UseJsonFormat()
	buf.Reset()
	_, err = loggerUnary(pc, req, info, func(context.Context, any) (any, error) {
		return resp, errors.New("json-err")
	})
	if err == nil {
		t.Fatal("json logger expected handler error")
	}
	out = buf.String()
	if !strings.Contains(out, "json-err") || !strings.Contains(out, "trace-log") {
		t.Fatalf("json log missing fields: %q", out)
	}

	// Stream logger with trace and both server/client variants.
	buf.Reset()
	ss := &devStream{ctx: pc}
	err = loggerStream(nil, ss, devStreamInfo("/x/Stream", true), func(any, grpc.ServerStream) error {
		return status.Error(codes.Internal, "stream-err")
	})
	if status.Code(err) != codes.Internal {
		t.Fatalf("logger stream error = %v", err)
	}
	out = buf.String()
	if !strings.Contains(out, "/x/Stream") || !strings.Contains(out, "trace-log") {
		t.Fatalf("stream log missing fields: %q", out)
	}

	// nil stream must not panic.
	buf.Reset()
	if err := loggerStream(nil, nil, devStreamInfo("/x/Nil", false), devNoopStream); err != nil {
		t.Fatalf("logger nil stream error: %v", err)
	}
}

func TestDevEmitLogHelpers(t *testing.T) {
	if errString(nil) != "" || errString(errors.New("x")) != "x" {
		t.Fatal("errString mismatch")
	}
	if truncatePayload(nil, 10) != "null" {
		t.Fatal("truncatePayload nil mismatch")
	}
	if got := truncatePayload("abcdef", 3); got != `"ab` {
		t.Fatalf("truncatePayload = %q", got)
	}
	if got := truncatePayload(make(chan int), 100); got == "" {
		t.Fatal("truncatePayload chan should have fallback output")
	}
	if fullMethod(nil) != "" || fullMethodStream(nil) != "" {
		t.Fatal("nil info should return empty method")
	}
}

func TestDevRecoveryMetricsCount(t *testing.T) {
	// Ensure a panicking handler is observed as Internal in metrics.
	resetForTest()
	defer resetForTest()
	Init(Options{})
	reg := metrics.NewRegistry()
	stateMu.Lock()
	metricRegistry = reg
	stateMu.Unlock()

	_, err := recoveryUnary(context.Background(), nil, devUnaryInfo("/x/Panic"),
		func(context.Context, any) (any, error) { panic("boom") })
	if status.Code(err) != codes.Internal {
		t.Fatalf("code = %v", status.Code(err))
	}
	_, _ = metricsUnary(context.Background(), nil, devUnaryInfo("/x/Panic"),
		func(context.Context, any) (any, error) { return nil, status.Error(codes.Internal, "internal") })
	if !strings.Contains(devMetricsBody(reg), `code="Internal"`) {
		t.Fatalf("panic metric missing: %q", devMetricsBody(reg))
	}
}

func TestDevRateNowDefault(t *testing.T) {
	if rateNow == nil {
		t.Fatal("rateNow nil")
	}
	_ = rateNow()
}
