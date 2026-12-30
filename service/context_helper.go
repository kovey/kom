package service

import (
	"context"

	"github.com/kovey/debug-go/debug"
	"github.com/kovey/discovery/krpc"
	c "github.com/kovey/kom/context"
	"github.com/kovey/pool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// contextServerStream wraps a grpc.ServerStream with a replaced Context.
type contextServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *contextServerStream) Context() context.Context {
	return s.ctx
}

// fromPoolContext safely resolves the *context.Context carried by ctx, walking
// pool.Context parents and timeout wrappers. It never panics.
func fromPoolContext(ctx context.Context) *c.Context {
	for depth := 0; ctx != nil && depth < 16; depth++ {
		switch v := ctx.(type) {
		case *c.Context:
			if v == nil {
				return nil
			}
			return v
		case *pool.Context:
			if v == nil {
				return nil
			}
			ctx = v.Parent()
		case interface{ UnwrapContext() context.Context }:
			ctx = v.UnwrapContext()
		default:
			return nil
		}
	}

	return nil
}

func newPoolContext(parent context.Context, traceId, spanId string) *pool.Context {
	return pool.NewContext(c.NewContextWithSpan(parent, traceId, spanId))
}

func extractTrace(ctx context.Context) (string, string) {
	if ctx == nil {
		return "", ""
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return "", ""
	}

	traceId := ""
	for _, value := range md.Get(krpc.Ko_Trace_Id) {
		if value != "" {
			traceId = value
			break
		}
	}
	if traceId != "" {
		return traceId, ""
	}

	for _, value := range md.Get("traceparent") {
		if tid, sid, valid := c.ParseTraceparent(value); valid {
			return tid, sid
		}
	}

	return "", ""
}

func fullMethod(info *grpc.UnaryServerInfo) string {
	if info == nil {
		return ""
	}
	return info.FullMethod
}

func fullMethodStream(info *grpc.StreamServerInfo) string {
	if info == nil {
		return ""
	}
	return info.FullMethod
}

func logInfoAt(ctx context.Context, format string, args ...any) {
	if kc := fromPoolContext(ctx); kc != nil && kc.Log != nil {
		kc.Log.Info(format, args...)
		return
	}
	debug.Info(format, args...)
}

func logErrorAt(ctx context.Context, format string, args ...any) {
	if kc := fromPoolContext(ctx); kc != nil && kc.Log != nil {
		kc.Log.Erro(format, args...)
		return
	}
	debug.Erro(format, args...)
}
