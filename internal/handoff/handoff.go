package handoff

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/alexeira/botline/internal/clean"
)

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

// MaxText keeps a handoff well under the OS limit for one argument to rex.
const MaxText = 128 << 10

// Clean keeps text, newlines and tabs only. A bot's answer could carry an
// escape that ends the bracketed paste and a carriage return that submits
// the prompt in the receiving session; neither may survive.
func Clean(s string) string { return clean.Text(s) }

func Paste(text string) string {
	return pasteStart + Clean(text) + pasteEnd
}

type Runner func(args ...string) error

type Inspector func(block string) (string, error)

const rexTimeout = 10 * time.Second

func Rex(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), rexTimeout)
	defer cancel()
	return exec.CommandContext(ctx, "rex", args...).Run()
}

// RexAgent names the program beside the panel by what it reports through
// Program Status (OSC 7501). Agents such as claude-code, pi, grok or
// opencode report one; a shell reports none.
func RexAgent(block string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), rexTimeout)
	defer cancel()
	args, _ := json.Marshal(map[string]string{"block_id": block})
	out, err := exec.CommandContext(ctx, "rex", "api", "call", "-s", block, "com.superlogical.terminal.program_status", string(args)).Output()
	if err != nil {
		return "", err
	}
	return agent(out)
}

func agent(out []byte) (string, error) {
	var p struct {
		Records []struct {
			ID           string `json:"id"`
			EffectiveApp string `json:"effective_app"`
		} `json:"records"`
	}
	if err := json.Unmarshal(out, &p); err != nil {
		return "", err
	}
	name := ""
	for _, r := range p.Records {
		if r.ID == "" && r.EffectiveApp != "" {
			return clean.Line(r.EffectiveApp), nil
		}
		if name == "" {
			name = r.EffectiveApp
		}
	}
	return clean.Line(name), nil
}

// Send submits text as one message: a clean paste, a short pause so the
// receiving program finishes taking the paste, then a single Enter. It sends
// nothing unless the block runs an agent: in a shell, the Enter would run the
// bot's text as a command.
func Send(run Runner, inspect Inspector, block, text string) error {
	if block == "" {
		return errors.New("no target session: open the panel with ctrl+a b from it")
	}
	if len(text) > MaxText {
		return fmt.Errorf("the thread is over %d KiB: copy it with c instead", MaxText>>10)
	}
	if inspect != nil {
		name, err := inspect(block)
		if err != nil {
			return fmt.Errorf("can't check the target block: %w", err)
		}
		if name == "" {
			return errors.New("no agent runs beside the panel (nothing reports Program Status)")
		}
	}
	if err := run("send", "-b", block, Paste(text)); err != nil {
		return err
	}
	time.Sleep(enterDelay)
	return run("send", "-b", block, "\r")
}

var enterDelay = 200 * time.Millisecond
