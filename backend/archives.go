package backend

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
)

var exportName = regexp.MustCompile(`^(?:[a-z0-9-]{1,90}\.html|DESIGN\.md)$`)

func (a *app) exportFrontend(w http.ResponseWriter, r *http.Request) {
	owner := a.requireOwner(w, r)
	if owner == "" {
		return
	}
	var p project
	var notes *projectNotes
	a.store.view(metadata(r.PathValue("id")), func(data snapshot) {
		record := data.Projects[r.PathValue("id")]
		if record.role(owner) != "" {
			p = record.Data
			notes = record.Notes
		}
	})
	if p.ID == "" {
		fail(w, notFound)
		return
	}
	var input struct {
		Files []struct {
			Name    string
			Content string
		}
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF || len(input.Files) < 1 {
		fail(w, apiError{http.StatusBadRequest, "The frontend archive has invalid files."})
		return
	}
	names := make(map[string]bool, len(input.Files))
	for _, item := range input.Files {
		if !exportName.MatchString(item.Name) || names[item.Name] {
			fail(w, apiError{http.StatusBadRequest, "The frontend archive has invalid filenames."})
			return
		}
		if err := a.reviewer(owner).check(r.Context(), reviewHTML(item.Content)); err != nil {
			fail(w, err)
			return
		}
		names[item.Name] = true
	}
	if !names["index.html"] {
		fail(w, apiError{http.StatusBadRequest, "The frontend archive must contain index.html."})
		return
	}
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for _, item := range input.Files {
		entry, err := writer.Create(item.Name)
		if err == nil {
			if item.Name == "DESIGN.md" && notes != nil && notes.Design != "" {
				item.Content += "\n\n" + notes.Design
			}
			_, err = io.WriteString(entry, item.Content)
		}
		if err != nil {
			fail(w, err)
			return
		}
	}
	if err := writeProjectNotes(writer, notes, names["DESIGN.md"]); err != nil {
		fail(w, err)
		return
	}
	if err := writeAgentKit(writer, p); err != nil {
		fail(w, err)
		return
	}
	if err := writer.Close(); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="ide8flow-frontend.zip"`)
	_, _ = w.Write(data.Bytes())
}
