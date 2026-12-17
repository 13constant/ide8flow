package backend

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"

	"ide8flow/backend/internal/workdb"
)

const schema = `
CREATE TABLE accounts (id TEXT PRIMARY KEY, email TEXT NOT NULL, payload BLOB NOT NULL) WITHOUT ROWID;
CREATE UNIQUE INDEX account_email ON accounts(email) WHERE email<>'';
CREATE TABLE sessions (id TEXT PRIMARY KEY, expires INTEGER NOT NULL, payload BLOB NOT NULL) WITHOUT ROWID;
CREATE INDEX session_expiry ON sessions(expires);
CREATE TABLE projects (id TEXT PRIMARY KEY, owner TEXT NOT NULL, name TEXT NOT NULL,
 updated TEXT NOT NULL, revision INTEGER NOT NULL, screen_count INTEGER NOT NULL,
 share TEXT NOT NULL, access BLOB NOT NULL, payload BLOB NOT NULL);
CREATE INDEX project_owner ON projects(owner);
CREATE UNIQUE INDEX project_share ON projects(share) WHERE share<>'';
CREATE TABLE screens(project TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
 id TEXT NOT NULL, position INTEGER NOT NULL, payload BLOB NOT NULL, PRIMARY KEY(project,id));
CREATE INDEX screen_order ON screens(project,position);
CREATE TABLE grants(id TEXT PRIMARY KEY, project TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE, member TEXT NOT NULL) WITHOUT ROWID;
CREATE INDEX grant_project ON grants(project);
CREATE INDEX project_member ON grants(member,project);
PRAGMA user_version=1;`

var errInvalidStore = errors.New("inconsistent project data")

type store struct {
	responses workdb.Cache[responseKey]
	path      string
	db        *workdb.DB
}

// Keep the original path as the base for credential and project sidecars.
// The old JSON stays untouched. Never re-import it after the first commit.
func newStore(path string) (*store, error) {
	db, err := workdb.Open(path + ".sqlite")
	if err != nil {
		return nil, err
	}
	s := &store{db: db, path: path}
	s.responses.Limit = 16 << 20
	err = db.Update(func(tx *sql.Tx) error {
		var version int
		if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
			return err
		}
		switch version {
		case 0:
			if _, err := tx.Exec(schema); err != nil {
				return err
			}
			if err := importLegacy(tx, path); err != nil {
				return err
			}
		case 1:
		default:
			return fmt.Errorf("unsupported workspace schema %d", version)
		}
		return removeLegacyStarterProjects(tx)
	})
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *store) Close() error { return s.db.Close() }

func importLegacy(tx *sql.Tx, path string) error {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	var src snapshot
	dec := json.NewDecoder(file)
	if err := dec.Decode(&src); err != nil {
		return fmt.Errorf("read legacy workspace: %w", err)
	}
	if dec.Decode(new(any)) != io.EOF || src.Projects == nil {
		return errInvalidStore
	}
	if _, err := persist(tx, emptySnapshot(), src); err != nil {
		return fmt.Errorf("migrate workspace: %w", err)
	}
	// Verify each migrated project before committing, including grants, notes,
	// unfinished generations and page order. Keep peak memory to one extra project.
	for id, want := range src.Projects {
		check, err := load(tx, withPages(id))
		if err != nil {
			return err
		}
		got := check.Projects[id]
		got.Count = 0
		if want.Data.Screens == nil {
			want.Data.Screens = []screen{}
		}
		if !reflect.DeepEqual(got, want) {
			return fmt.Errorf("project migration verification: %w", errInvalidStore)
		}
	}
	return nil
}

func removeLegacyStarterProjects(tx *sql.Tx) error {
	starter := legacyStarterProject()
	var ids []string
	if err := readRows(tx, "SELECT id FROM projects WHERE name=? AND revision=1 AND share='' AND screen_count=?", []any{starter.Name, len(starter.Screens)}, func(rows *sql.Rows) error {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
		return nil
	}); err != nil {
		return err
	}
	for _, id := range ids {
		d, err := load(tx, withPages(id))
		if err != nil {
			return err
		}
		r := d.Projects[id]
		if r.Data.Brief == starter.Brief && len(r.Access) == 0 && reflect.DeepEqual(r.Data.Screens, starter.Screens) {
			if _, err := tx.Exec("DELETE FROM projects WHERE id=?", id); err != nil {
				return err
			}
		}
	}
	return nil
}

// Offline export for a consistent JSON backup, including session ciphertext.
// Never overwrite an existing file, particularly the pre-migration snapshot.
func (s *store) exportSnapshot(path string) error {
	data, err := s.fetch(scope{all: true, pages: true})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(path)
	}
	return err
}
