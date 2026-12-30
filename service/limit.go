package service

import (
	"context"
	"crypto/subtle"
	"math"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var rateNow = time.Now

type tokenBucket struct {
	mu       sync.Mutex
	qps      float64
	capacity float64
	tokens   float64
	last     time.Time
}

func newTokenBucket(qps float64) *tokenBucket {
	if qps <= 0 {
		return nil
	}
	capacity := math.Max(1, math.Ceil(qps))
	return &tokenBucket{qps: qps, capacity: capacity, tokens: capacity, last: rateNow()}
}

func (b *tokenBucket) allow() bool {
	if b == nil {
		return true
	}
	now := rateNow()
	b.mu.Lock()
	defer b.mu.Unlock()

	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens = math.Min(b.capacity, b.tokens+elapsed*b.qps)
		b.last = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func secureEqual(left, right string) bool {
	return subtle.ConstantTimeCompare([]byte(left), []byte(right)) == 1
}

func inflightUnary(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	max := getOptions().MaxInflight
	if max <= 0 {
		return handler(ctx, req)
	}
	if inflightCount.Add(1) > int64(max) {
		inflightCount.Add(-1)
		return nil, status.Error(codes.ResourceExhausted, "too many requests")
	}
	defer inflightCount.Add(-1)

	return handler(ctx, req)
}

func inflightStream(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	max := getOptions().MaxInflight
	if max <= 0 {
		return handler(srv, ss)
	}
	if inflightCount.Add(1) > int64(max) {
		inflightCount.Add(-1)
		return status.Error(codes.ResourceExhausted, "too many requests")
	}
	defer inflightCount.Add(-1)

	return handler(srv, ss)
}

func rateLimitUnary(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if bucket := getLimiter(); bucket != nil && !bucket.allow() {
		return nil, status.Error(codes.ResourceExhausted, "rate limit exceeded")
	}
	return handler(ctx, req)
}

func rateLimitStream(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	if bucket := getLimiter(); bucket != nil && !bucket.allow() {
		return status.Error(codes.ResourceExhausted, "rate limit exceeded")
	}
	return handler(srv, ss)
}
