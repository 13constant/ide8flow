package backend

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type providerTransport func(*http.Request) (*http.Response, error)

func (f providerTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func providerReply(media, body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{media}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestDirectProviderSessionAndGeneration(t *testing.T) {
	t.Setenv("IDE8FLOW_QWEN_WORKSPACE", "")
	t.Setenv("IDE8FLOW_QWEN_REGION", "")
	for _, tc := range []struct{ id, route, host, path string }{
		{"openai", "chatgpt", "api.openai.com", "/v1/chat/completions"},
		{"claude", "anthropic", "api.anthropic.com", "/v1/messages"},
		{"qwen", "qwen", "dashscope-intl.aliyuncs.com", "/compatible-mode/v1/chat/completions"},
		{"gemini", "gemini", "generativelanguage.googleapis.com", "/v1beta/openai/chat/completions"},
		{"deepseek", "deepseek", "api.deepseek.com", "/chat/completions"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			a, p := privateTestApp(t)
			const key = "sample-direct-api-key"
			calls := 0
			a.directTransport = providerTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.URL.Scheme != "https" || req.URL.Host != tc.host || strings.Contains(req.URL.String(), key) {
					t.Fatal("unexpected destination")
				}
				if tc.id == "claude" {
					if req.Header.Get("x-api-key") != key || req.Header.Get("anthropic-version") == "" || req.Header.Get("Authorization") != "" {
						t.Fatal("Claude headers")
					}
				} else if req.Header.Get("Authorization") != "Bearer "+key || req.Header.Get("x-api-key") != "" {
					t.Fatal("invalid auth")
				}
				if req.Method == "GET" {
					expected := strings.TrimSuffix(tc.path, "/chat/completions") + "/models"
					if tc.id == "claude" {
						expected = "/v1/models"
					}
					if tc.id == "qwen" {
						expected = "/api/v1/models"
					}
					if req.URL.Path != expected {
						t.Fatal(req.URL.Path)
					}
					if tc.id == "qwen" {
						return providerReply("application/json", `{"models":[{"model":"design-model","name":"Design"}]}`), nil
					}
					return providerReply("application/json", `{"data":[{"id":"design-model","display_name":"Design"}]}`), nil
				}
				if req.URL.Path != tc.path || req.Header.Get("X-OpenRouter-Title") != "" {
					t.Fatal("incorrect provider protocol")
				}
				var input struct {
					Model, System string
					Messages      []struct {
						Role    string
						Content string
					}
					Reasoning  json.RawMessage
					Limit      int `json:"max_tokens"`
					Completion int `json:"max_completion_tokens"`
				}
				if json.NewDecoder(req.Body).Decode(&input) != nil || input.Model != "design-model" || input.Reasoning != nil {
					t.Fatal("bad request")
				}
				if tc.id == "claude" {
					if input.System == "" || len(input.Messages) != 1 || input.Limit == 0 {
						t.Fatal("expected native Claude system prompt")
					}
				} else if input.System != "" || len(input.Messages) != 2 || input.Messages[0].Role != "system" {
					t.Fatal("expected chat messages")
				}
				text := input.Messages[len(input.Messages)-1].Content
				answer := testMarkdownPlan("Home")
				if strings.Contains(text, "Test the model connection") {
					if input.Limit+input.Completion != 128 {
						t.Fatal("missing test token budget")
					}
					answer = "READY"
				} else if strings.Contains(text, "\nPage: ") {
					answer = testPageSource("Home")
				}
				encoded, _ := json.Marshal(answer)
				if tc.id == "claude" {
					return providerReply("application/json", `{"content":[{"type":"thinking","thinking":"hidden"},{"type":"text","text":`+string(encoded)+`}],"stop_reason":"end_turn"}`), nil
				}
				return providerReply("application/json", `{"choices":[{"message":{"content":`+string(encoded)+`}}]}`), nil
			})
			h := a.routes()
			route := "/api/ai/" + tc.route
			call := func(method, path string, body any, want int) string {
				t.Helper()
				data := apiCall(t, h, "owner", method, path, body, want).Body.String()
				if strings.Contains(data, key) || strings.Contains(data, "hidden") {
					t.Fatal("private content leaked")
				}
				return data
			}
			config := map[string]string{"key": key, "model": "design-model"}
			call("GET", route+"/models", nil, 409)
			call("POST", route+"/models", map[string]string{"key": key}, 200)
			call("POST", route+"/test", config, 200)
			if a.store.routerConnection("owner").key != "" {
				t.Fatal("connection test persisted credentials")
			}
			call("PUT", route, config, 200)
			status := call("GET", "/api/ai/"+tc.id, nil, 200)
			if !strings.Contains(status, `"provider":"`+tc.id+`"`) || !strings.Contains(status, "design-model") {
				t.Fatal(status)
			}
			if !strings.Contains(call("GET", route+"/models", nil, 200), "design-model") {
				t.Fatal("catalog")
			}
			if strings.Contains(apiCall(t, h, "other", "GET", route, nil, 200).Body.String(), "design-model") {
				t.Fatal("cross session access")
			}
			design := call("POST", "/api/generate", brief{ProjectID: p.ID, Prompt: "Design the home page", Surface: "website", Device: "mobile", Research: researchOptions{Mode: "off"}}, 200)
			if !strings.Contains(design, "sourceHTML") || calls != 5 {
				t.Fatalf("design generation did not reach the selected provider, calls=%d", calls)
			}
			call("PUT", route, map[string]string{"model": "new-version"}, 200)
			if a.store.routerConnection("owner").key != key {
				t.Fatal("failed to preserve same-provider key")
			}
			call("DELETE", route, nil, 200)
			if a.store.routerConnection("owner").key != "" {
				t.Fatal("disconnect left a key")
			}
		})
	}
}

func TestDirectProviderIsolation(t *testing.T) {
	a, _ := privateTestApp(t)
	a.router = newOpenRouter(openRouterURL, providerHTTP(nil))
	h := a.routes()
	call := func(method, path string, v any, code int) *httptest.ResponseRecorder {
		return apiCall(t, h, "owner", method, "/api/ai/"+path, v, code)
	}
	apiCall(t, h, "", "GET", "/api/ai/providers", nil, 401)
	if !strings.Contains(call("GET", "providers", nil, 200).Body.String(), "deepseek") {
		t.Fatal("provider list")
	}
	call("PUT", "unknown", nil, 404)
	call("PUT", "openai", map[string]string{"key": "private-testing-key", "model": "test", "url": "https://example.org"}, 400)
	call("PUT", "openrouter", map[string]string{"key": "test-router-key", "model": "example/design"}, 200)
	call("PUT", "openai", map[string]string{"model": "test"}, 400)
	call("PUT", "openai", map[string]string{"model": "test", "key": "private-testing-key"}, 200)
	call("PUT", "openrouter", map[string]string{"model": "example/design"}, 400)
	call("POST", "gemini/test", map[string]string{"model": "example"}, 400)
	call("DELETE", "claude", nil, 200)
	if a.store.routerConnection("owner").provider != "openai" {
		t.Fatal("wrong provider disconnected")
	}
	var saved savedRouterConnection
	a.store.view(scope{session: "owner"}, func(s snapshot) { saved = *s.Sessions["owner"].DirectAI })
	saved.Provider = "gemini"
	if a.store.decryptRouterConnection("owner", &saved).key != "" {
		t.Fatal("encrypted key was reusable on a different provider")
	}
	sends := 0
	a.directTransport = providerTransport(func(req *http.Request) (*http.Response, error) {
		sends++
		r := providerReply("text/plain", "sensitive provider diagnostics")
		r.StatusCode = 307
		r.Header.Set("Location", "https://example.org/redirect")
		return r, nil
	})
	response := call("POST", "openai/test", map[string]string{}, 502)
	if sends != 1 || strings.Contains(response.Body.String(), "sensitive") {
		t.Fatal("redirect followed or private upstream details exposed")
	}
}

func TestProviderStreamAndImages(t *testing.T) {
	for _, p := range directProviders {
		g := generator{provider: p.ID, images: imageReferences{testReference(t)}}
		request, _ := json.Marshal(g.designMessages("Design", "brief"))
		native := p.ID == "claude"
		if strings.Contains(string(request), `"image_url"`) == native || strings.Contains(string(request), `"media_type":"image/png"`) != native {
			t.Fatal("wrong vision protocol for " + p.ID)
		}
		frames := `data: {"choices":[{"delta":{"content":"<html>","reasoning":"private"},"finish_reason":"stop"}]}

data: [DONE]

`
		if native {
			frames = `event: content_block_delta
data: {"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"private"}}

data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"<html>"}}

data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}

data: {"type":"message_stop"}

`
			partial, err := g.readDesignStream(strings.NewReader(strings.Replace(frames, "end_turn", "max_tokens", 1)))
			if !errors.Is(err, errIncompleteDesign) || partial != "<html>" {
				t.Fatal("lost truncated Claude output")
			}
		}
		if text, err := g.readDesignStream(strings.NewReader(frames)); err != nil || text != "<html>" {
			t.Fatal(p.ID, err)
		}
	}
}

func TestServerProviderConfiguration(t *testing.T) {
	t.Setenv("IDE8FLOW_AI_PROVIDER", "qwen")
	t.Setenv("IDE8FLOW_AI_URL", "")
	t.Setenv("IDE8FLOW_AI_MODEL", "design")
	t.Setenv("IDE8FLOW_AI_KEY", "synthetic-model-key")
	t.Setenv("IDE8FLOW_QWEN_WORKSPACE", "workspace-example")
	t.Setenv("IDE8FLOW_QWEN_REGION", "ap-southeast-1")
	g, err := newGenerator()
	if err != nil || g.endpoint != "https://workspace-example.ap-southeast-1.maas.aliyuncs.com/compatible-mode/v1" {
		t.Fatal(err)
	}
	t.Setenv("IDE8FLOW_QWEN_WORKSPACE", "bad.example.org/")
	if _, err = newGenerator(); err == nil {
		t.Fatal("accepted invalid workspace")
	}
	t.Setenv("IDE8FLOW_AI_PROVIDER", "chatgpt")
	g, err = newGenerator()
	if err != nil || g.provider != "openai" {
		t.Fatal(err)
	}
	t.Setenv("IDE8FLOW_AI_URL", "https://example.org")
	if _, err = newGenerator(); err == nil {
		t.Fatal("accepted competing destinations")
	}
	t.Setenv("IDE8FLOW_AI_PROVIDER", "")
	g, err = newGenerator()
	if err != nil || g.endpoint != "https://example.org" {
		t.Fatal(err)
	}
}
