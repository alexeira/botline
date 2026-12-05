package inbound

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/alexeira/botline/internal/report"
)

const Prefix = "@@bot "

type Reply struct {
	ID      string `json:"id"`
	Bot     string `json:"bot"`
	Text    string `json:"text,omitempty"`
	ReplyID string `json:"reply_id,omitempty"`
	Step    string `json:"step,omitempty"`
	Title   string `json:"title,omitempty"`
	Status  string `json:"status,omitempty"`
}

func (r Reply) IsStep() bool { return r.Step != "" }

func ParseLine(line string) (Reply, bool, error) {
	line = strings.TrimRight(line, "\r\n")
	if !strings.HasPrefix(line, Prefix) {
		return Reply{}, false, nil
	}
	var r Reply
	if err := json.Unmarshal([]byte(line[len(Prefix):]), &r); err != nil {
		return Reply{}, true, err
	}
	if r.ID == "" {
		return Reply{}, true, errors.New("reply without id")
	}
	if r.Bot == "" {
		return Reply{}, true, errors.New("reply without bot")
	}
	if r.IsStep() {
		if _, err := report.Status(r.Status); err != nil {
			return Reply{}, true, errors.New("unknown step status: " + r.Status)
		}
	} else if strings.TrimSpace(r.Text) == "" {
		return Reply{}, true, errors.New("empty reply")
	}
	return r, true, nil
}

func SplitPaste(content string) (replies []Reply, rest string) {
	var kept []string
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		if r, ok, err := ParseLine(line); ok && err == nil {
			replies = append(replies, r)
			continue
		}
		kept = append(kept, line)
	}
	return replies, strings.TrimRight(strings.Join(kept, "\n"), "\n")
}

// Matcher separates a reply typed into the terminal by `rex send` from the
// owner's own keys: keys that could start the prefix are held back, and a
// line that starts with the full prefix is captured up to Enter.
type Matcher struct {
	buf       strings.Builder
	capturing bool
}

type Result struct {
	Release   string
	Line      string
	PassEnter bool
}

func (m *Matcher) Holding() bool { return m.buf.Len() > 0 }

func (m *Matcher) Capturing() bool { return m.capturing }

func (m *Matcher) Key(text string, enter bool) Result {
	var res Result
	if enter {
		if m.capturing {
			res.Line = m.buf.String()
			m.reset()
			return res
		}
		res.Release = m.Flush()
		res.PassEnter = true
		return res
	}
	for _, r := range text {
		m.buf.WriteRune(r)
		if m.capturing {
			continue
		}
		held := m.buf.String()
		switch {
		case held == Prefix:
			m.capturing = true
		case !strings.HasPrefix(Prefix, held):
			res.Release += held
			m.buf.Reset()
		}
	}
	return res
}

func (m *Matcher) Flush() string {
	if m.capturing {
		return ""
	}
	s := m.buf.String()
	m.buf.Reset()
	return s
}

func (m *Matcher) Cancel() string {
	s := m.buf.String()
	m.reset()
	return s
}

func (m *Matcher) reset() {
	m.buf.Reset()
	m.capturing = false
}
