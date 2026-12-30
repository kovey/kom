package service

import (
	"context"

	"google.golang.org/grpc"
)

// containerUnary attaches trace ids to the request context and wraps it in a
// pooled context.
func containerUnary(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	traceId, spanId := extractTrace(ctx)
	nCtx := newPoolContext(ctx, traceId, spanId)
	defer nCtx.Drop()

	return handler(nCtx, req)
}

// containerStream attaches trace ids to the stream context.
func containerStream(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	parent := context.Background()
	if ss != nil && ss.Context() != nil {
		parent = ss.Context()
	}

	traceId, spanId := extractTrace(parent)
	nCtx := newPoolContext(parent, traceId, spanId)
	defer nCtx.Drop()

	return handler(srv, &contextServerStream{ServerStream: ss, ctx: nCtx})
}
