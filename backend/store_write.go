package backend

import (
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"time"
)

func (s *store) change(q scope, fn func(*snapshot) error) error {
	if q.catalog {
		return errors.New("cannot write from a summary")
	}
	var notify []string
	err := s.db.Update(func(tx *sql.Tx) error {
		before, err := load(tx, q)
		if err != nil {
			return err
		}
		next := before.clone()
		if err := fn(&next); err != nil {
			return err
		}
		notify, err = persist(tx, before, next)
		return err
	})
	if err == nil {
		for _, id := range notify {
			s.db.Notify(id)
		}
	}
	return err
}

func persist(tx *sql.Tx, before, after snapshot) ([]string, error) {
	for id, item := range after.Accounts {
		if old, ok := before.Accounts[id]; ok && old == item {
			continue
		}
		b, err := json.Marshal(item)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec(`INSERT INTO accounts(id,email,payload) VALUES(?,?,?)
    ON CONFLICT(id) DO UPDATE SET email=excluded.email,payload=excluded.payload`, id, item.Email, b); err != nil {
			return nil, err
		}
	}
	for id := range before.Sessions {
		if _, ok := after.Sessions[id]; !ok {
			if _, err := tx.Exec("DELETE FROM sessions WHERE id=?", id); err != nil {
				return nil, err
			}
		}
	}
	for id, item := range after.Sessions {
		if old, ok := before.Sessions[id]; ok && reflect.DeepEqual(old, item) {
			continue
		}
		b, err := json.Marshal(item)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec(`INSERT INTO sessions(id,expires,payload) VALUES(?,?,?)
    ON CONFLICT(id) DO UPDATE SET expires=excluded.expires,payload=excluded.payload`, id, item.Expires.Unix(), b); err != nil {
			return nil, err
		}
	}
	if len(after.Sessions) > 0 {
		if _, err := tx.Exec("DELETE FROM sessions WHERE expires<=?", time.Now().Unix()); err != nil {
			return nil, err
		}
	}
	var notify []string
	for id := range before.Projects {
		if _, ok := after.Projects[id]; !ok {
			if _, err := tx.Exec("DELETE FROM projects WHERE id=?", id); err != nil {
				return nil, err
			}
			notify = append(notify, id)
		}
	}
	for id, r := range after.Projects {
		old, exists := before.Projects[id]
		if exists && reflect.DeepEqual(old, r) {
			continue
		}
		if id == "" || id != r.Data.ID {
			return nil, errInvalidStore
		}
		changedAccess := !reflect.DeepEqual(old.Access, r.Access)
		if err := putProject(tx, old, r, !exists, changedAccess); err != nil {
			return nil, err
		}
		if changedAccess || old.Data.Revision != r.Data.Revision || old.Share != r.Share || old.SharePolicy != r.SharePolicy {
			notify = append(notify, id)
		}
	}
	return notify, nil
}

func putProject(tx *sql.Tx, old, r projectRecord, create, changedAccess bool) error {
	p := r.Data
	if p.Screens != nil {
		r.Count = len(p.Screens)
	}
	// Only metadata goes in the projects row. A checkpoint or permission
	// update never needs to read, validate or write the HTML of other screens.
	r.Data.Screens = nil
	body, err := json.Marshal(r)
	if err != nil {
		return err
	}
	access, err := json.Marshal(r.Access)
	if err != nil {
		return err
	}
	stamp, err := p.Updated.MarshalText()
	if err != nil {
		return err
	}
	stmt := `INSERT INTO projects(id,owner,name,updated,revision,screen_count,share,access,payload) VALUES(?,?,?,?,?,?,?,?,?)`
	if !create {
		stmt += ` ON CONFLICT(id) DO UPDATE SET owner=excluded.owner,name=excluded.name,updated=excluded.updated,
   revision=excluded.revision,screen_count=excluded.screen_count,share=excluded.share,access=excluded.access,payload=excluded.payload`
	}
	if _, err = tx.Exec(stmt, p.ID, r.Owner, p.Name, string(stamp), p.Revision, r.Count, r.Share, access, body); err != nil {
		return err
	}
	if changedAccess {
		if _, err := tx.Exec("DELETE FROM grants WHERE project=?", p.ID); err != nil {
			return err
		}
		for _, g := range r.Access {
			member := ""
			if g.Kind == "human" {
				member = g.Member
			}
			if _, err := tx.Exec("INSERT INTO grants(id,project,member) VALUES(?,?,?)", g.ID, p.ID, member); err != nil {
				return err
			}
		}
	}
	if p.Screens == nil {
		return nil
	}
	return putScreens(tx, p.ID, old.Data.Screens, p.Screens) // No writes for unchanged screens.
}

func putScreens(tx *sql.Tx, id string, before, after []screen) error {
	positions := make(map[string]int, len(before))
	for i, page := range before {
		positions[page.ID] = i
	}
	for pos, page := range after {
		old, ok := positions[page.ID]
		delete(positions, page.ID)
		if ok && reflect.DeepEqual(before[old], page) {
			if old != pos {
				if _, err := tx.Exec("UPDATE screens SET position=? WHERE project=? AND id=?", pos, id, page.ID); err != nil {
					return err
				}
			}
			continue
		}
		b, err := json.Marshal(page)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(`INSERT INTO screens(project,id,position,payload) VALUES(?,?,?,?)
      ON CONFLICT(project,id) DO UPDATE SET position=excluded.position,payload=excluded.payload`, id, page.ID, pos, b); err != nil {
			return err
		}
	}
	for removed := range positions {
		if _, err := tx.Exec("DELETE FROM screens WHERE project=? AND id=?", id, removed); err != nil {
			return err
		}
	}
	return nil
}
