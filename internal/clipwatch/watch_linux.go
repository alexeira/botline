//go:build linux

package clipwatch

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

func has(tool string) bool {
	_, err := exec.LookPath(tool)
	return err == nil
}

// Backend names what Watch uses on this machine.
func Backend() (string, error) {
	return pickBackend(os.Getenv, has)
}

// output runs a command and returns its stdout, failing with errTooBig when
// it prints more than maxLine bytes.
func output(ctx context.Context, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	data, rerr := io.ReadAll(io.LimitReader(pipe, maxLine+1))
	big := len(data) > maxLine
	if big {
		_ = cmd.Process.Kill()
	}
	werr := cmd.Wait()
	switch {
	case big:
		return nil, errTooBig
	case rerr != nil:
		return nil, rerr
	}
	return data, werr
}

func lines(b []byte) []string {
	return strings.Fields(string(bytes.TrimSpace(b)))
}

func sourceFor(backend string) source {
	run := func(name string, args ...string) func(context.Context) (string, error) {
		return func(ctx context.Context) (string, error) {
			b, err := output(ctx, name, args...)
			return string(b), err
		}
	}
	list := func(name string, args ...string) func(context.Context) ([]string, error) {
		return func(ctx context.Context) ([]string, error) {
			b, err := output(ctx, name, args...)
			return lines(b), err
		}
	}
	switch backend {
	case "wl-paste":
		return source{
			types: list("wl-paste", "--list-types"),
			text:  run("wl-paste", "--no-newline", "--type", "text"),
		}
	case "xclip":
		return source{
			types: list("xclip", "-selection", "clipboard", "-o", "-t", "TARGETS"),
			text:  run("xclip", "-selection", "clipboard", "-o", "-t", "UTF8_STRING"),
		}
	default:
		return source{text: run("xsel", "--clipboard", "--output")}
	}
}

// Watch streams each text copied to the Linux clipboard until ctx ends.
// Copies that password managers mark as concealed are never sent.
func Watch(ctx context.Context) <-chan string {
	out := make(chan string)
	go func() {
		defer close(out)
		backend, err := Backend()
		if err != nil {
			return
		}
		p := &poller{src: sourceFor(backend)}
		p.run(ctx, out, pollInterval)
	}()
	return out
}
