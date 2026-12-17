package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAppReusesFirstDesignAcrossScreensAndAdditions(t *testing.T) {
	reference := strings.Replace(testPageSource("Feed"), "<style>", `<style data-ide8flow-system>:root{--field-height:44px}.tab{font:500 14px system-ui}</style><style>`, 1)
	reference = strings.Replace(reference, "<main>", `<nav><a href="#page-1" class="tab">Activity</a></nav><main><p>Page-specific detail</p>`, 1)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []struct{ Content string } }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		prompt := req.Messages[1].Content
		if !strings.Contains(prompt, "Before writing a page") {
			t.Error("Missing consistency skill before design")
		}
		_, tail, isPage := strings.Cut(prompt, "\nPage: ")
		name, _, _ := strings.Cut(tail, "\n")
		result := testMarkdownPlan("Feed", "Inbox", "Settings")
		if strings.Contains(prompt, "Selected design reference: Feed") {
			result = testMarkdownPlan("Preferences")
			if !strings.Contains(prompt, "--field-height:44px") {
				t.Error("Missing reference for added screen")
			}
		}
		if isPage {
			result = testPageSource(name)
			if name == "Feed" {
				result = reference
			} else {
				if !strings.Contains(prompt, "--field-height:44px") || !strings.Contains(prompt, `class="tab">Activity`) || strings.Contains(prompt, "Page-specific detail") || strings.Contains(prompt, "main{display:grid") {
					t.Errorf("Reference stylesheet or navigation missing, or included page-specific content on %q", name)
				}
			}
		}
		jsonResponse(w, 200, map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": result}}}})
	}))
	defer provider.Close()
	g := generator{endpoint: provider.URL, model: "test", client: provider.Client()}
	b := flowBrief{Name: "Activity", Prompt: "Create a social app", Surface: "app", Device: "mobile", PageNames: []string{"Feed", "Inbox", "Settings"}}
	draft, err := g.flow(context.Background(), b)
	if err != nil || len(draft.Screens) != 3 {
		t.Fatalf("Flow failed: %v", err)
	}
	addition, err := g.generate(context.Background(), brief{Name: b.Name, Surface: b.Surface, Device: b.Device, Prompt: "Add a preferences screen", reference: &draft.Screens[0]})
	if err != nil || addition.Title != "Preferences" || len(addition.SourceRoutes) != 3 {
		t.Fatalf("Addition lost design context: %v", err)
	}
}

func TestReferenceReadRespectsOwnership(t *testing.T) {
	p := legacyStarterProject()
	a := app{store: seedStore(t, snapshot{Projects: map[string]projectRecord{p.ID: {Owner: "owner", Data: p, Access: []grant{{Kind: "human", Member: "viewer", Permission: "view"}}}}})}
	for _, user := range []string{"viewer", "other", ""} {
		if a.referenceScreen(p.ID, user, p.Screens[0].ID) != nil {
			t.Fatalf("Reference sent on behalf of %q", user)
		}
	}
	if a.referenceScreen(p.ID, "owner", p.Screens[0].ID) == nil {
		t.Fatal("Missing authorized reference")
	}
}
