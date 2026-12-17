package backend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

func (a *app) listProviders(w http.ResponseWriter, r *http.Request) {
	owner, sid := a.owner(r)
	if owner == "" {
		fail(w, apiError{http.StatusUnauthorized, "Open Studio to start a session."})
		return
	}
	_, status := a.designService(sid)
	providers := append([]providerSpec{{ID: "openrouter", Name: "OpenRouter"}}, directProviders...)
	jsonResponse(w, http.StatusOK, map[string]any{"providers": providers, "active": status})
}

// The existing session and same-origin middleware also protects these routes.
// Only PUT saves a key. Never return keys or raw upstream diagnostics.
func (a *app) directProviderAPI(w http.ResponseWriter, r *http.Request) {
	owner, sid := a.owner(r)
	if owner == "" {
		fail(w, apiError{http.StatusUnauthorized, "Open Studio to start a session."})
		return
	}
	p, ok := directProvider(r.PathValue("provider"))
	if !ok {
		fail(w, apiError{404, "Unknown AI provider."})
		return
	}
	if r.Method == http.MethodDelete {
		if _, err := a.store.configureProvider(sid, p.ID, nil); err != nil {
			fail(w, err)
			return
		}
		_, status := a.designService(sid)
		jsonResponse(w, 200, status)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/models") {
		a.listDirectModels(w, r, p, sid)
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		_, status := a.designService(sid)
		if status.Provider != p.ID {
			status = aiStatus{Provider: p.ID}
		}
		jsonResponse(w, 200, status)
		return
	}
	var body struct{ Key, Model string }
	if !decode(w, r, &body) {
		return
	}
	input := routerConfiguration{provider: p.ID, Key: body.Key, Model: body.Model}
	if _, err := p.endpoint(); err != nil {
		fail(w, apiError{503, "Check the server configuration for " + p.Name + "."})
		return
	}
	if r.Method == http.MethodPut {
		conn, err := a.store.configureProvider(sid, p.ID, &input)
		if err != nil {
			fail(w, err)
			return
		}
		jsonResponse(w, 200, aiStatus{Provider: p.ID, Model: conn.model})
		return
	}
	if !a.allowed(r, "model-test", 8) {
		fail(w, apiError{429, "Wait a minute before testing again."})
		return
	}
	conn, err := input.connection(a.store.routerConnection(sid))
	if err != nil {
		fail(w, err)
		return
	}
	g, err := p.generator(conn, a.directTransport)
	if err != nil {
		fail(w, apiError{503, "Check the provider settings."})
		return
	}
	g.testConnection(w, r)
}

func (g generator) testConnection(w http.ResponseWriter, r *http.Request) {
	g.maxCompletionTokens = 128
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	response, err := g.completeText(ctx, "Return the word READY as plain text.", "Test the model connection.")
	if errors.Is(err, errIncompleteDesign) && ctx.Err() == nil {
		g.maxCompletionTokens = 2048
		response, err = g.completeText(ctx, "Return the word READY as plain text.", "Test the model connection.")
	}
	if err != nil || !strings.EqualFold(strings.TrimSpace(response), "READY") {
		fail(w, apiError{502, g.providerFailure(err, "The model did not complete the text test. Try another "+g.providerName()+" model.")})
		return
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}

type modelInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// A host's default key may have access to private, fine-tuned models.
// List only the caller's models, using a temporary key or their session key.
func (a *app) listDirectModels(w http.ResponseWriter, r *http.Request, p providerSpec, sid string) {
	var conn routerConnection
	if r.Method == http.MethodPost {
		var body struct{ Key string }
		if !decode(w, r, &body) {
			return
		}
		conn.key = strings.TrimSpace(body.Key)
		if len(conn.key) > 1024 || !directKey.MatchString(conn.key) {
			fail(w, apiError{400, "Enter a valid API key for this provider."})
			return
		}
	} else {
		conn = a.store.routerConnection(sid)
		if conn.provider != p.ID || conn.key == "" {
			fail(w, apiError{409, "Configure a session key for " + p.Name + " before listing models."})
			return
		}
	}
	if !a.allowed(r, "provider-models", 30) {
		fail(w, apiError{429, "Wait a minute before refreshing the model list."})
		return
	}
	g, err := p.generator(conn, a.directTransport)
	if err != nil {
		fail(w, apiError{503, "Check the provider settings."})
		return
	}
	models, err := g.providerModels(r.Context())
	if err != nil {
		fail(w, apiError{502, g.providerFailure(err, "The model list is unavailable. Enter the model ID directly.")})
		return
	}
	jsonResponse(w, 200, models)
}

func (g generator) providerModels(ctx context.Context) ([]modelInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	endpoint := g.endpoint + "/models"
	if g.provider == "qwen" {
		endpoint = strings.TrimSuffix(g.endpoint, "/compatible-mode/v1") + "/api/v1/models?capabilities=TG"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	g.authorize(req)
	res, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, upstreamError{res.StatusCode}
	}
	type item struct {
		ID, Name, Model string
		Display         string `json:"display_name"`
	}
	var result struct{ Data, Models []item }
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&result); err != nil {
		return nil, err
	}
	models := make([]modelInfo, 0, len(result.Data)+len(result.Models))
	for _, m := range append(result.Data, result.Models...) {
		id, name := m.ID, m.Display
		if id == "" {
			id = m.Model
		}
		if g.provider == "gemini" {
			id = strings.TrimPrefix(id, "models/")
		}
		if !directModelID.MatchString(id) {
			continue
		}
		if name == "" {
			name = m.Name
		}
		if name == "" {
			name = id
		}
		models = append(models, modelInfo{ID: id, Name: name})
	}
	return models, nil
}
