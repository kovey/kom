package context

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"sync/atomic"
	"time"
)

var bits = []byte{
	'A', 'B', 'C', 'D', 'E', 'F', 'G', 'H', 'J', 'K', 'M', 'N',
	'P', 'Q', 'R', 'S', 'T', 'U', 'V', 'W', 'X', 'Y', 'Z',
	'1', '2', '3', '4', '5', '6', '7', '8', '9',
}

var bitmap = map[byte]byte{
	'A': 0, 'B': 1, 'C': 2, 'D': 3, 'E': 4, 'F': 5, 'G': 6, 'H': 7, 'J': 8, 'K': 9, 'M': 10, 'N': 11,
	'P': 12, 'Q': 13, 'R': 14, 'S': 15, 'T': 16, 'U': 17, 'V': 18, 'W': 19, 'X': 20, 'Y': 21, 'Z': 22,
	'1': 23, '2': 24, '3': 25, '4': 26, '5': 27, '6': 28, '7': 29, '8': 30, '9': 31,
}

var fallbackCounter atomic.Uint64

// randomUint64 returns a cryptographically random 64-bit value. When the
// system entropy source fails it falls back to a mixed timestamp/counter.
func randomUint64() uint64 {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return binary.BigEndian.Uint64(buf[:])
	}

	n := fallbackCounter.Add(1)
	return uint64(time.Now().UnixNano()) ^ (n * 0x9e3779b97f4a7c15)
}

func _decode(data []byte) (uint32, error) {
	if len(data) != 7 {
		return 0, fmt.Errorf("data char len not 7: %d", len(data))
	}

	var num uint32
	for i := 6; i >= 0; i-- {
		tmp, ok := bitmap[data[i]]
		if !ok {
			return 0, fmt.Errorf("unknown char: %c", data[i])
		}
		num += uint32(tmp) << (5 * uint(i))
	}

	return num, nil
}

// DecodeUint64E decodes an encoded span string and reports invalid input as an
// error instead of panicking.
func DecodeUint64E(data []byte) (uint64, error) {
	if len(data) != 15 {
		return 0, fmt.Errorf("invalid span length: %d", len(data))
	}
	if data[7] != '-' {
		return 0, errors.New("invalid span separator")
	}

	hi, err := _decode(data[:7])
	if err != nil {
		return 0, err
	}
	lo, err := _decode(data[8:])
	if err != nil {
		return 0, err
	}

	return uint64(hi)<<32 | uint64(lo), nil
}

// DecodeUint64 decodes an encoded span string, returning zero on invalid input.
func DecodeUint64(data []byte) uint64 {
	val, err := DecodeUint64E(data)
	if err != nil {
		return 0
	}
	return val
}

// Decode decodes an encoded span string into a signed integer.
func Decode(data []byte) int64 {
	return int64(DecodeUint64(data))
}

// DecodeE decodes an encoded span string and reports invalid input as an error.
func DecodeE(data []byte) (int64, error) {
	val, err := DecodeUint64E(data)
	if err != nil {
		return 0, err
	}
	return int64(val), nil
}

func _encode(data uint32) []byte {
	result := []byte{bits[0], bits[0], bits[0], bits[0], bits[0], bits[0], bits[0]}
	for i := 0; i < len(result) && data > 0; i++ {
		result[i] = bits[data&31]
		data >>= 5
	}
	return result
}

// EncodeUint64 encodes a 64-bit value into a 15 character span string.
func EncodeUint64(data uint64) []byte {
	result := make([]byte, 0, 15)
	result = append(result, _encode(uint32(data>>32))...)
	result = append(result, '-')
	result = append(result, _encode(uint32(data))...)
	return result
}

// Encode encodes a signed value into a 15 character span string.
func Encode(data int64) []byte {
	return EncodeUint64(uint64(data))
}

// SpanId returns a random, decodable, 15 character span identifier.
func SpanId() string {
	return string(EncodeUint64(randomUint64()))
}
