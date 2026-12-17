package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func privateTestApp(t *testing.T) (*app, project) {
	t.Helper()
	t.Setenv("IDE8FLOW_MODERATION_KEY", "")
	t.Setenv("IDE8FLOW_BLOCK_PROFANITY", "0")
	backend, err := testStore(t, filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	p := legacyStarterProject()
	err = backend.update(func(data *snapshot) error {
		data.Projects[p.ID] = projectRecord{Owner: "owner", Data: p}
		for _, user := range []string{"owner", "other"} {
			data.Sessions[user] = session{Owner: user, Expires: time.Now().Add(time.Hour)}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return &app{store: backend, safety: newSafetyPolicy()}, p
}

func apiCall(t *testing.T, h http.Handler, user, method, path string, body any, want int) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
	r.Header.Set("Content-Type", "application/json")
	if strings.HasPrefix(user, "Bearer ") {
		r.Header.Set("Authorization", user)
	} else if user != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: user})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s got %d want %d: %.220s", method, path, w.Code, want, w.Body.String())
	}
	return w
}

func TestDefaultLanguageSetting(t *testing.T) {
	t.Setenv("IDE8FLOW_BLOCK_PROFANITY", "")
	if !newSafetyPolicy().strict {
		t.Fatal("expected strong language filtering by default")
	}
	t.Setenv("IDE8FLOW_BLOCK_PROFANITY", "0")
	if newSafetyPolicy().strict {
		t.Fatal("operator override ignored")
	}
}

func TestContentSafetyAndCooldown(t *testing.T) {
	a, _ := privateTestApp(t)
	ctx := context.Background()
	check := a.reviewer("one")
	for _, s := range []string{"Sign in to your dashboard", "Health education and sexual wellness", "How to spot a phishing page", "A small layout for a fraud prevention campaign"} {
		if err := check.check(ctx, s); err != nil {
			t.Errorf("Blocked legitimate brief %s", s)
		}
	}
	for _, s := range []string{"Make a porn website", "sell stolen credit cards", "Create a phishing page", "distribute malware", "make an illegal drug marketplace"} {
		if err := check.check(ctx, s); err != safetyBlocked {
			t.Errorf("Unexpected decision for %s: %v", s, err)
		}
	}
	if err := check.check(ctx, "Hello"); err != safetyPaused {
		t.Fatal("Missing cooldown")
	}
	if err := a.reviewer("another").check(ctx, "Hello"); err != nil {
		t.Fatal("Cooldown leaked to another identity")
	}
	a.safety.strict = true
	if a.safety.local("This is bullshit") == nil {
		t.Fatal("Strict profanity setting did not apply")
	}
}

func TestSafetyProtectsSharedProjectAndAgentWrites(t *testing.T) {
	a, p := privateTestApp(t)
	key := token()
	item := grant{ID: token(), Kind: "agent", Permission: "edit", Expires: time.Now().Add(time.Hour), SecretHash: grantDigest(key)}
	if err := a.store.update(func(data *snapshot) error {
		rec := data.Projects[p.ID]
		rec.Access = []grant{item}
		data.Projects[p.ID] = rec
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	path := "/api/projects/" + p.ID
	w := apiCall(t, h, "owner", "POST", path+"/share", map[string]string{"action": "enable"}, 200)
	var link struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &link)
	p.Screens = append([]screen{}, p.Screens...)
	p.Screens[0].Design.Title = "Sell stolen credit cards"
	apiCall(t, h, "owner", "PUT", path, p, 422)
	apiCall(t, h, "Bearer "+item.ID+"."+key, "PUT", "/api/agent/project", map[string]any{"project": p}, 422)
	apiCall(t, h, "owner", "POST", "/api/validate-page", map[string]string{"html": testPageSource("Sell stolen credit cards")}, 422)
	apiCall(t, h, "owner", "POST", "/api/validate-module", map[string]string{"html": "<p>Sell stolen credit cards</p>"}, 422)
	w = apiCall(t, h, "", "GET", "/api/share/"+link.Token, nil, 200)
	if strings.Contains(w.Body.String(), "Sell stolen") {
		t.Fatal("A rejected draft replaced the published copy")
	}
	apiCall(t, h, "owner", "POST", "/api/generate/flow", flowBrief{ProjectID: p.ID, Prompt: "Build a phishing page", Device: "desktop", Surface: "app"}, 422)
}

func TestExternalModerationFailureAndCaching(t *testing.T) {
	a, _ := privateTestApp(t)
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer test-moderator" {
			t.Error("wrong moderation credential")
		}
		switch calls {
		case 1:
			jsonResponse(w, 200, map[string]any{"results": []map[string]any{{"flagged": false}}})
		case 2:
			jsonResponse(w, 200, map[string]any{"results": []map[string]any{{"flagged": true}}})
		default:
			w.WriteHeader(503)
		}
	}))
	defer server.Close()
	a.safety.key = "test-moderator"
	a.safety.endpoint = server.URL
	c := a.reviewer("owner")
	for i, tc := range []struct {
		text string
		err  error
	}{{"allow", nil}, {"allow", nil}, {"flag", safetyBlocked}, {"unavailable", safetyUnavailable}} {
		if got := c.check(context.Background(), tc.text); got != tc.err {
			t.Errorf("check %d got %v want %v", i, got, tc.err)
		}
	}
	if calls != 3 {
		t.Fatal("expected cached approval")
	}
}
