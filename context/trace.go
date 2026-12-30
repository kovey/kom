package context

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"strings"
)

// TraceId returns a W3C compatible 32 character lowercase hex trace id.
func TraceId() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		binary.BigEndian.PutUint64(buf[:8], randomUint64())
		binary.BigEndian.PutUint64(buf[8:], randomUint64())
	}
	if isAllZeroBytes(buf[:]) {
		buf[15] = 1
	}

	return hex.EncodeToString(buf[:])
}

// ParseTraceparent parses a W3C traceparent header of the form
// 00-<32hex>-<16hex>-<2hex>.
func ParseTraceparent(header string) (traceId string, spanId string, ok bool) {
	parts := strings.Split(header, "-")
	if len(parts) != 4 {
		return "", "", false
	}

	version, trace, span, flags := parts[0], parts[1], parts[2], parts[3]
	if version != "00" || len(trace) != 32 || len(span) != 16 || len(flags) != 2 {
		return "", "", false
	}
	if !isLowerHex(trace) || !isLowerHex(span) || !isLowerHex(flags) {
		return "", "", false
	}
	if isAllZero(trace) || isAllZero(span) {
		return "", "", false
	}

	return trace, span, true
}

func isLowerHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') {
			continue
		}
		return false
	}
	return true
}

func isAllZero(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '0' {
			return false
		}
	}
	return len(s) > 0
}

func isAllZeroBytes(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return len(b) > 0
}
