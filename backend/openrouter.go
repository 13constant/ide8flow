package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"ide8flow/backend/internal/artwork"
)

const openRouterURL = "https://openrouter.ai/api/v1"

var routerModelID = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.:/-]+$`)
var routerKey = regexp.MustCompile(`^[A-Za-z0-9._-]{12,512}$`)

type routerConnection struct {
	imageOptions
	provider string
	key      string
	model    string
}

type routerConfiguration struct {
	imageOptions
	provider string
	Key      string
	Model    string
}

type routerModel struct {
	Vision     bool   `json:"vision,omitempty"`
	ID         string `json:"id"`
	Name       string `json:"name"`
	Prompt     string `json:"prompt"`
	Completion string `json:"completion"`
}

type aiStatus struct {
	imageOptions
	Provider  string `json:"provider"`
	Model     string `json:"model,omitempty"`
	Reconnect bool   `json:"reconnect,omitempty"`
}

type openRouter struct {
	imageCatalog   []artwork.Model
	imageCatalogAt time.Time
	endpoint       string
	client         *http.Client
	mu             sync.Mutex
	catalog        []routerModel
	catalogAt      time.Time
}

func newOpenRouter(endpoint string, client *http.Client) *openRouter {
	return &openRouter{endpoint: endpoint, client: client}
}

func (o *openRouter) generator(conn routerConnection) generator {
	g := generator{endpoint: o.endpoint, key: conn.key, model: strings.TrimSuffix(conn.model, ":online"), client: o.client, openRouter: true, imageOptions: conn.imageOptions}
	if conn.ImageModel != "" && conn.ImageLimit > 0 {
		g.art = newImageRun(o, conn.imageOptions)
	}
	return g
}

func (a *app) designService(sid string) (generator, aiStatus) {
	if a.store != nil {
		conn := a.store.routerConnection(sid)
		if conn.provider != "" {
			p, ok := directProvider(conn.provider)
			if ok && conn.key != "" {
				if g, err := p.generator(conn, a.directTransport); err == nil {
					return g, g.status()
				}
			}
			return generator{}, aiStatus{Provider: conn.provider, Model: conn.model, Reconnect: true}
		}
		if a.router == nil {
			return a.generator, a.generator.status()
		}
		if conn.key != "" {
			g := a.router.generator(conn)
			return g, g.status()
		}
		if conn.model != "" {
			return a.generator, aiStatus{Provider: "openrouter", Model: conn.model, Reconnect: true, imageOptions: conn.imageOptions}
		}
	}
	return a.generator, a.generator.status()
}

func (g generator) status() aiStatus {
	switch {
	case g.openRouter:
		return aiStatus{Provider: "openrouter", Model: g.model, imageOptions: g.imageOptions}
	case g.provider != "":
		return aiStatus{Provider: g.provider, Model: g.model}
	case g.enabled():
		return aiStatus{Provider: "server", Model: g.model}
	default:
		return aiStatus{Provider: "local"}
	}
}

func (o *openRouter) models(ctx context.Context) ([]routerModel, error) {
	o.mu.Lock()
	cached, cachedAt := o.catalog, o.catalogAt
	o.mu.Unlock()
	if len(cached) > 0 && time.Since(cachedAt) < 5*time.Minute {
		return cached, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.endpoint+"/models?output_modalities=text", nil)
	if err != nil {
		return nil, err
	}
	res, err := o.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, upstreamError{res.StatusCode}
	}
	var body struct {
		Data []struct {
			ID, Name     string
			Architecture struct {
				Inputs []string `json:"input_modalities"`
			}
			Pricing struct{ Prompt, Completion string }
		}
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 4<<20)).Decode(&body); err != nil {
		return nil, err
	}
	models := make([]routerModel, 0, len(body.Data))
	for _, model := range body.Data {
		if len(model.ID) <= 192 && routerModelID.MatchString(model.ID) {
			models = append(models, routerModel{Vision: slices.Contains(model.Architecture.Inputs, "image"), ID: model.ID, Name: model.Name, Prompt: model.Pricing.Prompt, Completion: model.Pricing.Completion})
		}
	}
	o.mu.Lock()
	o.catalog, o.catalogAt = models, time.Now()
	o.mu.Unlock()
	return models, nil
}

func (input routerConfiguration) connection(saved routerConnection) (routerConnection, error) {
	key, model := strings.TrimSpace(input.Key), strings.TrimSpace(input.Model)
	if input.provider != saved.provider {
		saved = routerConnection{}
	}
	if key == "" {
		key = saved.key
	}
	if input.provider != "" {
		p, ok := directProvider(input.provider)
		if !ok || len(key) > 1024 || !directKey.MatchString(key) {
			return routerConnection{}, apiError{400, "Enter a valid API key for this provider."}
		}
		if model == "" {
			model = saved.model
		}
		if p.ID == "gemini" {
			model = strings.TrimPrefix(model, "models/")
		}
		if !directModelID.MatchString(model) {
			return routerConnection{}, apiError{400, "Enter a valid model ID for " + p.Name + "."}
		}
		return routerConnection{provider: p.ID, key: key, model: model}, nil
	}
	if !routerKey.MatchString(key) {
		return routerConnection{}, apiError{http.StatusBadRequest, "Enter an OpenRouter API key."}
	}
	if model == "" {
		model = saved.model
	}
	if len(model) > 192 || !routerModelID.MatchString(model) {
		return routerConnection{}, apiError{http.StatusBadRequest, "Choose an OpenRouter model or enter its provider/model ID."}
	}
	return routerConnection{key: key, model: model, imageOptions: input.imageOptions}, nil
}

func (a *app) configureOpenRouter(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	owner, sid := a.owner(r)
	if owner == "" {
		fail(w, apiError{http.StatusUnauthorized, "Your Studio session expired. Reload Studio to reconnect."})
		return
	}
	if a.router == nil {
		fail(w, apiError{http.StatusServiceUnavailable, "OpenRouter is unavailable."})
		return
	}
	switch r.Method {
	case http.MethodGet:
		_, status := a.designService(sid)
		jsonResponse(w, http.StatusOK, status)
	case http.MethodDelete:
		if _, err := a.store.configureRouter(sid, nil); err != nil {
			fail(w, err)
			return
		}
		_, status := a.designService(sid)
		jsonResponse(w, http.StatusOK, status)
	case http.MethodPut:
		var input routerConfiguration
		if !decode(w, r, &input) {
			return
		}
		if err := a.router.validateImages(r.Context(), &input.imageOptions); err != nil {
			fail(w, err)
			return
		}
		conn, err := a.store.configureRouter(sid, &input)
		if err != nil {
			fail(w, err)
			return
		}
		jsonResponse(w, http.StatusOK, a.router.generator(conn).status())
	}
}

func (a *app) listOpenRouterModels(w http.ResponseWriter, r *http.Request) {
	if a.requireOwner(w, r) == "" {
		return
	}
	if a.router == nil {
		fail(w, apiError{http.StatusServiceUnavailable, "OpenRouter is unavailable."})
		return
	}
	if r.URL.Query().Get("output") == "image" {
		models, err := a.router.imageModels(r.Context())
		if err != nil {
			fail(w, imageListError)
			return
		}
		jsonResponse(w, http.StatusOK, models)
		return
	}
	models, err := a.router.models(r.Context())
	if err != nil {
		fail(w, apiError{http.StatusBadGateway, "The OpenRouter model list is unavailable. You can enter a model ID directly."})
		return
	}
	jsonResponse(w, http.StatusOK, models)
}

func (a *app) testOpenRouter(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	owner, sid := a.owner(r)
	if owner == "" {
		fail(w, apiError{http.StatusUnauthorized, "Your Studio session expired. Reload Studio to reconnect."})
		return
	}
	if a.router == nil {
		fail(w, apiError{http.StatusServiceUnavailable, "OpenRouter is unavailable."})
		return
	}
	if !a.allowed(r, "model-test", 8) {
		fail(w, apiError{http.StatusTooManyRequests, "Wait a minute before testing again."})
		return
	}
	var input routerConfiguration
	if !decode(w, r, &input) {
		return
	}
	conn, err := input.connection(a.store.routerConnection(sid))
	if err != nil {
		fail(w, err)
		return
	}
	a.router.generator(conn).testConnection(w, r)
}

type upstreamError struct{ status int }

func (e upstreamError) Error() string {
	return fmt.Sprintf("generation service returned %d", e.status)
}

func routerFailure(err error, fallback string) string {
	if errors.Is(err, errVisionRoute) {
		return errVisionRoute.Error()
	}
	if errors.Is(err, errInFlight) {
		return errInFlight.Error()
	}
	return generationFailure("OpenRouter", err, fallback)
}

func generationFailure(provider string, err error, fallback string) string {
	var upstream upstreamError
	if errors.As(err, &upstream) {
		switch upstream.status {
		case http.StatusUnauthorized, http.StatusForbidden:
			return provider + " rejected this API key or its permissions."
		case http.StatusPaymentRequired:
			return provider + " reports insufficient credits for this request."
		case http.StatusTooManyRequests:
			return provider + " rate-limited the request. Try again in a moment."
		case http.StatusBadRequest, http.StatusNotFound:
			return provider + " could not route this request. Check the model ID or choose another text model."
		case http.StatusServiceUnavailable:
			return provider + " has no available route for this model. Try another model."
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return provider + " took too long to respond. Try again or choose another model."
	}
	return fallback
}
