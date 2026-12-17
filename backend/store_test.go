package backend

import (
	"path/filepath"
	"testing"
)

func testStore(t *testing.T, path string) (*store, error) {
	t.Helper()
	s, err := newStore(path)
	if err == nil {
		t.Cleanup(func() { s.Close() })
	}
	return s, err
}

func seedStore(t *testing.T, data snapshot) *store {
	t.Helper()
	db, err := testStore(t, filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = db.update(func(d *snapshot) error { *d = data; return nil }); err != nil {
		t.Fatal(err)
	}
	return db
}

// Full workspace helpers are reserved for integration fixtures.
func (s *store) update(fn func(*snapshot) error) error {
	return s.change(scope{all: true, pages: true}, fn)
}
func (s *store) read(fn func(snapshot)) { s.view(scope{all: true, pages: true}, fn) }
