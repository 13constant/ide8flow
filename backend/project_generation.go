package backend

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type projectGeneration struct {
	ImageDigest   string            `json:"imageDigest,omitempty"`
	Prompt        string            `json:"prompt"`
	Surface       string            `json:"surface"`
	Device        string            `json:"device"`
	Steps         []flowStep        `json:"steps"`
	PageIDs       []string          `json:"pageIds"`
	Completed     int               `json:"completed"`
	Direction     string            `json:"designDirection,omitempty"`
	Style         map[string]string `json:"sharedStyle,omitempty"`
	ModelAuthored bool              `json:"modelAuthored,omitempty"`
	PendingHTML   string            `json:"pendingHTML,omitempty"`
}

type generationCheckpoint struct {
	Page        screen    `json:"page"`
	LinkedPages []screen  `json:"linkedPages,omitempty"`
	Revision    int       `json:"revision"`
	Updated     time.Time `json:"updated"`
}

type flowWorkspace struct {
	ctx       context.Context
	review    contentReview
	app       *app
	projectID string
	owner     string
	root      string
	state     projectGeneration
	publish   func(generationCheckpoint)
}

func (a *app) prepareFlowWorkspace(owner, id string, input flowBrief, publish func(generationCheckpoint)) (*flowWorkspace, error) {
	root := filepath.Join(a.store.path+".projects", id)
	if err := a.prepareProjectDirectory(id); err != nil {
		return nil, err
	}
	state := projectGeneration{ImageDigest: input.Images.digest(), Prompt: input.Prompt, Device: input.Device, Surface: input.Surface}
	a.store.view(metadata(id), func(data snapshot) {
		saved := data.Projects[id].Generation
		if saved != nil && saved.Completed < len(saved.Steps) && saved.Prompt == input.Prompt &&
			saved.Surface == input.Surface && saved.Device == input.Device && saved.ImageDigest == state.ImageDigest {
			state = *saved
		}
	})
	return &flowWorkspace{app: a, projectID: id, owner: owner, root: root, state: state, publish: publish}, nil
}

func writeProjectArtifact(root, name string, content []byte) error {
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".writing-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(content)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (f *flowWorkspace) record() error {
	return f.app.store.change(metadata(f.projectID), func(data *snapshot) error {
		record := data.Projects[f.projectID]
		if role := record.role(f.owner); role != "owner" && role != "edit" {
			return denied
		}
		state := f.state
		record.Generation = &state
		data.Projects[f.projectID] = record
		return nil
	})
}

func (f *flowWorkspace) savePlan(steps []flowStep, direction string) error {
	if len(f.state.Steps) != 0 {
		return nil
	}
	if err := writeProjectArtifact(f.root, "BRIEF.md", []byte(f.state.Prompt+"\n")); err != nil {
		return err
	}
	f.state.Steps, f.state.Direction = steps, direction
	f.state.PageIDs = make([]string, len(steps))
	var outline strings.Builder
	fmt.Fprintf(&outline, "# Design plan\n\n%s\n\n", direction)
	for i, step := range steps {
		f.state.PageIDs[i] = token()
		fmt.Fprintf(&outline, "%d. %s\n   %s\n", i+1, step.Name, step.Purpose)
		if len(step.Skills) > 0 {
			fmt.Fprintf(&outline, "   Skills · %s\n", strings.Join(step.Skills, ", "))
		}
	}
	if err := writeProjectArtifact(f.root, "DESIGN-PLAN.md", []byte(outline.String())); err != nil {
		return err
	}
	return f.record()
}

func (f *flowWorkspace) savePage(index int, page screen, style map[string]string) error {
	if err := f.review.check(f.ctx, page.Name+"\n"+designWords(page.Design)); err != nil {
		return err
	}
	page.ID = f.state.PageIDs[index]
	updated := f.state
	updated.Completed, updated.Style = index+1, style
	updated.PendingHTML = ""
	if page.Design.SourceHTML != "" {
		page.Design.SourceRoutes = f.state.PageIDs
	}
	checkpoint, err := f.commitPage(index, page, updated)
	if err != nil {
		return err
	}
	f.state = updated
	f.publish(checkpoint)
	return nil
}

func (a *app) pendingGeneration(w http.ResponseWriter, r *http.Request) {
	owner := a.requireOwner(w, r)
	if owner == "" {
		return
	}
	var state *projectGeneration
	a.store.view(metadata(r.PathValue("id")), func(data snapshot) {
		record := data.Projects[r.PathValue("id")]
		if role := record.role(owner); role == "owner" || role == "edit" {
			state = record.Generation
		}
	})
	w.Header().Set("Cache-Control", "no-store")
	if state == nil || state.Completed >= len(state.Steps) {
		jsonResponse(w, http.StatusOK, nil)
		return
	}
	jsonResponse(w, http.StatusOK, struct {
		Prompt     string `json:"prompt"`
		Surface    string `json:"surface"`
		Device     string `json:"device"`
		Remaining  int    `json:"remaining"`
		WithImages bool   `json:"withImages,omitempty"`
	}{state.Prompt, state.Surface, state.Device, len(state.Steps) - state.Completed, state.ImageDigest != ""})
}

func (a *app) lockProjectGeneration(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.runningFlows == nil {
		a.runningFlows = make(map[string]bool)
	}
	if a.runningFlows[id] {
		return false
	}
	a.runningFlows[id] = true
	return true
}

func (a *app) unlockProjectGeneration(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.runningFlows, id)
}
