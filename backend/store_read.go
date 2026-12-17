package backend

import (
	"database/sql"
	"encoding/json"
	"log"
	"maps"
	"strings"
)

// A transaction only materializes the requested records. Project metadata and
// individual screens are separate rows. No screen contents live in a global map.
type scope struct {
	project, user, session, email, member, grant, share string
	pages, members, all, catalog                        bool
}

func metadata(id string) scope  { return scope{project: id} }
func withPages(id string) scope { return scope{project: id, pages: true} }
func byGrant(raw string, pages bool) scope {
	id, _, _ := strings.Cut(raw, ".")
	return scope{grant: id, pages: pages}
}
func emptySnapshot() snapshot {
	return snapshot{
		Accounts: make(map[string]account), Sessions: make(map[string]session), Projects: make(map[string]projectRecord),
	}
}
func (d snapshot) clone() snapshot {
	return snapshot{Accounts: maps.Clone(d.Accounts), Sessions: maps.Clone(d.Sessions), Projects: maps.Clone(d.Projects)}
}
func grantID(raw string) string { id, _, _ := strings.Cut(raw, "."); return id }

func readRows(tx *sql.Tx, stmt string, args []any, consume func(*sql.Rows) error) error {
	rows, err := tx.Query(stmt, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := consume(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func readObjects[T any](tx *sql.Tx, stmt string, args []any, out map[string]T) error {
	return readRows(tx, stmt, args, func(rows *sql.Rows) error {
		var key string
		var buf []byte
		if err := rows.Scan(&key, &buf); err != nil {
			return err
		}
		var obj T
		if err := json.Unmarshal(buf, &obj); err != nil {
			return err
		}
		out[key] = obj
		return nil
	})
}

func load(tx *sql.Tx, q scope) (snapshot, error) {
	data := emptySnapshot()
	if q.all || q.session != "" {
		stmt, args := "SELECT id, payload FROM sessions", []any{}
		if !q.all {
			stmt += " WHERE id=?"
			args = append(args, q.session)
		}
		if err := readObjects(tx, stmt, args, data.Sessions); err != nil {
			return data, err
		}
	}
	if q.all || q.user != "" || q.email != "" || q.members {
		stmt, args := "SELECT id,payload FROM accounts", []any{}
		if !q.all {
			stmt += " WHERE id=? OR (email=? AND email<>'')"
			args = append(args, q.user, q.email)
			if q.members {
				stmt += " OR id IN (SELECT member FROM grants WHERE project=? AND member<>'')"
				args = append(args, q.project)
			}
		}
		if err := readObjects(tx, stmt, args, data.Accounts); err != nil {
			return data, err
		}
	}
	var where string
	var args []any
	switch {
	case q.all:
	case q.project != "":
		where = " WHERE id=?"
		args = []any{q.project}
	case q.member != "":
		where = " WHERE id IN (SELECT id FROM projects WHERE owner=? UNION SELECT project FROM grants WHERE member=?)"
		args = []any{q.member, q.member}
	case q.share != "":
		where = " WHERE share=? AND share<>''"
		args = []any{q.share}
	case q.grant != "":
		where = " WHERE id=(SELECT project FROM grants WHERE id=?)"
		args = []any{q.grant}
	default:
		return data, nil
	}
	if q.catalog {
		// The home page and project switcher need only titles and counts.
		return data, readRows(tx, "SELECT id,owner,name,updated,revision,screen_count,access FROM projects"+where, args, func(rows *sql.Rows) error {
			var r projectRecord
			var updated string
			var access []byte
			p := &r.Data
			if err := rows.Scan(&p.ID, &r.Owner, &p.Name, &updated, &p.Revision, &r.Count, &access); err != nil {
				return err
			}
			if err := p.Updated.UnmarshalText([]byte(updated)); err != nil {
				return err
			}
			if err := json.Unmarshal(access, &r.Access); err != nil {
				return err
			}
			data.Projects[p.ID] = r
			return nil
		})
	}
	if err := readRows(tx, "SELECT id,screen_count,payload FROM projects"+where, args, func(rows *sql.Rows) error {
		var key string
		var buf []byte
		var r projectRecord
		if err := rows.Scan(&key, &r.Count, &buf); err != nil {
			return err
		}
		if err := json.Unmarshal(buf, &r); err != nil {
			return err
		}
		if q.pages {
			r.Data.Screens = make([]screen, 0, r.Count)
		}
		data.Projects[key] = r
		return nil
	}); err != nil {
		return data, err
	}
	if !q.pages || len(data.Projects) == 0 {
		return data, nil
	}
	for id, r := range data.Projects {
		err := readRows(tx, "SELECT payload FROM screens WHERE project=? ORDER BY position", []any{id}, func(rows *sql.Rows) error {
			var buf []byte
			if err := rows.Scan(&buf); err != nil {
				return err
			}
			var page screen
			if err := json.Unmarshal(buf, &page); err != nil {
				return err
			}
			r.Data.Screens = append(r.Data.Screens, page)
			return nil
		})
		if err != nil {
			return data, err
		}
		if len(r.Data.Screens) != r.Count {
			return data, errInvalidStore
		}
		data.Projects[id] = r
	}
	return data, nil
}

func (s *store) fetch(q scope) (snapshot, error) {
	var data snapshot
	err := s.db.View(func(tx *sql.Tx) error { var err error; data, err = load(tx, q); return err })
	return data, err
}
func (s *store) view(q scope, fn func(snapshot)) {
	data, err := s.fetch(q)
	if err != nil {
		// Never expose a partially decoded record or grant on a read error.
		log.Printf("Workspace read: %v", err)
		fn(emptySnapshot())
		return
	}
	fn(data)
}
func (s *store) projectIDs() ([]string, error) {
	var ids []string
	err := s.db.View(func(tx *sql.Tx) error {
		return readRows(tx, "SELECT id FROM projects", nil, func(rows *sql.Rows) error {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
			return nil
		})
	})

	return ids, err
}
