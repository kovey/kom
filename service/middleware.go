package service

import (
	"fmt"
	"runtime"
	"strings"
)

const maxStackDepth = 32

// stack captures a bounded stack trace for panic logging.
func stack() string {
	res := make([]string, 0, maxStackDepth)
	for i := 3; i < 3+maxStackDepth; i++ {
		_, file, line, ok := runtime.Caller(i)
		if !ok {
			break
		}
		res = append(res, fmt.Sprintf("%s(%d)", file, line))
	}

	return strings.Join(res, "\n")
}
