//go:build !darwin && !linux

package clipwatch

import (
	"context"
	"errors"
)

func Backend() (string, error) {
	return "", errors.New("clipboard watching is supported on macOS and Linux only")
}

// Watch returns a closed channel: there is no clipboard backend on this OS.
func Watch(ctx context.Context) <-chan string {
	out := make(chan string)
	close(out)
	return out
}
