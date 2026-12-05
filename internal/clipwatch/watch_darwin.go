//go:build darwin

package clipwatch

import (
	"bufio"
	"context"
	_ "embed"
	"os/exec"
)

//go:embed watch.js
var script string

// Backend names what Watch uses on this machine.
func Backend() (string, error) {
	if _, err := exec.LookPath("osascript"); err != nil {
		return "", errNoOsascript
	}
	return "osascript", nil
}

// Watch streams each text copied to the macOS clipboard until ctx ends.
// Copies that password managers mark as concealed are never sent.
func Watch(ctx context.Context) <-chan string {
	out := make(chan string)
	go func() {
		defer close(out)
		cmd := exec.CommandContext(ctx, "osascript", "-l", "JavaScript", "-e", script)
		logs, err := cmd.StderrPipe()
		if err != nil || cmd.Start() != nil {
			return
		}
		r := bufio.NewReaderSize(logs, 64<<10)
		for {
			line, err := readLine(r, maxLine)
			if text, ok := Parse(line); ok {
				select {
				case out <- text:
				case <-ctx.Done():
				}
			}
			if err != nil {
				break
			}
		}
		_ = cmd.Wait()
	}()
	return out
}
