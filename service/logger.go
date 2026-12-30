package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/kovey/debug-go/debug"
	"google.golang.org/grpc"
)

type logInfo struct {
	Path     string `json:"path"`
	Delay    string `json:"delay"`
	Error    string `json:"error"`
	TraceId  string `json:"trace_id"`
	SpanId   string `json:"span_id"`
	Request  string `json:"request"`
	Response string `json:"response"`
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func truncatePayload(value any, maxBytes int) string {
	if value == nil {
		return "null"
	}
	buf, err := json.Marshal(value)
	var content string
	if err != nil {
		content = fmt.Sprintf("%v", value)
	} else {
		content = string(buf)
	}
	if maxBytes > 0 && len(content) > maxBytes {
		content = content[:maxBytes]
	}
	return content
}

type logEntry struct {
	method  string
	delayMs float64
	errStr  string
	reqStr  string
	respStr string
	payload bool
}

func emitLog(ctx context.Context, entry logEntry) {
	kc := fromPoolContext(ctx)
	traceId, spanId := "", ""
	if kc != nil {
		traceId, spanId = kc.TraceId(), kc.SpanId()
	}

	if debug.FormatIsJson() {
		data := logInfo{
			Path:     entry.method,
			Delay:    fmt.Sprintf("%.3fms", entry.delayMs),
			Error:    entry.errStr,
			TraceId:  traceId,
			SpanId:   spanId,
			Request:  entry.reqStr,
			Response: entry.respStr,
		}
		if kc != nil && kc.Log != nil {
			kc.Log.Json(data)
			return
		}
		debug.Json(data)
		return
	}

	if entry.payload {
		logInfoAt(ctx, "%s %.3fms %s %s, %s", entry.method, entry.delayMs, entry.errStr, entry.reqStr, entry.respStr)
		return
	}
	logInfoAt(ctx, "%s %.3fms %s", entry.method, entry.delayMs, entry.errStr)
}

func loggerUnary(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	begin := time.Now()
	resp, err = handler(ctx, req)
	delayMs := time.Since(begin).Seconds() * 1000
	opts := getOptions()

	entry := logEntry{method: fullMethod(info), delayMs: delayMs, errStr: errString(err), payload: opts.LogPayload}
	if opts.LogPayload {
		entry.reqStr = truncatePayload(req, opts.LogMaxBody)
		entry.respStr = truncatePayload(resp, opts.LogMaxBody)
	}
	emitLog(ctx, entry)
	return resp, err
}

func loggerStream(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	begin := time.Now()
	err := handler(srv, ss)
	delayMs := time.Since(begin).Seconds() * 1000

	var ctx context.Context
	if ss != nil {
		ctx = ss.Context()
	}
	method := fullMethodStream(info)
	if info != nil && info.IsServerStream {
		method = "server " + method
	} else {
		method = "client " + method
	}
	emitLog(ctx, logEntry{method: method, delayMs: delayMs, errStr: errString(err)})
	return err
}
