package clipwatch

import (
	"context"
	"errors"
	"strings"
	"time"
)

const pollInterval = 500 * time.Millisecond

// KDE's password managers (KeePassXC, Bitwarden, ...) offer this MIME type on
// copies that must not be recorded.
const concealedType = "x-kde-passwordManagerHint"

var errTooBig = errors.New("clipboard text over the limit")

// source reads the clipboard through one tool. types may be nil when the tool
// cannot list the offered types (xsel), and then concealed copies cannot be seen.
type source struct {
	types func(ctx context.Context) ([]string, error)
	text  func(ctx context.Context) (string, error)
}

// poller turns successive clipboard reads into one event per new copy.
type poller struct {
	src    source
	last   string
	primed bool
}

// step reads the clipboard once and returns the text of a new copy to send.
// The content present on the first call is the baseline and is never sent.
func (p *poller) step(ctx context.Context) (string, bool) {
	if p.concealed(ctx) {
		p.primed, p.last = true, ""
		return "", false
	}
	text, err := p.src.text(ctx)
	if p.concealed(ctx) {
		p.primed, p.last = true, ""
		return "", false
	}
	switch {
	case errors.Is(err, errTooBig):
		text = "\x00too-big"
	case err != nil:
		text = "" // empty clipboard or a transient failure: nothing to send
	}
	if text == p.last {
		return "", false
	}
	first := !p.primed
	p.primed, p.last = true, text
	if first || err != nil || strings.TrimSpace(text) == "" {
		return "", false
	}
	return text, true
}

// concealed reports whether the clipboard offers the password-manager hint.
func (p *poller) concealed(ctx context.Context) bool {
	if p.src.types == nil {
		return false
	}
	types, err := p.src.types(ctx)
	if err != nil {
		return false
	}
	for _, t := range types {
		if strings.TrimSpace(t) == concealedType {
			return true
		}
	}
	return false
}

func (p *poller) run(ctx context.Context, out chan<- string, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if text, ok := p.step(ctx); ok {
			select {
			case out <- text:
			case <-ctx.Done():
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
