package eventlog

import (
	"strings"
	"time"

	"github.com/alexeira/botline/internal/clean"
)

type Kind string

const (
	Draft      Kind = "draft"
	Sent       Kind = "sent"
	Accepted   Kind = "accepted"
	Failure    Kind = "failure"
	Replied    Kind = "replied"
	Discarded  Kind = "discarded"
	StepUpdate Kind = "step"
	Shared     Kind = "shared"
	// Retry starts a new attempt to deliver a failed message, with the same id.
	Retry Kind = "retry"
)

type StepStatus string

const (
	Running  StepStatus = "running"
	Done     StepStatus = "done"
	Waiting  StepStatus = "waiting"
	Failed   StepStatus = "failed"
	Queued   StepStatus = "queued"
	Declined StepStatus = "declined"
	Stopped  StepStatus = "stopped"
)

func (s StepStatus) Finished() bool {
	return s == Done || s == Failed || s == Declined || s == Stopped
}

type Event struct {
	Kind   Kind   `json:"kind"`
	ID     string `json:"id,omitempty"`
	Bot    string `json:"bot,omitempty"`
	Text   string `json:"text,omitempty"`
	Note   string `json:"note,omitempty"`
	Error  string `json:"error,omitempty"`
	Step   string `json:"step,omitempty"`
	Status string `json:"status,omitempty"`
	// Key makes an answer idempotent: a retried answer with a key already
	// seen for that message changes nothing.
	Key string    `json:"key,omitempty"`
	At  time.Time `json:"at"`
}

type Message struct {
	ID         string
	Bot        string
	Text       string
	Note       string
	State      Kind
	Error      string
	Replies    []Reply
	Threads    []Thread
	Handoffs   []Handoff
	Discarded  bool
	SentAt     time.Time
	AcceptedAt time.Time

	keys map[string]bool
}

type Handoff struct {
	At  time.Time
	App string
}

type Reply struct {
	Bot  string
	Text string
	At   time.Time
}

type Step struct {
	ID     string
	Title  string
	Status StepStatus
	Start  time.Time
	End    time.Time
}

type Thread struct {
	Bot     string
	Steps   []Step
	Replies []Reply
}

func (t Thread) Status() StepStatus {
	seen := map[StepStatus]bool{}
	for _, st := range t.Steps {
		seen[st.Status] = true
	}
	switch {
	case seen[Waiting]:
		return Waiting
	case seen[Running]:
		return Running
	case len(t.Replies) > 0:
		return Done
	case seen[Failed]:
		return Failed
	case seen[Stopped]:
		return Stopped
	case seen[Declined]:
		return Declined
	case seen[Queued]:
		return Queued
	}
	return Running
}

func (t Thread) Current() (Step, bool) {
	for i := len(t.Steps) - 1; i >= 0; i-- {
		if t.Steps[i].Status != Done {
			return t.Steps[i], true
		}
	}
	return Step{}, false
}

func (m *Message) thread(bot string) *Thread {
	for i := range m.Threads {
		if strings.EqualFold(m.Threads[i].Bot, bot) {
			return &m.Threads[i]
		}
	}
	m.Threads = append(m.Threads, Thread{Bot: bot})
	return &m.Threads[len(m.Threads)-1]
}

func (t *Thread) apply(ev Event) {
	for i := range t.Steps {
		e := &t.Steps[i]
		if e.ID != ev.Step {
			continue
		}
		if ev.Text != "" {
			e.Title = ev.Text
		}
		e.Status = StepStatus(ev.Status)
		if e.Status.Finished() {
			e.End = ev.At
		}
		return
	}
	e := Step{ID: ev.Step, Title: ev.Text, Status: StepStatus(ev.Status), Start: ev.At}
	if e.Status.Finished() {
		e.End = ev.At
	}
	t.Steps = append(t.Steps, e)
}

// closeOpen marks the steps still open as done: an answer means the bot
// finished, even if it never closed its last step.
func (t *Thread) closeOpen(at time.Time) {
	for i := range t.Steps {
		if e := &t.Steps[i]; !e.Status.Finished() {
			e.Status, e.End = Done, at
		}
	}
}

func (m Message) Last() (Reply, bool) {
	if len(m.Replies) == 0 {
		return Reply{}, false
	}
	return m.Replies[len(m.Replies)-1], true
}

type State struct {
	Draft    Event
	Messages []Message
	Orphans  []Event
}

func (s *State) find(id string) *Message {
	for i := range s.Messages {
		if s.Messages[i].ID == id {
			return &s.Messages[i]
		}
	}
	return nil
}

func Replay(evs []Event) State {
	var s State
	for _, ev := range evs {
		s.Apply(ev)
	}
	return s
}

// Apply folds one event into the state and reports whether it changed what
// the panel shows; a repeated answer does not.
func (s *State) Apply(ev Event) bool {
	if ev.Kind == Draft {
		s.Draft = ev
		return true
	}
	if ev.Kind == Sent {
		s.Messages = append(s.Messages, Message{ID: ev.ID, Bot: ev.Bot, Text: ev.Text, Note: ev.Note, State: Sent, SentAt: ev.At})
		return true
	}
	if ev.Kind == Replied || ev.Kind == StepUpdate {
		// Bot text is cleaned again here, so a log written before the
		// cleaning existed can't reach the terminal either.
		ev.Bot, ev.Step, ev.Text = clean.Line(ev.Bot), clean.Line(ev.Step), clean.Text(ev.Text)
	}
	m := s.find(ev.ID)
	if m == nil {
		if ev.Kind == Replied {
			s.Orphans = append(s.Orphans, ev)
		}
		return false
	}
	switch ev.Kind {
	case Accepted:
		m.AcceptedAt = ev.At
		if m.State == Sent {
			m.State = Accepted
		}
	case Failure:
		m.Error = ev.Error
		if m.State != Replied {
			m.State = Failure
		}
	case Retry:
		if m.State != Failure {
			return false
		}
		m.State, m.Error, m.SentAt, m.AcceptedAt = Sent, "", ev.At, time.Time{}
	case Replied:
		if ev.Key != "" {
			if m.keys[ev.Key] {
				return false
			}
			if m.keys == nil {
				m.keys = map[string]bool{}
			}
			m.keys[ev.Key] = true
		}
		m.State = Replied
		r := Reply{Bot: ev.Bot, Text: ev.Text, At: ev.At}
		m.Replies = append(m.Replies, r)
		t := m.thread(ev.Bot)
		t.Replies = append(t.Replies, r)
		t.closeOpen(ev.At)
	case StepUpdate:
		m.thread(ev.Bot).apply(ev)
	case Shared:
		m.Handoffs = append(m.Handoffs, Handoff{At: ev.At, App: ev.Bot})
	case Discarded:
		m.Discarded = true
	}
	return true
}
