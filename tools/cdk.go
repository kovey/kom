package tools

import (
	"crypto/rand"
	"math"
)

const (
	chars = "23456789abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ"
)

// Cdk generates num distinct random codes of the given length.
func Cdk(num int32, length int) map[string]bool {
	res := make(map[string]bool)
	if num <= 0 || length <= 0 {
		return res
	}

	if uint64(num) > capacity(length) {
		return res
	}

	limit := int64(num)*100 + 1000
	var attempts int64
	for int32(len(res)) < num {
		if attempts >= limit {
			break
		}
		attempts++

		key, err := cdk(length)
		if err != nil {
			continue
		}
		if res[key] {
			continue
		}

		res[key] = true
	}

	return res
}

func capacity(length int) uint64 {
	total := uint64(1)
	base := uint64(len(chars))
	for i := 0; i < length; i++ {
		if total > math.MaxUint64/base {
			return math.MaxUint64
		}
		total *= base
	}
	return total
}

func cdk(length int) (string, error) {
	maxValid := 256 - (256 % len(chars))
	res := make([]byte, 0, length)
	var buf [1]byte
	for len(res) < length {
		if _, err := rand.Read(buf[:]); err != nil {
			return "", err
		}
		if int(buf[0]) >= maxValid {
			continue
		}
		res = append(res, chars[int(buf[0])%len(chars)])
	}

	return string(res), nil
}
