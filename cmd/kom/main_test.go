package main

import (
	"os"
	"testing"
)

func TestDevMainInvalidFlagReturns(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()
	os.Args = []string{"kom", "--dev-definitely-not-a-flag"}

	main()
}
