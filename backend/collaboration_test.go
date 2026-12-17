package backend

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAgentRightsAndRevision(t *testing.T) {
	backend, err := testStore(t, filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := &app{store: backend}
	p := legacyStarterProject()
	editorSecret, viewerSecret := token(), token()
	editor := grant{ID: token(), Kind: "agent", Permission: "edit", Label: "Design assistant", SecretHash: grantDigest(editorSecret), Expires: time.Now().Add(time.Hour)}
	viewer := grant{ID: token(), Kind: "agent", Permission: "view", Label: "Reviewer", SecretHash: grantDigest(viewerSecret), Expires: time.Now().Add(time.Hour)}
	err = backend.update(func(data *snapshot) error {
		data.Projects[p.ID] = projectRecord{Owner: "owner", Data: p, Access: []grant{editor, viewer}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := app.routes()
	request := func(method, path, key, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(w, r)
		return w
	}
	editorKey, viewerKey := editor.ID+"."+editorSecret, viewer.ID+"."+viewerSecret
	if w := request("GET", "/api/agent/project", viewerKey, ""); w.Code != http.StatusOK {
		t.Fatalf("Viewer cannot read: %d %s", w.Code, w.Body)
	}
	if w := request("GET", "/api/agent/AGENTS.md", viewerKey, ""); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), p.ID) || strings.Contains(w.Body.String(), viewerKey) {
		t.Fatalf("Agent instructions unavailable for its project: %d %s", w.Code, w.Body)
	}
	guide := "/api/agent/skills/consistency/SKILL.md"
	if w := request("GET", guide, viewerKey, ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Before writing a page") {
		t.Fatalf("Missing agent consistency skill: %d", w.Code)
	}
	if w := request("GET", "/api/agent/skills/unpublished/SKILL.md", viewerKey, ""); w.Code != http.StatusNotFound {
		t.Fatalf("Unexpected unpublished skill status: %d", w.Code)
	}
	patchPath := "/api/agent/screens/desktop"
	patch := "{\"revision\":1,\"summary\":\"Update action\",\"screen\":{\"design\":{\"action\":\"Book a guide\"}}}"
	if w := request("PATCH", patchPath, viewerKey, patch); w.Code != http.StatusForbidden {
		t.Fatalf("Viewer could write: %d %s", w.Code, w.Body)
	}
	w := request("PATCH", patchPath, editorKey, patch)
	var updated project
	if err := json.Unmarshal(w.Body.Bytes(), &updated); err != nil || w.Code != http.StatusOK ||
		updated.Revision != p.Revision+1 || updated.Screens[0].Design.Action != "Book a guide" ||
		updated.Screens[0].Design.Title != p.Screens[0].Design.Title {
		t.Fatalf("Unexpected update: %d %s", w.Code, w.Body)
	}
	if w := request("PATCH", patchPath, editorKey, patch); w.Code != http.StatusConflict {
		t.Fatalf("Stale edit was accepted: %d %s", w.Code, w.Body)
	}
	if w := request("PATCH", patchPath, editorKey, `{"revision":2,"screen":{"design":{"order":["intro"]}}}`); w.Code != http.StatusForbidden {
		t.Fatalf("Agent removed a section: %d %s", w.Code, w.Body)
	}
	updated.Screens = updated.Screens[:1]
	body, err := json.Marshal(map[string]any{"project": updated})
	if err != nil {
		t.Fatal(err)
	}
	if w := request("PUT", "/api/agent/project", editorKey, string(body)); w.Code != http.StatusForbidden {
		t.Fatalf("Agent removed a page: %d %s", w.Code, w.Body)
	}
	err = backend.update(func(data *snapshot) error {
		item := data.Projects[p.ID]
		if len(item.Activity) != 1 || item.Activity[0].Actor != editor.Label || item.Activity[0].Summary != "Update action" {
			t.Fatalf("Unexpected activity: %+v", item.Activity)
		}
		item.Access = []grant{viewer}
		data.Projects[p.ID] = item
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if w := request("GET", guide, editorKey, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("Revoked key received agent skill: %d", w.Code)
	}
	if w := request("GET", "/api/agent/project", editorKey, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("Revoked key could read: %d %s", w.Code, w.Body)
	}
}
