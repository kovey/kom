package service

import (
	"context"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	healthMethodPrefix = "/grpc.health.v1.Health/"
	bearerPrefix       = "Bearer "
)

func checkAuth(ctx context.Context, method string) error {
	token := getOptions().AuthToken
	if token == "" || strings.HasPrefix(method, healthMethodPrefix) {
		return nil
	}
	if ctx == nil {
		return status.Error(codes.Unauthenticated, "invalid credentials")
	}

	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return status.Error(codes.Unauthenticated, "invalid credentials")
	}
	for _, value := range md.Get("authorization") {
		if strings.HasPrefix(value, bearerPrefix) &&
			secureEqual(strings.TrimPrefix(value, bearerPrefix), token) {
			return nil
		}
	}
	for _, value := range md.Get("x-api-token") {
		if secureEqual(value, token) {
			return nil
		}
	}

	return status.Error(codes.Unauthenticated, "invalid credentials")
}

func authUnary(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if err := checkAuth(ctx, fullMethod(info)); err != nil {
		return nil, err
	}
	return handler(ctx, req)
}

func authStream(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	var ctx context.Context
	if ss != nil {
		ctx = ss.Context()
	}
	if err := checkAuth(ctx, fullMethodStream(info)); err != nil {
		return err
	}
	return handler(srv, ss)
}
