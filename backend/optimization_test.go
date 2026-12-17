package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIncrementalProjectChanges(t *testing.T) {
	a, p := privateTestApp(t)
	h := a.routes()
	url := "/api/projects/" + p.ID
	fetch := func() project {
		var data projectView
		res := apiCall(t, h, "owner", "GET", url, nil, 200)
		if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil || data.Role != "owner" {
			t.Fatal("bad response")
		}
		return data.Project
	}
	initial := fetch()
	summary := apiCall(t, h, "owner", "GET", "/api/workspace?summary=1", nil, 200)
	if strings.Contains(summary.Body.String(), p.Screens[0].Design.Title) || !strings.Contains(summary.Body.String(), `"screens":null`) {
		t.Fatal("summary includes screens")
	}
	sub, cancel := a.store.db.Subscribe(p.ID)
	defer cancel()
	page := initial.Screens[1]
	page.Name = "Second"
	patch := projectPatch{Revision: p.Revision, Screens: []screen{page}}
	apiCall(t, h, "other", "PATCH", url, patch, 404)
	apiCall(t, h, "owner", "PATCH", url, patch, 200)
	apiCall(t, h, "owner", "PATCH", url, patch, 409)
	select {
	case <-sub:
	default:
		t.Fatal("no commit notification")
	}
	saved := fetch()
	if len(saved.Screens) != 2 || saved.Screens[0].Name != initial.Screens[0].Name || saved.Screens[1].Name != "Second" {
		t.Fatal("wrong page changed")
	}
	apiCall(t, h, "other", "GET", url, nil, 404)
	page.Link = "absent"
	apiCall(t, h, "owner", "PATCH", url, projectPatch{Revision: saved.Revision, Screens: []screen{page}}, 400)
	page.Link = ""
	page.ID = "third"
	apiCall(t, h, "owner", "PATCH", url, projectPatch{Revision: saved.Revision, Screens: []screen{page}, Order: []string{"third", "mobile", "desktop"}}, 200)
	saved = fetch()
	if len(saved.Screens) != 3 || saved.Screens[2].ID != "desktop" {
		t.Fatal("order lost")
	}
	apiCall(t, h, "owner", "PATCH", url, map[string]any{"revision": saved.Revision, "order": []string{}}, 200)
	if got := fetch(); got.Screens == nil || len(got.Screens) != 0 {
		t.Fatal("empty order ignored")
	}
}
func TestCompetingEdits(t *testing.T) {
	a, p := privateTestApp(t)
	h := a.routes()
	var wg sync.WaitGroup
	codes := make(chan int, 8)
	for range cap(codes) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			raw, _ := json.Marshal(map[string]any{"revision": p.Revision, "name": "New name"})
			r := httptest.NewRequest("PATCH", "/api/projects/"+p.ID, bytes.NewReader(raw))
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "owner"})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			codes <- w.Code
		}()
	}
	wg.Wait()
	close(codes)
	wins := 0
	for code := range codes {
		if code == 200 {
			wins++
		} else if code != 409 {
			t.Fatal(code)
		}
	}
	if wins != 1 {
		t.Fatalf("%d simultaneous writes committed", wins)
	}
}
func TestMigrationRetryAndExport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspace.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if s, err := newStore(path); err == nil {
		s.Close()
		t.Fatal("imported truncated file")
	}
	p := blankProject("Saved design")
	d := emptySnapshot()
	d.Projects[p.ID] = projectRecord{Owner: "o", Data: p, Generation: &projectGeneration{PendingHTML: "draft"}}
	raw, _ := json.Marshal(d)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := testStore(t, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.exportSnapshot(path); err == nil {
		t.Fatal("overwrote original")
	}
	if err := s.exportSnapshot(path + ".backup"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path + ".backup")
	if err != nil || !bytes.Equal(bytes.TrimSpace(got), raw) {
		t.Fatal("export mismatch")
	}
	if err = s.change(metadata(p.ID), func(d *snapshot) error {
		r := d.Projects[p.ID]
		r.Data.Name = "Edited"
		d.Projects[p.ID] = r
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	reopened, err := testStore(t, path)
	if err != nil {
		t.Fatal(err)
	}
	state, err := reopened.fetch(metadata(p.ID))
	if err != nil || state.Projects[p.ID].Data.Name != "Edited" {
		t.Fatal("stale JSON reimported")
	}
}
func TestQueueCancellation(t *testing.T) {
	t.Setenv("IDE8FLOW_GENERATION_WORKERS", "1")
	a, p := privateTestApp(t)
	r := httptest.NewRequest("POST", "/", nil)
	g := generator{}
	if !a.acquireDesign(r, &g, generationResponse{}, "owner", p.ID) {
		t.Fatal("first slot")
	}
	defer a.releaseDesign()
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	g.progress = func(stage, title, detail string, names ...string) {
		if stage == "queue" {
			cancel()
		}
	}
	if a.acquireDesign(r.WithContext(ctx), &g, generationResponse{}, "owner", p.ID) || ctx.Err() != context.Canceled || len(a.workers) != 1 {
		t.Fatal("canceled work leaked")
	}
}
func TestMerchandiseContinuity(t *testing.T) {
	b := flowBrief{Surface: "website", Device: "desktop", Prompt: "make me website for MyPrivateName merch like design for it"}
	if topic := researchTopic(b.Prompt, b.Surface, b.Device); topic != "desktop website "+merchTopic {
		t.Fatal(topic)
	}
	step := flowStep{Name: "Product", Purpose: "Two-column gallery with sizes", Skills: []string{"portfolio"}}
	skills := b.selectSkills(&step)
	if !slices.Contains(skills, "commerce") || slices.Contains(skills, "portfolio") || !slices.Contains(b.selectSkills(nil), "commerce") {
		t.Fatal(skills)
	}
	b.Prompt += " $portfolio"
	if !slices.Contains(b.selectSkills(&step), "portfolio") {
		t.Fatal("explicit override lost")
	}
	c := newFlowContinuity(b, []flowStep{{Name: "Home"}, step})
	home := strings.Replace(testPageSource("Home"), "<main>", `<header><nav><a href="#story">Notes</a><a href="#page-2">Shop</a><a href="#page-2">New</a></nav></header><main id="story"><article><h2>Dusk hoodie</h2><a href="#page-2">View</a></article>`, 1)
	c.observe(0, design{SourceHTML: home})
	if !strings.Contains(c.forPage(1), "Dusk hoodie") {
		t.Fatal("missing item context")
	}
	revised := websiteReference(design{SourceHTML: home}).apply(design{SourceHTML: testPageSource("Detail")}, 1)
	revised.SourceRoutes = []string{"home", "shop"}
	rendered := workspacePageSource(screen{Design: revised})
	if !strings.Contains(rendered, `href="home.html#story"`) || strings.Count(rendered, `aria-current="page"`) != 1 {
		t.Fatal("broken shared navigation")
	}
}
