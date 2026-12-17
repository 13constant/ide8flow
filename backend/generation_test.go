package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testPageSource(name string) string {
	return `<!doctype html><html lang="en"><head><title>` + name + `</title><meta name="viewport" content="width=device-width, initial-scale=1"><style>:root{--accent:#204020;--paper:#fcfff9;--ink:#171917} main{display:grid;padding:2rem}</style></head><body><main><h1>` + name + `</h1></main></body></html>`
}

func testMarkdownPlan(names ...string) string {
	return "# Design direction\nPut the route planner first so commuters can scan it.\n\n## Pages\n- " +
		strings.Join(names, "\n- ")
}

func TestProviderGeneration(t *testing.T) {
	const title = "Trail departures"
	expected := testPageSource(title)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("Unexpected provider request: %s %s", r.Method, r.URL.Path)
		}
		var request struct {
			Model    string          `json:"model"`
			Format   json.RawMessage `json:"response_format"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Model != "design-model" || len(request.Messages) != 2 || request.Format != nil {
			t.Errorf("Unexpected provider payload: %+v, %v", request, err)
		}
		response := expected
		if len(request.Messages) == 2 && strings.Contains(request.Messages[0].Content, outlineInstruction) {
			response = testMarkdownPlan("Departures")
		} else if len(request.Messages) == 2 && strings.Contains(request.Messages[1].Content, "Change the color.") {
			response = strings.Replace(response, "</body>", "<script>alert(1)</script></body>", 1)
		}
		jsonResponse(w, http.StatusOK, map[string]any{"choices": []any{
			map[string]any{"message": map[string]string{"content": response}},
		}})
	}))
	defer provider.Close()

	g := generator{endpoint: provider.URL + "/v1", key: "test-key", model: "design-model", client: provider.Client()}
	result, err := g.generate(context.Background(), brief{Prompt: "Create a travel screen.", Device: "mobile"})
	if err != nil || result.Title != title || result.SourceHTML != expected || result.Accent != "#204020" {
		t.Fatalf("Unexpected generated result: %+v, %v", result, err)
	}
	if _, err := g.generate(context.Background(), brief{Prompt: "Change the color.", Device: "mobile"}); err == nil {
		t.Fatal("Expected executable markup to be rejected")
	}
}
