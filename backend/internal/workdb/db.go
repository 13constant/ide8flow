// Package workdb provides a small SQLite transaction and change notification
// layer for a single-process application. Payloads and schema belong to callers.
package workdb

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

type DB struct {
	read, write *sql.DB
	events      Hub
}

// Open separates read-only transactions from the single writer. FULL keeps
// the commit durable. No SQLite connection can upgrade a read to a write.
func Open(path string) (*DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(absolute, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	name := filepath.ToSlash(absolute)
	if runtime.GOOS == "windows" && !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	uri := url.URL{Scheme: "file", Path: name}
	base := uri.String() + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)&_pragma=cache_size(-4096)"
	writer, err := sql.Open("sqlite", base+"&_txlock=immediate&_pragma=synchronous(FULL)&_pragma=journal_size_limit(8388608)")
	if err != nil {
		return nil, err
	}
	writer.SetMaxOpenConns(1)
	var mode string
	if err = writer.QueryRow("PRAGMA journal_mode=WAL").Scan(&mode); err != nil || mode != "wal" {
		writer.Close()
		if err == nil {
			err = fmt.Errorf("unexpected SQLite journal mode: %s", mode)
		}
		return nil, err
	}
	reader, err := sql.Open("sqlite", base+"&_pragma=query_only(ON)")
	if err != nil {
		writer.Close()
		return nil, err
	}
	n := min(max(runtime.GOMAXPROCS(0), 2), 4)
	reader.SetMaxOpenConns(n)
	reader.SetMaxIdleConns(n)
	return &DB{read: reader, write: writer}, nil
}

func (d *DB) Close() error                                  { return errors.Join(d.read.Close(), d.write.Close()) }
func (d *DB) View(fn func(*sql.Tx) error) error             { return transact(d.read, fn) }
func (d *DB) Update(fn func(*sql.Tx) error) error           { return transact(d.write, fn) }
func (d *DB) Subscribe(id string) (<-chan struct{}, func()) { return d.events.Subscribe(id) }
func (d *DB) Notify(id string)                              { d.events.Notify(id) }

func transact(db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Hub coalesces notifications. Each listener reads the latest committed state,
// so a slow client never holds a transaction open or accumulates a backlog.
type Hub struct {
	mu   sync.Mutex
	subs map[string]map[chan struct{}]struct{}
}

func (h *Hub) Subscribe(id string) (<-chan struct{}, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs == nil {
		h.subs = make(map[string]map[chan struct{}]struct{})
	}
	if h.subs[id] == nil {
		h.subs[id] = make(map[chan struct{}]struct{})
	}
	ch := make(chan struct{}, 1)
	h.subs[id][ch] = struct{}{}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subs[id], ch)
		if len(h.subs[id]) == 0 {
			delete(h.subs, id)
		}
	}
}
func (h *Hub) Notify(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[id] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
