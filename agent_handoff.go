package main

import (
	"archive/zip"
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"net/http"
)

//go:embed agentkit/AGENTS.md agentkit/.agents/skills/*/SKILL.md agentkit/.agents/licenses/*
var agentKit embed.FS

func kitFiles() ([]string, error) {
	paths, err := fs.Glob(agentKit, "agentkit/.agents/skills/*/SKILL.md")
	if err != nil {
		return nil, err
	}
	licenses, err := fs.Glob(agentKit, "agentkit/.agents/licenses/*")
	return append(paths, licenses...), err
}

func projectInstructions(p project) string {
	template, _ := agentKit.ReadFile("agentkit/AGENTS.md")
	return fmt.Sprintf("%s\n## Project ID\n\n`%s`\n", template, p.ID)
}

func (a *app) agentInstructions(w http.ResponseWriter, r *http.Request) {
	project, ok := a.projectForAgent(requestKey(r))
	if !ok {
		fail(w, invalidKey)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = fmt.Fprint(w, projectInstructions(project.Project))
}

// Read only published skills from the embedded catalog. Never use the
// requested name as a filesystem path.
func (a *app) agentSkill(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.projectForAgent(requestKey(r)); !ok {
		fail(w, invalidKey)
		return
	}
	for _, skill := range skillCatalog {
		if skill.name == r.PathValue("name") {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			_, _ = w.Write(skill.content)
			return
		}
	}
	fail(w, notFound)
}

func (a *app) downloadAgentKit(w http.ResponseWriter, r *http.Request) {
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
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	err := writeAgentKit(writer, p)
	if err == nil {
		err = writeProjectNotes(writer, notes, false)
	}
	if err == nil {
		err = writer.Close()
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="ide8flow-agent-kit.zip"`)
	_, _ = w.Write(data.Bytes())
}

func writeAgentKit(writer *zip.Writer, p project) error {
	entry, err := writer.Create("AGENTS.md")
	if err != nil {
		return err
	}
	if _, err := fmt.Fprint(entry, projectInstructions(p)); err != nil {
		return err
	}
	paths, err := kitFiles()
	if err != nil {
		return err
	}
	for _, path := range paths {
		content, err := agentKit.ReadFile(path)
		if err != nil {
			return err
		}
		entry, err := writer.Create(path[len("agentkit/"):])
		if err != nil {
			return err
		}
		if _, err := entry.Write(content); err != nil {
			return err
		}
	}
	return nil
}
