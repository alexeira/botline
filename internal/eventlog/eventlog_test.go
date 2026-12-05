package eventlog

import (
	"encoding/json"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC)

func at(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }

func TestReplayBuildsTimeline(t *testing.T) {
	st := Replay([]Event{
		{Kind: Draft, Text: "old draft", At: at(0)},
		{Kind: Sent, ID: "m1", Bot: "g1", Text: "hello", Note: "n", At: at(1)},
		{Kind: Accepted, ID: "m1", At: at(2)},
		{Kind: Replied, ID: "m1", Bot: "g1", Text: "reply", At: at(3)},
		{Kind: Sent, ID: "m2", Bot: "g2", Text: "other", At: at(4)},
		{Kind: Failure, ID: "m2", Error: "503", At: at(5)},
		{Kind: Draft, Text: "half written", Note: "note", At: at(6)},
	})
	if st.Draft.Text != "half written" || st.Draft.Note != "note" {
		t.Fatalf("draft=%+v", st.Draft)
	}
	if len(st.Messages) != 2 {
		t.Fatalf("messages=%+v", st.Messages)
	}
	m1, m2 := st.Messages[0], st.Messages[1]
	if m1.ID != "m1" || m1.State != Replied || len(m1.Replies) != 1 || m1.Replies[0].Text != "reply" || !m1.AcceptedAt.Equal(at(2)) || !m1.Replies[0].At.Equal(at(3)) {
		t.Fatalf("m1=%+v", m1)
	}
	if m2.State != Failure || m2.Error != "503" {
		t.Fatalf("m2=%+v", m2)
	}
}

func TestReplayNeverDowngradesAnAnswer(t *testing.T) {
	st := Replay([]Event{
		{Kind: Sent, ID: "m1", Bot: "g1", Text: "hello", At: at(1)},
		{Kind: Replied, ID: "m1", Text: "quick", At: at(2)},
		{Kind: Accepted, ID: "m1", At: at(3)},
	})
	if st.Messages[0].State != Replied {
		t.Fatalf("state=%v, a late 200 must not undo the answer", st.Messages[0].State)
	}
}

func TestReplayDiscardAndUnknownIDs(t *testing.T) {
	st := Replay([]Event{
		{Kind: Sent, ID: "m1", Bot: "g1", Text: "hello", At: at(1)},
		{Kind: Replied, ID: "m1", Text: "r", At: at(2)},
		{Kind: Discarded, ID: "m1", At: at(3)},
		{Kind: Replied, ID: "nobody", Text: "orphan", At: at(4)},
	})
	if len(st.Messages) != 1 || !st.Messages[0].Discarded {
		t.Fatalf("messages=%+v", st.Messages)
	}
	if len(st.Orphans) != 1 || st.Orphans[0].ID != "nobody" {
		t.Fatalf("orphans=%+v", st.Orphans)
	}
}

func TestReplayKeepsEveryAnswerToOneMessage(t *testing.T) {
	st := Replay([]Event{
		{Kind: Sent, ID: "m1", Bot: "grok", Text: "test", At: at(1)},
		{Kind: Accepted, ID: "m1", At: at(2)},
		{Kind: Replied, ID: "m1", Bot: "grok", Text: "passing it on", At: at(3)},
		{Kind: Replied, ID: "m1", Bot: "reviewer", Text: "Reviewer received", At: at(4)},
		{Kind: Replied, ID: "m1", Bot: "scout", Text: "Scout received", At: at(5)},
	})
	got := st.Messages[0].Replies
	if len(got) != 3 {
		t.Fatalf("replies=%+v, each answer is its own entry", got)
	}
	if got[0].Bot != "grok" || got[1].Bot != "reviewer" || got[2].Text != "Scout received" || !got[2].At.Equal(at(5)) {
		t.Fatalf("replies=%+v", got)
	}
}

func TestReplayGroupsStepsAndAnswersByBot(t *testing.T) {
	st := Replay([]Event{
		{Kind: Sent, ID: "m1", Bot: "grok", Text: "test", At: at(0)},
		{Kind: Replied, ID: "m1", Bot: "grok", Text: "passing it on", At: at(2)},
		{Kind: StepUpdate, ID: "m1", Bot: "reviewer", Step: "p1", Text: "searching", Status: "running", At: at(3)},
		{Kind: StepUpdate, ID: "m1", Bot: "scout", Step: "p1", Text: "reading", Status: "waiting", At: at(4)},
		{Kind: StepUpdate, ID: "m1", Bot: "reviewer", Step: "p1", Status: "done", At: at(6)},
		{Kind: StepUpdate, ID: "m1", Bot: "reviewer", Step: "p2", Text: "drafting", Status: "running", At: at(7)},
	})
	hs := st.Messages[0].Threads
	if len(hs) != 3 || hs[0].Bot != "grok" || hs[1].Bot != "reviewer" || hs[2].Bot != "scout" {
		t.Fatalf("threads=%+v, one per bot in order of first appearance", hs)
	}
	if hs[0].Status() != Done || hs[1].Status() != Running || hs[2].Status() != Waiting {
		t.Fatalf("statuses=%v %v %v", hs[0].Status(), hs[1].Status(), hs[2].Status())
	}
	p1 := hs[1].Steps[0]
	if p1.Title != "searching" || p1.Status != Done || p1.End.Sub(p1.Start) != 3*time.Second {
		t.Fatalf("p1=%+v, a later line updates the step and keeps its title", p1)
	}
	if current, ok := hs[1].Current(); !ok || current.Title != "drafting" {
		t.Fatalf("current=%+v", current)
	}
}

func TestStepEventSurvivesJSON(t *testing.T) {
	in := Event{Kind: StepUpdate, ID: "m1", Bot: "reviewer", Step: "p1", Text: "searching", Status: "running", At: at(1)}
	body, _ := json.Marshal(in)
	var out Event
	if err := json.Unmarshal(body, &out); err != nil || out != in {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestThreadStatusForQueuedDeclinedStopped(t *testing.T) {
	for status, want := range map[string]StepStatus{"queued": Queued, "declined": Declined, "stopped": Stopped} {
		st := Replay([]Event{
			{Kind: Sent, ID: "m1", Bot: "grok", At: at(0)},
			{Kind: StepUpdate, ID: "m1", Bot: "reviewer", Step: "p1", Text: "x", Status: status, At: at(1)},
		})
		if got := st.Messages[0].Threads[0].Status(); got != want {
			t.Errorf("%s: status=%v want %v", status, got, want)
		}
	}
}

func TestSharedEventIsKept(t *testing.T) {
	st := Replay([]Event{
		{Kind: Sent, ID: "m1", Bot: "grok", At: at(0)},
		{Kind: Shared, ID: "m1", Bot: "grok", Text: "block:agent", At: at(5)},
	})
	if got := st.Messages[0].Handoffs; len(got) != 1 || !got[0].At.Equal(at(5)) || got[0].App != "grok" {
		t.Fatalf("handoffs=%v", got)
	}
}

func TestRepeatedAnswerKeyIsAppliedOnce(t *testing.T) {
	var s State
	s.Apply(Event{Kind: Sent, ID: "m1", Bot: "grok"})
	if !s.Apply(Event{Kind: Replied, ID: "m1", Bot: "grok", Text: "hello", Key: "r1"}) {
		t.Fatal("first answer must change the state")
	}
	if s.Apply(Event{Kind: Replied, ID: "m1", Bot: "grok", Text: "hello", Key: "r1"}) {
		t.Fatal("a retried answer with the same key changed the state")
	}
	s.Apply(Event{Kind: Replied, ID: "m1", Bot: "grok", Text: "another"})
	s.Apply(Event{Kind: Replied, ID: "m1", Bot: "grok", Text: "another"})
	if n := len(s.Messages[0].Replies); n != 3 {
		t.Fatalf("answers=%d, want 3: keyless answers are never merged", n)
	}
}

func TestRetryReopensOnlyAFailedMessage(t *testing.T) {
	var s State
	s.Apply(Event{Kind: Sent, ID: "m1", Bot: "grok"})
	if s.Apply(Event{Kind: Retry, ID: "m1"}) {
		t.Fatal("a message in flight cannot be retried")
	}
	s.Apply(Event{Kind: Failure, ID: "m1", Error: "timeout"})
	s.Apply(Event{Kind: Retry, ID: "m1"})
	s.Apply(Event{Kind: Accepted, ID: "m1"})
	if m := s.Messages[0]; m.State != Accepted || m.Error != "" {
		t.Fatalf("state=%s error=%q, want accepted after the retry", m.State, m.Error)
	}
}
