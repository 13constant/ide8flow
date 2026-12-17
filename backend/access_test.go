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

func TestProjectAccessAndPreviewLifetimes(t *testing.T) {
	backend, err := testStore(t, filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	p := legacyStarterProject()
	member := grant{ID: token(), Kind: "human", Member: "member", Permission: "view"}
	expired := grant{ID: token(), Kind: "agent", Permission: "view", Expires: time.Now().Add(-time.Hour)}
	err = backend.update(func(data *snapshot) error {
		for _, user := range []string{"owner", "member"} {
			data.Sessions[user] = session{Owner: user, Expires: time.Now().Add(time.Hour)}
		}
		data.Projects[p.ID] = projectRecord{Owner: "owner", Data: p, Access: []grant{member, expired}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := (&app{store: backend}).routes()
	call := func(user, method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if user != "" {
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: user})
		}
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s as %s: got %d, want %d: %s", method, path, user, w.Code, status, w.Body)
		}
		return w
	}
	base := "/api/projects/" + p.ID
	access := base + "/access/" + member.ID
	call("member", "PATCH", access, `{"permission":"edit"}`, 404)
	call("owner", "PATCH", access, `{"permission":"owner"}`, 400)
	call("owner", "PATCH", base+"/access/"+expired.ID, `{"permission":"edit"}`, 404)
	checkRole := func(want string) {
		t.Helper()
		w := call("member", "HEAD", base, "", 200)
		if got := w.Header().Get("X-Project-Role"); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	checkRole("view")
	call("owner", "PATCH", access, `{"permission":"edit"}`, 200)
	checkRole("edit")
	call("member", "POST", base+"/share", `{"action":"enable"}`, 404)
	call("owner", "PATCH", access, `{"permission":"view"}`, 200)
	checkRole("view")
	share := func(action string) string {
		t.Helper()
		w := call("owner", "POST", base+"/share", `{"action":"`+action+`"}`, 200)
		var result struct{ Token string }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Token == "" {
			t.Fatal("Missing preview token")
		}
		return "/api/share/" + result.Token
	}
	first := share("enable")
	w := call("", "GET", first, "", 200)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &fields); err != nil || len(fields) != 3 || fields["screens"] == nil || fields["name"] == nil || fields["revision"] == nil {
		t.Fatal("Public preview must only include name, screens and revision")
	}
	second := share("rotate")
	call("", "HEAD", first, "", 404)
	call("", "HEAD", second, "", 200)
	call("owner", "DELETE", access, "", 200)
	call("member", "HEAD", base, "", 404)
	call("", "HEAD", second, "", 200)
	call("owner", "POST", base+"/share", `{"action":"disable"}`, 200)
	call("", "GET", second, "", 404)
}
