package context

import (
	"context"
	"encoding/binary"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kovey/discovery/krpc"
)

func TestDevEncodeDecodeRoundTrip(t *testing.T) {
	cases := []uint64{0, 1, 31, 32, 65535, 1 << 32, 1<<64 - 1, 0x123456789abcdef0}
	for _, value := range cases {
		encoded := EncodeUint64(value)
		if len(encoded) != 15 {
			t.Fatalf("EncodeUint64(%d) len = %d, want 15", value, len(encoded))
		}
		if encoded[7] != '-' {
			t.Fatalf("EncodeUint64(%d) missing separator: %q", value, encoded)
		}

		decoded, err := DecodeUint64E(encoded)
		if err != nil {
			t.Fatalf("DecodeUint64E(%q) error: %v", encoded, err)
		}
		if decoded != value {
			t.Fatalf("DecodeUint64E(%q) = %d, want %d", encoded, decoded, value)
		}
		if got := DecodeUint64(encoded); got != value {
			t.Fatalf("DecodeUint64(%q) = %d, want %d", encoded, got, value)
		}
		if got := Decode(encoded); got != int64(value) {
			t.Fatalf("Decode(%q) = %d, want %d", encoded, got, int64(value))
		}
		if got, err := DecodeE(encoded); err != nil || got != int64(value) {
			t.Fatalf("DecodeE(%q) = %d, %v, want %d", encoded, got, err, int64(value))
		}
	}
}

func TestDevDecodeInvalidInput(t *testing.T) {
	cases := []string{
		"",
		"short",
		"AAAAAAAAAAAAAAA",  // no separator
		"AAAAAAA_AAAAAAA",  // wrong separator
		"AAAAAA-AAAAAAAA",  // first part too short
		"AAAAAAAA-AAAAAA",  // second part too short
		"AAAAAAAA-AAAAAAA", // first part too long
		"AAAAAAA-AAAAAAAA", // second part too long
		"AAAAAAA-AAAAAA-",  // extra separator
		"AAAAAAA-AAAAAA!",  // invalid char
		"AAAAAAA-aaaaaaa",  // lowercase not in bitmap
		"-AAAAAAAAAAAAAA",
		"AAAAAAAAAAAAAA-",
	}
	for _, input := range cases {
		if got := DecodeUint64([]byte(input)); got != 0 {
			t.Fatalf("DecodeUint64(%q) = %d, want 0", input, got)
		}
		if got := Decode([]byte(input)); got != 0 {
			t.Fatalf("Decode(%q) = %d, want 0", input, got)
		}
		if _, err := DecodeUint64E([]byte(input)); err == nil {
			t.Fatalf("DecodeUint64E(%q) expected error", input)
		}
		if _, err := DecodeE([]byte(input)); err == nil {
			t.Fatalf("DecodeE(%q) expected error", input)
		}
	}
}

func TestDevDecodePartError(t *testing.T) {
	if _, err := _decode([]byte("bad")); err == nil {
		t.Fatal("expected length error")
	}
	if _, err := _decode([]byte("AAAAAA!")); err == nil {
		t.Fatal("expected char error")
	}
}

func TestDevEncodeNegative(t *testing.T) {
	encoded := Encode(-1)
	if decoded := Decode(encoded); decoded != -1 {
		t.Fatalf("Encode(-1) decode = %d, want -1", decoded)
	}
}

func TestDevSpanId(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 200; i++ {
		id := SpanId()
		if len(id) != 15 {
			t.Fatalf("SpanId len = %d, want 15: %q", len(id), id)
		}
		if _, err := DecodeUint64E([]byte(id)); err != nil {
			t.Fatalf("SpanId %q not decodable: %v", id, err)
		}
		if seen[id] {
			t.Fatalf("duplicate span id: %q", id)
		}
		seen[id] = true
	}
}

func TestDevSpanIdConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	results := make(chan string, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- SpanId()
		}()
	}
	wg.Wait()
	close(results)

	seen := make(map[string]bool)
	for id := range results {
		if len(id) != 15 {
			t.Fatalf("SpanId len = %d, want 15", len(id))
		}
		if _, err := DecodeUint64E([]byte(id)); err != nil {
			t.Fatalf("SpanId %q not decodable: %v", id, err)
		}
		if seen[id] {
			t.Fatalf("duplicate concurrent span id: %q", id)
		}
		seen[id] = true
	}
	if len(seen) != 100 {
		t.Fatalf("got %d span ids, want 100", len(seen))
	}
}

func TestDevRandomUint64FallbackCounter(t *testing.T) {
	// Ensure the fallback arithmetic produces distinct values when invoked.
	first := fallbackCounter.Add(1)
	second := fallbackCounter.Add(1)
	if first == second {
		t.Fatal("fallback counter did not advance")
	}
	_ = time.Now()
}

func TestDevEncodeBitsCompleteness(t *testing.T) {
	if len(bits) != 32 {
		t.Fatalf("bits len = %d, want 32", len(bits))
	}
	if len(bitmap) != 32 {
		t.Fatalf("bitmap len = %d, want 32", len(bitmap))
	}
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], 0xA5A5A5A5A5A5A5A5)
	encoded := EncodeUint64(binary.BigEndian.Uint64(buf[:]))
	if strings.ContainsRune(string(encoded), '-') == false {
		t.Fatalf("encoded missing separator: %q", encoded)
	}
}

func TestDevTraceIdFormat(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 100; i++ {
		id := TraceId()
		if len(id) != 32 {
			t.Fatalf("TraceId len = %d, want 32: %q", len(id), id)
		}
		if !isLowerHex(id) {
			t.Fatalf("TraceId not lowercase hex: %q", id)
		}
		if isAllZero(id) {
			t.Fatalf("TraceId is all zero: %q", id)
		}
		if seen[id] {
			t.Fatalf("duplicate trace id: %q", id)
		}
		seen[id] = true
	}
}

func TestDevParseTraceparent(t *testing.T) {
	const trace = "0123456789abcdef0123456789abcdef"
	const span = "0123456789abcdef"
	valid := "00-" + trace + "-" + span + "-01"
	tid, sid, ok := ParseTraceparent(valid)
	if !ok || tid != trace || sid != span {
		t.Fatalf("ParseTraceparent(%q) = %q, %q, %v", valid, tid, sid, ok)
	}

	invalid := []string{
		"",
		"00",
		"00-" + trace + "-" + span,
		"01-" + trace + "-" + span + "-01",
		"ff-" + trace + "-" + span + "-01",
		"00-" + strings.ToUpper(trace) + "-" + span + "-01",
		"00-" + trace + "-" + strings.ToUpper(span) + "-01",
		"00-" + trace + "-" + span + "-0g",
		"00-" + trace + "-" + span + "-01-extra",
		"00-" + trace + "-short-01",
		"00-" + trace + "-" + span + "-1",
		"00-" + trace + "-" + span + "-001",
		"00-" + strings.Repeat("g", 32) + "-" + span + "-01",
		"00-" + strings.Repeat("0", 32) + "-" + span + "-01",
		"00-" + trace + "-" + strings.Repeat("0", 16) + "-01",
		"00-" + trace + "x-" + span + "-01",
	}
	for _, header := range invalid {
		if tid, sid, ok := ParseTraceparent(header); ok || tid != "" || sid != "" {
			t.Fatalf("ParseTraceparent(%q) = %q, %q, %v; want invalid", header, tid, sid, ok)
		}
	}
}

func TestDevNewContext(t *testing.T) {
	parent := context.Background()
	ctx := NewContext(parent, "trace-1")
	if ctx.TraceId() != "trace-1" {
		t.Fatalf("TraceId = %q, want trace-1", ctx.TraceId())
	}
	if ctx.SpanId() == "" {
		t.Fatal("SpanId is empty")
	}
	if got := ctx.Value(krpc.Ko_Trace_Id); got != "trace-1" {
		t.Fatalf("value = %v, want trace-1", got)
	}
	if ctx.Log == nil {
		t.Fatal("Log is nil")
	}
}

func TestDevNewContextGeneratesTraceId(t *testing.T) {
	ctx := NewContext(context.Background(), "")
	if len(ctx.TraceId()) != 32 || !isLowerHex(ctx.TraceId()) {
		t.Fatalf("generated trace id invalid: %q", ctx.TraceId())
	}
	if len(ctx.SpanId()) != 15 {
		t.Fatalf("generated span id invalid: %q", ctx.SpanId())
	}
}

func TestDevNewContextWithSpan(t *testing.T) {
	const trace = "0123456789abcdef0123456789abcdef"
	const span = "AAAAAAAA-AAAAAAA"
	ctx := NewContextWithSpan(context.Background(), trace, span)
	if ctx.TraceId() != trace || ctx.SpanId() != span {
		t.Fatalf("got %q/%q, want %q/%q", ctx.TraceId(), ctx.SpanId(), trace, span)
	}

	generated := NewContextWithSpan(nil, "", "")
	if len(generated.TraceId()) != 32 || len(generated.SpanId()) != 15 {
		t.Fatalf("generated ids invalid: %q/%q", generated.TraceId(), generated.SpanId())
	}
	if generated.Value(krpc.Ko_Trace_Id) != generated.TraceId() {
		t.Fatal("trace id not propagated to context value")
	}
}
