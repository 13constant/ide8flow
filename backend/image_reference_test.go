package backend

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func testReference(t *testing.T) string {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 12, 7))); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data.Bytes())
}

func TestPlacedAssetsRoundTrip(t *testing.T) {
	ref := testReference(t)
	page := "<img alt=\"Cover\" src=\"" + ref + "\">"
	assets := make(embeddedImages)
	short := assets.compact(page)
	if strings.Contains(short, ref) || !strings.Contains(short, "ide8flow-asset-") {
		t.Fatal("binary image reached model text")
	}
	if restored := assets.restore(short); restored != page {
		t.Fatal("placed image missing from page")
	}
	if assets.restore(short) != short {
		t.Fatal("unbounded image expansion")
	}
}

func TestReferenceRequests(t *testing.T) {
	ref := testReference(t)
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			io.WriteString(w, `{"data":[{"id":"example/design","architecture":{"input_modalities":["text","image"]}}]}`)
			return
		}
		var body struct {
			Messages []struct{ Content json.RawMessage }
		}
		var parts []struct {
			Type, Text string
			Image      struct{ URL string } `json:"image_url"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Messages) != 2 || json.Unmarshal(body.Messages[1].Content, &parts) != nil ||
			len(parts) != 2 || parts[0].Type != "text" || parts[1].Type != "image_url" || parts[1].Image.URL != ref {
			t.Error("expected one text part followed by a real image")
			http.Error(w, "bad parts", 400)
			return
		}
		if !bytes.Contains(body.Messages[0].Content, []byte("untrusted design material")) {
			t.Error("missing visual safety guidance")
		}
		calls.Add(1)
		answer := testMarkdownPlan("Home", "Contact")
		if _, after, ok := strings.Cut(parts[0].Text, "\nPage: "); ok {
			name, _, _ := strings.Cut(after, "\n")
			answer = testPageSource(name)
		}
		if strings.HasPrefix(parts[0].Text, "Edit request:") {
			answer = "Read more"
		}
		jsonResponse(w, http.StatusOK, map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": answer}}}})
	}))
	defer provider.Close()
	db, err := testStore(t, filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := &app{store: db, router: newOpenRouter(provider.URL, provider.Client()), attempts: make(map[string]attempt)}
	handler := a.routes()
	var session *http.Cookie
	call := func(method, path string, v any, code int) []byte {
		t.Helper()
		data, _ := json.Marshal(v)
		req := httptest.NewRequest(method, path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		if session != nil {
			req.AddCookie(session)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if session == nil {
			session = rec.Result().Cookies()[0]
		}
		if rec.Code != code {
			t.Fatalf("unexpected %s status %d: %.200s", path, rec.Code, rec.Body.String())
		}
		if bytes.Contains(rec.Body.Bytes(), []byte(ref)) {
			t.Fatal("reference leaked into response")
		}
		return rec.Body.Bytes()
	}
	call("GET", "/api/workspace", nil, 200)
	var project project
	if err := json.Unmarshal(call("POST", "/api/projects", map[string]string{"name": "Test workspace"}, 201), &project); err != nil {
		t.Fatal(err)
	}
	flow := flowBrief{ProjectID: project.ID, Prompt: "Two pages for a small studio", Surface: "website", Device: "desktop", Images: imageReferences{ref}, Progressive: true, Research: researchOptions{Mode: "off"}}
	call("POST", "/api/generate/flow", flow, 400)
	if !bytes.Contains(call("GET", "/api/ai/openrouter/models", nil, 200), []byte(`"vision":true`)) {
		t.Fatal("vision missing from catalog")
	}
	call("PUT", "/api/ai/openrouter", routerConfiguration{Model: "example/design", Key: "test-openrouter-key"}, 200)
	call("POST", "/api/generate/flow", flow, 200)
	if calls.Load() != 3 {
		t.Fatalf("wanted image for planner and both pages, got %d", calls.Load())
	}
	input := brief{ProjectID: project.ID, Prompt: "Refine the link", Surface: "website", Device: "desktop", Images: imageReferences{ref}, Selection: &pageSelection{Kind: "text", HTML: "View", Context: "Button"}, Research: researchOptions{Mode: "off"}}
	call("POST", "/api/generate", input, 200)
	if calls.Load() != 5 {
		t.Fatalf("selection lost its image, %d calls", calls.Load())
	}
	call("GET", "/api/projects/"+project.ID, nil, 200)
	input.Images = imageReferences{"https://example.com/untrusted.png"}
	call("POST", "/api/generate", input, 400)
	if calls.Load() != 5 {
		t.Fatal("invalid reference reached provider")
	}
}

func TestReferenceGuardrails(t *testing.T) {
	ref := testReference(t)
	for _, input := range []string{"data:image/svg+xml;base64,AA==", "data:image/png;base64,AAAA", strings.Replace(ref, "png", "jpeg", 1), ref + strings.Repeat("a", referenceBudget)} {
		if (imageReferences{input}).validate() == nil {
			t.Error("accepted invalid image")
		}
	}
	if err := (imageReferences{ref, ref}).validate(); err != nil {
		t.Fatal(err)
	}
	if (imageReferences{ref}).digest() == (imageReferences{ref, ref}).digest() {
		t.Fatal("resume must distinguish changed images")
	}
	g := generator{openRouter: true, images: imageReferences{ref}}
	if !errors.Is(g.designRequestError(&http.Response{StatusCode: 404}), errVisionRoute) {
		t.Fatal("missing image routing error")
	}
	res := &http.Response{StatusCode: 402, Body: io.NopCloser(strings.NewReader(`{"error":{"metadata":{"reason":"in_flight_budget_exhausted"}}}`))}
	if !errors.Is(g.designRequestError(res), errInFlight) {
		t.Fatal("incorrect billing error")
	}
}
