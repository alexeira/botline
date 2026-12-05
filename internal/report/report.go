// Package report turns a bot's answer or step into an event. Every way in
// (HTTP, the CLI and a line typed into the panel) goes through it, so all of
// them get the same checks and the same cleaning.
package report

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/alexeira/botline/internal/clean"
	"github.com/alexeira/botline/internal/eventlog"
	"github.com/alexeira/botline/internal/store"
)

var ErrInvalid = errors.New("invalid report")

var statuses = map[string]eventlog.StepStatus{
	"running":  eventlog.Running,
	"done":     eventlog.Done,
	"waiting":  eventlog.Waiting,
	"failed":   eventlog.Failed,
	"queued":   eventlog.Queued,
	"declined": eventlog.Declined,
	"stopped":  eventlog.Stopped,
}

const StatusList = "running, done, waiting, failed, queued, declined, stopped"

const (
	maxField = 64
	maxTitle = 200
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

func Status(s string) (eventlog.StepStatus, error) {
	status, ok := statuses[s]
	if !ok {
		return "", invalid("status must be one of: %s", StatusList)
	}
	return status, nil
}

// ReplyEvent checks and cleans an answer. key is optional: a bot that
// retries sends the same key, and the panel shows the answer once.
func ReplyEvent(id, bot, text, key string) (eventlog.Event, error) {
	id, bot, key = clean.Line(id), clean.Line(bot), clean.Line(key)
	text = strings.TrimRight(clean.Text(text), "\n")
	switch {
	case id == "" || len(id) > maxField:
		return eventlog.Event{}, invalid("id is required, at most %d bytes", maxField)
	case bot == "" || len(bot) > maxField:
		return eventlog.Event{}, invalid("bot is required, at most %d bytes", maxField)
	case len(key) > maxField:
		return eventlog.Event{}, invalid("reply_id is at most %d bytes", maxField)
	case strings.TrimSpace(text) == "":
		return eventlog.Event{}, invalid("the answer is empty")
	}
	return eventlog.Event{Kind: eventlog.Replied, ID: id, Bot: bot, Text: text, Key: key}, nil
}

func StepEvent(id, bot, step, title string, status eventlog.StepStatus) (eventlog.Event, error) {
	id, bot, step, title = clean.Line(id), clean.Line(bot), clean.Line(step), clean.Line(title)
	switch {
	case id == "" || len(id) > maxField:
		return eventlog.Event{}, invalid("id is required, at most %d bytes", maxField)
	case bot == "" || len(bot) > maxField:
		return eventlog.Event{}, invalid("bot is required, at most %d bytes", maxField)
	case step == "" || len(step) > maxField:
		return eventlog.Event{}, invalid("step is required, at most %d bytes", maxField)
	case len(title) > maxTitle:
		return eventlog.Event{}, invalid("title is at most %d bytes", maxTitle)
	}
	return eventlog.Event{Kind: eventlog.StepUpdate, ID: id, Bot: bot, Step: step, Text: title, Status: string(status)}, nil
}

func Reply(s *store.Store, id, bot, text, key string) error {
	ev, err := ReplyEvent(id, bot, text, key)
	if err != nil {
		return err
	}
	return write(s, ev)
}

func Step(s *store.Store, id, bot, step, title, status string) error {
	parsed, err := Status(status)
	if err != nil {
		return err
	}
	ev, err := StepEvent(id, bot, step, title, parsed)
	if err != nil {
		return err
	}
	return write(s, ev)
}

func write(s *store.Store, ev eventlog.Event) error {
	panel, err := s.PanelOf(ev.ID)
	if err != nil {
		return err
	}
	ev.At = time.Now().UTC()
	_, err = s.Append(panel, ev)
	return err
}
