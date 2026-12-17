package backend

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"time"
)

// A missing order means the screen set is unchanged. A complete order is
// required for additions, removal or reordering. The revision is mandatory.
type projectPatch struct {
	Revision int      `json:"revision"`
	Name     *string  `json:"name,omitempty"`
	Brief    *string  `json:"brief,omitempty"`
	Screens  []screen `json:"screens,omitempty"`
	Order    []string `json:"order,omitempty"`
}

var badPatch = apiError{400, "Check the changed screens and their links."}

func (delta projectPatch) apply(p project) (project, error) {
	if p.Revision != delta.Revision {
		return project{}, conflict
	}
	if delta.Name != nil {
		p.Name = *delta.Name
	}
	if delta.Brief != nil {
		p.Brief = *delta.Brief
	}
	if !validText(p.Name, 96) {
		return project{}, badPatch
	}
	byID := make(map[string]screen, len(p.Screens))
	for _, page := range p.Screens {
		byID[page.ID] = page
	}
	changed := make(map[string]bool, len(delta.Screens))
	for _, page := range delta.Screens {
		if changed[page.ID] || !validScreen(page) {
			return project{}, badPatch
		}
		if _, exists := byID[page.ID]; !exists && delta.Order == nil {
			return project{}, badPatch
		}
		changed[page.ID] = true
		byID[page.ID] = page
	}
	if delta.Order != nil {
		pages := make([]screen, 0, len(delta.Order))
		for _, id := range delta.Order {
			page, exists := byID[id]
			if !exists {
				return project{}, badPatch
			}
			delete(byID, id)
			delete(changed, id)
			pages = append(pages, page)
		}
		if len(changed) > 0 {
			return project{}, badPatch
		}
		p.Screens = pages
	} else {
		p.Screens = delta.Screens
	}
	return p, nil
}

// For ordinary edits fetch only the rows addressed by the client. Reading a
// 100-page project should not be a prerequisite to changing a single label.
func readChanges(tx *sql.Tx, id string, delta projectPatch) ([]screen, error) {
	pages := make([]screen, 0, len(delta.Screens))
	for _, update := range delta.Screens {
		var raw []byte
		err := tx.QueryRow("SELECT payload FROM screens WHERE project=? AND id=?", id, update.ID).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, badPatch
		}
		if err != nil {
			return nil, err
		}
		if update.Link != "" {
			if update.Link == update.ID {
				return nil, badPatch
			}
			var exists int
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM screens WHERE project=? AND id=?)", id, update.Link).Scan(&exists); err != nil {
				return nil, err
			}
			if exists == 0 {
				return nil, badPatch
			}
		}
		var page screen
		if err := json.Unmarshal(raw, &page); err != nil {
			return nil, err
		}
		pages = append(pages, page)
	}
	return pages, nil
}

func (a *app) patchProject(w http.ResponseWriter, r *http.Request) {
	owner := a.requireOwner(w, r)
	if owner == "" {
		return
	}
	id := r.PathValue("id")
	var delta projectPatch
	if !decodeJSON(w, r.Body, &delta) {
		return
	}
	var prior projectRecord
	data, err := a.store.fetch(metadata(id))
	if err != nil {
		fail(w, err)
		return
	}
	prior = data.Projects[id]
	if err := canChange(prior, owner, delta.Revision); err != nil {
		fail(w, err)
		return
	}
	review := a.reviewer(owner)
	if delta.Name != nil || delta.Brief != nil {
		title, brief := prior.Data.Name, prior.Data.Brief
		if delta.Name != nil {
			title = *delta.Name
		}
		if delta.Brief != nil {
			brief = *delta.Brief
		}
		if err := review.check(r.Context(), title+"\n"+brief); err != nil {
			fail(w, err)
			return
		}
	}
	for _, page := range delta.Screens {
		if err := review.check(r.Context(), page.Name+"\n"+designWords(page.Design)); err != nil {
			fail(w, err)
			return
		}
	}
	var saved project
	err = a.store.db.Update(func(tx *sql.Tx) error {
		d, err := load(tx, scope{project: id, user: owner, pages: delta.Order != nil})
		if err != nil {
			return err
		}
		rec := d.Projects[id]
		if err := canChange(rec, owner, delta.Revision); err != nil {
			return err
		}
		before := rec.Data
		if delta.Order == nil {
			before.Screens, err = readChanges(tx, id, delta)
			if err != nil {
				return err
			}
		}
		next, err := delta.apply(before)
		if err != nil {
			return err
		}
		if delta.Order != nil && !validLinks(next.Screens) {
			return badPatch
		}
		actor := d.Accounts[owner].Email
		if actor == "" {
			actor = "Workspace owner"
		}
		summary := summarizeChange(before, next)
		if delta.Order == nil {
			for i, page := range next.Screens {
				if reflect.DeepEqual(page, before.Screens[i]) {
					continue
				}
				b, err := json.Marshal(page)
				if err != nil {
					return err
				}
				if _, err = tx.Exec("UPDATE screens SET payload=? WHERE project=? AND id=?", b, id, page.ID); err != nil {
					return err
				}
			}
		}
		if err := a.syncPageSources(before, next); err != nil {
			return err
		}
		saved = next
		if delta.Order == nil {
			saved.Screens = nil
		}
		updated := recordChange(rec, saved, "human", actor, summary)
		saved = updated.Data
		return putProject(tx, rec, updated, false, false)
	})
	if err != nil {
		fail(w, err)
		return
	}
	a.store.db.Notify(id)
	jsonResponse(w, 200, struct {
		Revision int       `json:"revision"`
		Updated  time.Time `json:"updated"`
	}{saved.Revision, saved.Updated})
}

func canChange(rec projectRecord, user string, revision int) error {
	switch rec.role(user) {
	case "":
		return notFound
	case "view":
		return denied
	}
	if rec.Data.Revision != revision {
		return conflict
	}
	return nil
}

func validScreen(item screen) bool {
	return strings.TrimSpace(item.Name) != "" && validText(item.ID, 80) && item.Width >= 240 && item.Width <= 2560 && item.Height >= 280 && item.Height <= 2400 && validSurface(item.Surface) && validDesign(item.Design)
}

func validLinks(pages []screen) bool {
	ids := make(map[string]bool, len(pages))
	for _, page := range pages {
		if ids[page.ID] {
			return false
		}
		ids[page.ID] = true
	}
	for _, page := range pages {
		if page.Link != "" && (page.Link == page.ID || !ids[page.Link]) {
			return false
		}
	}
	return true
}
