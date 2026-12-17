package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const imageCatalogFixture = `{"data":[
 {"id":"example/paint","name":"Paint","architecture":{"input_modalities":["text"],"output_modalities":["image"]},"supported_parameters":{"aspect_ratio":{"values":["4:5"]}}},
 {"id":"example/edit","architecture":{"input_modalities":["text","image"],"output_modalities":["image"]},"supported_parameters":{"input_references":{"min":1}}},
 {"id":"example/see","architecture":{"input_modalities":["image","text"],"output_modalities":["text"]}},
 {"id":"example/vector","architecture":{"input_modalities":["text"],"output_modalities":["image"]},"supported_parameters":{"output_format":{"values":["svg"]}}}
]}`
const teaSlot = `<img data-ide8flow-art="blue-teapot" data-art-prompt="A single cobalt teapot on oak under soft window light" data-art-ratio="4:5" alt="Cobalt teapot">`

func TestStudioArtwork(t *testing.T) {
	a, p := privateTestApp(t)
	_, raster, _ := strings.Cut(testReference(t), ",")
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/images/models" {
			if r.Header.Get("Authorization") != "" {
				t.Error("catalog received the key")
			}
			io.WriteString(w, imageCatalogFixture)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-design-key" {
			t.Error("incorrect connection")
		}
		if r.URL.Path == "/images" {
			calls.Add(1)
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload["model"] != "example/paint" || payload["response_format"] != "b64_json" || payload["n"] != float64(1) || payload["aspect_ratio"] != "4:5" {
				t.Error("wrong Images API request")
			}
			if prompt, _ := payload["prompt"].(string); !strings.Contains(prompt, "cobalt teapot") || strings.Contains(prompt, p.ID) || strings.Contains(prompt, "private brief") || len(payload) != 5 {
				t.Error("image request must be self-contained")
			}
			io.WriteString(w, `{"data":[{"b64_json":"`+raster+`"}]}`)
			return
		}
		var message struct {
			Model    string
			Messages []struct{ Content string }
		}
		if r.URL.Path != "/chat/completions" || json.NewDecoder(r.Body).Decode(&message) != nil || message.Model != "example/design" || len(message.Messages) != 2 {
			t.Error("expected HTML model")
			return
		}
		system, prompt := message.Messages[0].Content, message.Messages[1].Content
		answer := testMarkdownPlan("Gallery", "Details")
		if strings.Contains(prompt, "\nPage: ") || strings.HasPrefix(prompt, "Edit request:") {
			if !strings.Contains(system, "data-ide8flow-art") || !strings.Contains(prompt, "Compose for the space") {
				t.Error("missing art guidance")
			}
			if strings.Contains(prompt, "data:image/") {
				t.Error("artwork pixels sent to text provider")
			}
			slot := teaSlot
			if strings.Contains(prompt, "\nPage: Details\n") {
				if !strings.Contains(system, "blue-teapot") {
					t.Error("missing shared artwork")
				}
				slot = `<img data-ide8flow-art="blue-teapot" alt="Cobalt teapot">`
			}
			answer = strings.Replace(testPageSource("Ceramics"), "</main>", slot+"</main>", 1)
			if strings.HasPrefix(prompt, "Edit request:") {
				answer = teaSlot
			}
		}
		jsonResponse(w, 200, map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}})
	}))
	defer provider.Close()
	a.router = newOpenRouter(provider.URL, provider.Client())
	h := a.routes()
	call := func(method, path string, v any, status int) string {
		return apiCall(t, h, "owner", method, path, v, status).Body.String()
	}
	catalog := call("GET", "/api/ai/openrouter/models?output=image", nil, 200)
	if strings.Count(catalog, "example/") != 1 || !strings.Contains(catalog, "example/paint") {
		t.Fatal(catalog)
	}
	input := map[string]any{"key": "test-design-key", "model": "example/design", "imageModel": "example/edit", "imageLimit": 1}
	call("PUT", "/api/ai/openrouter", input, 400)
	input["imageModel"] = "example/paint"
	input["imageLimit"] = 9
	call("PUT", "/api/ai/openrouter", input, 400)
	input["imageLimit"] = 1
	call("PUT", "/api/ai/openrouter", input, 200)
	status := call("GET", "/api/ai/openrouter", nil, 200)
	if !strings.Contains(status, `"imageModel":"example/paint"`) || !strings.Contains(status, `"imageLimit":1`) || strings.Contains(status, "test-design-key") || calls.Load() != 0 {
		t.Fatal("bad saved options or billable settings check")
	}
	if strings.Contains(apiCall(t, h, "other", "GET", "/api/ai/openrouter", nil, 200).Body.String(), "example/paint") {
		t.Fatal("settings leaked across sessions")
	}
	flow := flowBrief{ProjectID: p.ID, Prompt: "private brief", Device: "desktop", Surface: "website", PageNames: []string{"Gallery", "Details"}, Research: researchOptions{Mode: "off"}, Progressive: true}
	call("POST", "/api/generate/flow", flow, 200)
	saved := call("GET", "/api/projects/"+p.ID, nil, 200)
	if calls.Load() != 1 || strings.Count(saved, "data:image/jpeg;base64,") != 2 || strings.Contains(saved, "data-art-prompt") {
		t.Fatalf("artwork missing or not reused, calls=%d, images=%d", calls.Load(), strings.Count(saved, "data:image/jpeg;base64,"))
	}
	// The normal resume path rebuilds the asset index from previously saved screens.
	g, _ := a.designService("owner")
	var projectBody struct{ Project project }
	if err := json.Unmarshal([]byte(saved), &projectBody); err != nil {
		t.Fatal(err)
	}
	continuity := newFlowContinuity(flowBrief{art: g.art}, nil)
	for _, page := range projectBody.Project.Screens {
		continuity.observe(0, page.Design)
	}
	reused, err := g.resolveArtwork(t.Context(), teaSlot)
	if err != nil || !strings.Contains(reused, "data:image/jpeg;base64,") || calls.Load() != 1 || g.art.remaining != 1 {
		t.Fatal("a saved asset must survive resume without a paid request")
	}
	twoImages := strings.Replace(teaSlot, "blue-teapot", "new-item", 1) + strings.Replace(teaSlot, "blue-teapot", "another-item", 1)
	result, err := g.resolveArtwork(t.Context(), twoImages)
	if err != nil || calls.Load() != 2 || !strings.Contains(result, blankArtwork) || strings.Count(result, "data:image/jpeg;base64,") != 1 {
		t.Fatal("per-run limit was not applied")
	}
	single := brief{ProjectID: p.ID, Prompt: "Design a new product photo", Device: "desktop", Surface: "website", Research: researchOptions{Mode: "off"}}
	if !strings.Contains(call("POST", "/api/generate", single, 200), "data:image/jpeg;base64,") {
		t.Fatal("single screen has no image")
	}
	single.Selection = &pageSelection{Kind: "element", HTML: "<img alt=\"Vase\">", Context: "Cover"}
	if !strings.Contains(call("POST", "/api/generate", single, 200), "data:image/jpeg;base64,") || calls.Load() != 4 {
		t.Fatal("element edit lost its image")
	}
}

func TestArtworkStopsAndFallbacks(t *testing.T) {
	t.Setenv("IDE8FLOW_MODERATION_KEY", "")
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/images/models" {
			io.WriteString(w, imageCatalogFixture)
			return
		}
		calls.Add(1)
		http.Error(w, "private upstream error", 402)
	}))
	defer provider.Close()
	router := newOpenRouter(provider.URL, provider.Client())
	g := router.generator(routerConnection{key: "test-design-key", model: "example/design"})
	ctx := context.Background()
	html := `<div title='test &amp; preserve'>` + teaSlot + `</div>`
	got, err := g.resolveArtwork(ctx, html)
	if err != nil || calls.Load() != 0 || !strings.Contains(got, blankArtwork) || strings.Contains(got, "data-art-prompt") {
		t.Fatal("off must never request images")
	}
	g = router.generator(routerConnection{key: "test-design-key", model: "example/design", imageOptions: imageOptions{ImageModel: "example/paint", ImageLimit: 2}})
	g.review = contentReview{policy: newSafetyPolicy()}
	var events bytes.Buffer
	g.progress = func(step, title, detail string, names ...string) { events.WriteString(title + detail) }
	for _, prompt := range []string{"https://example.org/private", "explicit sexual content", "sk-examplefakekey123"} {
		got, err = g.resolveArtwork(ctx, strings.Replace(teaSlot, "A single cobalt teapot on oak under soft window light", prompt, 1))
		if err != nil || calls.Load() != 0 || strings.Contains(got, prompt) {
			t.Fatal("unsafe prompt reached image model or page")
		}
	}
	got, err = g.resolveArtwork(ctx, html+strings.Replace(teaSlot, "blue-teapot", "new-cup", 1))
	if err != nil || calls.Load() != 1 || strings.Contains(events.String(), "private upstream") || !strings.Contains(events.String(), "insufficient credits") || !strings.HasPrefix(got, `<div title='test &amp; preserve'>`) || strings.Contains(got, "data-art-prompt") {
		t.Fatal("failed images must leave a usable page and stop on payment error")
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err := g.resolveArtwork(cancelled, html); err == nil {
		t.Fatal("continued after cancellation")
	}
}
