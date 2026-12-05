package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/alexeira/botline/internal/eventlog"
)

const schema = `
CREATE TABLE IF NOT EXISTS events (
	seq   INTEGER PRIMARY KEY AUTOINCREMENT,
	panel TEXT NOT NULL,
	event TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS events_by_panel ON events (panel, seq);
CREATE TABLE IF NOT EXISTS messages (
	id    TEXT PRIMARY KEY,
	panel TEXT NOT NULL
);`

type Entry struct {
	Seq int64
	eventlog.Event
}

var (
	ErrUnknownMessage = errors.New("unknown message id")
	// ErrCorrupt reports rows Since skipped because they did not parse; the
	// entries it returns with it are still good.
	ErrCorrupt = errors.New("unreadable events skipped")
)

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()
	db, err := sql.Open("sqlite", path+"?_busy_timeout=5000&_journal_mode=WAL&_synchronous=NORMAL&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	// One connection per process: goroutines queue in database/sql instead of
	// racing SQLite's busy handler, which is left for other processes.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Append writes in an immediate transaction: a deferred one that turns into
// a writer can get SQLITE_BUSY at once, without waiting for busy_timeout.
func (s *Store) Append(panel string, ev eventlog.Event) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	seq, err := appendTx(tx, panel, ev)
	if err != nil {
		return 0, err
	}
	return seq, tx.Commit()
}

func appendTx(tx *sql.Tx, panel string, ev eventlog.Event) (int64, error) {
	body, err := json.Marshal(ev)
	if err != nil {
		return 0, err
	}
	res, err := tx.Exec(`INSERT INTO events (panel, event) VALUES (?, ?)`, panel, string(body))
	if err != nil {
		return 0, err
	}
	if ev.Kind == eventlog.Sent {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO messages (id, panel) VALUES (?, ?)`, ev.ID, panel); err != nil {
			return 0, err
		}
	}
	return res.LastInsertId()
}

func (s *Store) Since(panel string, after int64) ([]Entry, int64, error) {
	rows, err := s.db.Query(`SELECT seq, event FROM events WHERE panel = ? AND seq > ? ORDER BY seq`, panel, after)
	if err != nil {
		return nil, after, err
	}
	defer rows.Close()
	var evs []Entry
	var bad []int64
	last := after
	for rows.Next() {
		var body string
		if err := rows.Scan(&last, &body); err != nil {
			return nil, after, err
		}
		e := Entry{Seq: last}
		if err := json.Unmarshal([]byte(body), &e.Event); err != nil {
			bad = append(bad, last)
			continue
		}
		evs = append(evs, e)
	}
	if err := rows.Err(); err != nil {
		return nil, after, err
	}
	if len(bad) > 0 {
		return evs, last, fmt.Errorf("%w: %v", ErrCorrupt, bad)
	}
	return evs, last, nil
}

func (s *Store) PanelOf(id string) (string, error) {
	var panel string
	err := s.db.QueryRow(`SELECT panel FROM messages WHERE id = ?`, id).Scan(&panel)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("%w: %s", ErrUnknownMessage, id)
	}
	return panel, err
}

type Panel struct {
	s    *Store
	name string
}

func (s *Store) Panel(name string) *Panel { return &Panel{s: s, name: name} }

func (p *Panel) Append(ev eventlog.Event) (int64, error) { return p.s.Append(p.name, ev) }

func (p *Panel) Since(after int64) ([]Entry, int64, error) { return p.s.Since(p.name, after) }
