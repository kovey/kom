package service

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// recoveryUnary converts handler panics into an Internal gRPC error.
func recoveryUnary(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	defer func() {
		rec := recover()
		if rec == nil {
			return
		}
		logErrorAt(ctx, "%s %s\r\n%s", fullMethod(info), rec, stack())
		resp = nil
		err = status.Error(codes.Internal, "internal server error")
	}()
	return handler(ctx, req)
}

// recoveryStream converts stream handler panics into an Internal gRPC error.
func recoveryStream(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
	defer func() {
		rec := recover()
		if rec == nil {
			return
		}
		var ctx context.Context
		if ss != nil {
			ctx = ss.Context()
		}
		logErrorAt(ctx, "%s %s\r\n%s", fullMethodStream(info), rec, stack())
		err = status.Error(codes.Internal, "internal server error")
	}()
	return handler(srv, ss)
}
