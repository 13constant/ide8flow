package backend

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// Append a checkpoint and connect only the edges that become available with
// this page. Other page documents stay on disk, even for a long-running flow.
func (f *flowWorkspace) commitPage(index int, page screen, updated projectGeneration) (generationCheckpoint, error) {
	var checkpoint generationCheckpoint
	if !validScreen(page) || page.Link != "" {
		return checkpoint, badPatch
	}
	err := f.app.store.db.Update(func(tx *sql.Tx) error {
		data, err := load(tx, metadata(f.projectID))
		if err != nil {
			return err
		}
		rec := data.Projects[f.projectID]
		if role := rec.role(f.owner); role != "owner" && role != "edit" {
			return denied
		}
		if rec.Generation == nil || rec.Generation.Completed != index || len(rec.Generation.PageIDs) <= index || rec.Generation.PageIDs[index] != page.ID {
			return conflict
		}
		previous, next := rec.Data, rec.Data
		next.Brief = updated.Prompt
		for i, id := range updated.PageIDs[:updated.Completed] {
			dest := flowDestination(updated.Steps[i].Next, i, len(updated.Steps))
			if dest >= updated.Completed || (i != index && dest != index) {
				continue
			}
			// Exactly one endpoint is the new page. A human may have deleted
			// or rewired the other endpoint since the last checkpoint.
			otherID := id
			if i == index {
				otherID = updated.PageIDs[dest]
			}
			var body []byte
			err := tx.QueryRow("SELECT payload FROM screens WHERE project=? AND id=?", f.projectID, otherID).Scan(&body)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			var other screen
			if err := json.Unmarshal(body, &other); err != nil {
				return err
			}
			source, target := &other, &page
			if i == index {
				source, target = &page, &other
			}
			if source.Link != "" {
				continue
			}
			if i != index {
				previous.Screens = append(previous.Screens, other)
			}
			source.Link = target.ID
			if strings.TrimSpace(source.Design.Action) == "" {
				source.Design.Action = target.Name
			}
			if i == index {
				continue
			}
			checkpoint.LinkedPages = append(checkpoint.LinkedPages, other)
			payload, err := json.Marshal(other)
			if err != nil {
				return err
			}
			if _, err = tx.Exec("UPDATE screens SET payload=? WHERE project=? AND id=?", payload, f.projectID, other.ID); err != nil {
				return err
			}
		}
		payload, err := json.Marshal(page)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT INTO screens(project,id,position,payload) VALUES(?,?,?,?)", f.projectID, page.ID, rec.Count, payload); err != nil {
			return err
		}
		next.Screens = append(checkpoint.LinkedPages, page)
		if err = f.app.syncPageSources(previous, next); err != nil {
			return err
		}
		next.Screens = nil
		saved := recordChange(rec, next, "agent", "ide8flow", "Generated "+page.Name)
		saved.Generation = &updated
		saved.Count++
		checkpoint.Page = page
		checkpoint.Revision = saved.Data.Revision
		checkpoint.Updated = saved.Data.Updated
		return putProject(tx, rec, saved, false, false)
	})
	if err == nil {
		f.app.store.db.Notify(f.projectID)
	}
	return checkpoint, err
}
