package setup

import (
	"context"
	"os/exec"
	"time"
)

// Rex runs the rex command line. It is a variable of the options so tests
// never start the real binary.
type Rex struct {
	// Path is where rex was found; empty when it is not on PATH.
	Path string
	Run  func(args ...string) ([]byte, error)
}

func FindRex() Rex {
	path, err := exec.LookPath("rex")
	if err != nil {
		return Rex{}
	}
	return Rex{Path: path, Run: func(args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return exec.CommandContext(ctx, path, args...).CombinedOutput()
	}}
}
