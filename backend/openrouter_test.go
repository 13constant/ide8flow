package backend

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestOpenRouterSessionAndFlow(t *testing.T) {
	const model = "example/design-model"
	const apiKey = "test-openrouter-key"
	var modelCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			if r.URL.Query().Get("output_modalities") != "text" || r.URL.Query().Has("supported_parameters") || r.Header.Get("Authorization") != "" {
				t.Error("Catalog must include public text models")
			}
			jsonResponse(w, http.StatusOK, map[string]any{"data": []map[string]any{
				{"id": model, "name": "Design model", "supported_parameters": []string{"response_format"}},
				{"id": "example/other", "name": "Other", "supported_parameters": []string{}},
			}})
			return
		}
		modelCalls.Add(1)
		var input struct {
			Model    string
			Messages []struct{ Content string }
			Format   map[string]string `json:"response_format"`
			Provider map[string]bool
			Limit    int `json:"max_completion_tokens"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
		}
		if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer "+apiKey ||
			input.Model != model || input.Format != nil || len(input.Provider) != 0 {
			t.Error("OpenRouter request did not use the selected connection in text mode")
		}
		var answer string
		if input.Limit == 128 {
			answer = "READY"
		} else {
			if len(input.Messages) != 2 || !strings.Contains(input.Messages[1].Content, "Project: Named workspace") {
				t.Error("The provider should receive the resolved project name without its internal ID")
			}
			_, suffix, found := strings.Cut(input.Messages[1].Content, "\nPage: ")
			if !found {
				answer = testMarkdownPlan("Overview", "Details")
			} else {
				name, _, _ := strings.Cut(suffix, "\n")
				answer = testPageSource(name)
			}
		}
		jsonResponse(w, http.StatusOK, map[string]any{"choices": []map[string]any{
			{"message": map[string]string{"content": answer}},
		}})
	}))
	defer provider.Close()

	db, err := testStore(t, filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := &app{store: db, router: newOpenRouter(provider.URL, provider.Client()), attempts: make(map[string]attempt)}
	handler := a.routes()
	call := func(method, path, raw string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	begin := call(http.MethodGet, "/api/workspace", "", nil)
	session := begin.Result().Cookies()[0]
	other := call(http.MethodGet, "/api/workspace", "", nil).Result().Cookies()[0]
	catalog := call(http.MethodGet, "/api/ai/openrouter/models", "", session)
	if catalog.Code != http.StatusOK || !strings.Contains(catalog.Body.String(), model) || !strings.Contains(catalog.Body.String(), "example/other") {
		t.Fatalf("Invalid catalog: %d %s", catalog.Code, catalog.Body)
	}
	configuration, _ := json.Marshal(routerConfiguration{Key: apiKey, Model: model})
	test := call(http.MethodPost, "/api/ai/openrouter/test", string(configuration), session)
	if test.Code != http.StatusOK || !strings.Contains(test.Body.String(), `"ok":true`) || a.store.routerConnection(session.Value).key != "" {
		t.Fatalf("Unexpected test response: %d %s", test.Code, test.Body)
	}
	configured := call(http.MethodPut, "/api/ai/openrouter", string(configuration), session)
	otherStatus := call(http.MethodGet, "/api/ai/openrouter", "", other)
	if configured.Code != http.StatusOK || bytes.Contains(configured.Body.Bytes(), []byte(apiKey)) || !strings.Contains(otherStatus.Body.String(), `"provider":"local"`) {
		t.Fatal("Configuration must stay isolated to the browser session and keep the key on the server")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	snapshot, err := os.ReadFile(db.path + ".sqlite")
	if err != nil || bytes.Contains(snapshot, []byte(apiKey)) {
		t.Fatal("Credential should be encrypted in the workspace snapshot", err)
	}
	reloaded, err := testStore(t, db.path)
	if err != nil {
		t.Fatal(err)
	}
	a = &app{store: reloaded, router: newOpenRouter(provider.URL, provider.Client()), attempts: make(map[string]attempt)}
	handler = a.routes()
	if status := call(http.MethodGet, "/api/ai/openrouter", "", session); status.Code != http.StatusOK ||
		!strings.Contains(status.Body.String(), model) || strings.Contains(status.Body.String(), "reconnect") {
		t.Fatalf("Restart lost the saved model: %d %s", status.Code, status.Body)
	}
	brief := flowBrief{Prompt: "Design an app overview", Surface: "app", Device: "desktop"}
	payload, _ := json.Marshal(brief)
	missing := call(http.MethodPost, "/api/generate/flow", string(payload), session)
	if missing.Code != http.StatusBadRequest || modelCalls.Load() != 1 {
		t.Fatal("Generation reached the model without an existing project")
	}
	created := call(http.MethodPost, "/api/projects", `{"name":"Named workspace"}`, session)
	var p project
	if err := json.Unmarshal(created.Body.Bytes(), &p); err != nil || created.Code != http.StatusCreated {
		t.Fatalf("Could not create project: %d %s", created.Code, created.Body)
	}
	brief.ProjectID = p.ID
	payload, _ = json.Marshal(brief)
	result := call(http.MethodPost, "/api/generate/flow", string(payload), session)
	var draft flowDraft
	if err := json.Unmarshal(result.Body.Bytes(), &draft); err != nil || result.Code != http.StatusOK || modelCalls.Load() != 4 ||
		len(draft.Screens) != 2 || draft.Screens[0].Link != draft.Screens[1].ID || draft.Screens[0].Design.Action != "Details" {
		t.Fatalf("Design flow did not use the model: %d %s", result.Code, result.Body)
	}
	rotated := call(http.MethodPut, "/api/ai/openrouter", `{"key":"replacement-test-key"}`, session)
	if rotated.Code != http.StatusOK || a.store.routerConnection(session.Value).key != "replacement-test-key" {
		t.Fatalf("Could not replace the saved key: %d %s", rotated.Code, rotated.Body)
	}
	if deleted := call(http.MethodDelete, "/api/ai/openrouter", "", session); deleted.Code != http.StatusOK || a.store.routerConnection(session.Value).key != "" {
		t.Fatal("Disconnect did not clear the saved key")
	}
	if configured = call(http.MethodPut, "/api/ai/openrouter", string(configuration), session); configured.Code != http.StatusOK {
		t.Fatal("Could not reconnect after disconnect")
	}
	signOut := call(http.MethodPost, "/api/auth/logout", "{}", session)
	if signOut.Code != http.StatusOK || a.store.routerConnection(session.Value).key != "" {
		t.Fatal("Sign-out did not clear the OpenRouter connection")
	}
}
