package service

import (
	"context"
	"time"

	"google.golang.org/grpc"
)

// timeoutContext exposes its parent context so trace context can still be
// resolved through a context.WithTimeout wrapper.
type timeoutContext struct {
	context.Context
	parent context.Context
}

func (t *timeoutContext) UnwrapContext() context.Context {
	return t.parent
}

func withTimeoutContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	tc, cancel := context.WithTimeout(ctx, timeout)
	return &timeoutContext{Context: tc, parent: ctx}, cancel
}

func timeoutUnary(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	timeout := getOptions().RequestTimeout
	if timeout <= 0 || ctx == nil {
		return handler(ctx, req)
	}
	if _, ok := ctx.Deadline(); ok {
		return handler(ctx, req)
	}

	tc, cancel := withTimeoutContext(ctx, timeout)
	defer cancel()
	return handler(tc, req)
}

func timeoutStreamCall(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	timeout := getOptions().RequestTimeout
	if timeout <= 0 || ss == nil {
		return handler(srv, ss)
	}

	ctx := ss.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); ok {
		return handler(srv, ss)
	}

	tc, cancel := withTimeoutContext(ctx, timeout)
	defer cancel()
	return handler(srv, &contextServerStream{ServerStream: ss, ctx: tc})
}
