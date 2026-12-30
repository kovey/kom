package service

import (
	"context"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

// metricsUnary records request counts and latency.
func metricsUnary(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	begin := time.Now()
	resp, err := handler(ctx, req)
	method := fullMethod(info)
	reg := getMetricRegistry()
	reg.IncRequest(method, status.Code(err).String())
	reg.ObserveLatency(method, time.Since(begin).Seconds())
	return resp, err
}

// metricsStream records stream request counts and latency.
func metricsStream(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	begin := time.Now()
	err := handler(srv, ss)
	method := fullMethodStream(info)
	reg := getMetricRegistry()
	reg.IncRequest(method, status.Code(err).String())
	reg.ObserveLatency(method, time.Since(begin).Seconds())
	return err
}
