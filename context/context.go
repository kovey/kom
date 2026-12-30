package context

import (
	"context"

	"github.com/kovey/debug-go/debug"
	"github.com/kovey/discovery/krpc"
)

// Context carries trace identifiers and a structured logger bound to them.
type Context struct {
	context.Context
	traceId string
	spanId  string
	Log     *debug.Log
}

// NewContext builds a Context with the given trace id, generating one when
// traceId is empty.
func NewContext(parent context.Context, traceId string) *Context {
	return NewContextWithSpan(parent, traceId, "")
}

// NewContextWithSpan builds a Context, generating any missing identifier.
func NewContextWithSpan(parent context.Context, traceId, spanId string) *Context {
	if parent == nil {
		parent = context.Background()
	}
	if traceId == "" {
		traceId = TraceId()
	}
	if spanId == "" {
		spanId = SpanId()
	}

	ctx := &Context{
		Context: context.WithValue(parent, krpc.Ko_Trace_Id, traceId),
		traceId: traceId,
		spanId:  spanId,
	}
	ctx.Log = debug.LogWith(ctx.traceId, ctx.spanId)
	return ctx
}

// TraceId returns the trace identifier carried by this context.
func (c *Context) TraceId() string {
	return c.traceId
}

// SpanId returns the span identifier carried by this context.
func (c *Context) SpanId() string {
	return c.spanId
}
