package store

import (
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/alexeira/botline/internal/eventlog"
)

func TestOpenAppliesPragmas(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "events.db"))
	var jm string
	var bt int
	s.db.QueryRow(`PRAGMA journal_mode`).Scan(&jm)
	s.db.QueryRow(`PRAGMA busy_timeout`).Scan(&bt)
	var sync string
	s.db.QueryRow(`PRAGMA synchronous`).Scan(&sync)
	t.Logf("journal_mode=%s busy_timeout=%d synchronous=%s", jm, bt, sync)
	if jm != "wal" || bt != 5000 {
		t.Fatalf("DSN params not applied")
	}
}

func TestManyConcurrentAppendsAllSucceed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.db")
	a, b := open(t, path), open(t, path)
	var wg sync.WaitGroup
	var fails atomic.Int64
	var first atomic.Value
	for i := 0; i < 200; i++ {
		wg.Add(2)
		for _, s := range []*Store{a, b} {
			go func() {
				defer wg.Done()
				if _, err := s.Append("p", eventlog.Event{Kind: eventlog.StepUpdate, ID: "m1", At: t0}); err != nil {
					fails.Add(1)
					first.CompareAndSwap(nil, err.Error())
				}
			}()
		}
	}
	wg.Wait()
	if fails.Load() > 0 {
		t.Fatalf("%d of 400 appends failed, first: %v", fails.Load(), first.Load())
	}
}

func TestSinceSkipsACorruptRow(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "events.db"))
	s.Append("p", eventlog.Event{Kind: eventlog.Sent, ID: "m1", At: t0})
	s.db.Exec(`INSERT INTO events (panel, event) VALUES ('p', '{bad')`)
	s.Append("p", eventlog.Event{Kind: eventlog.Replied, ID: "m1", Text: "later", At: t0})
	evs, last, err := s.Since("p", 1)
	if !errors.Is(err, ErrCorrupt) || len(evs) != 1 || evs[0].Text != "later" || last != 3 {
		t.Fatalf("one bad row must be skipped and reported: evs=%d last=%d err=%v", len(evs), last, err)
	}
	if evs, _, err := s.Since("p", last); err != nil || len(evs) != 0 {
		t.Fatalf("the next poll starts after the bad row: evs=%d err=%v", len(evs), err)
	}
}
