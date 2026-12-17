package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWebsiteBriefProducesDistinctProjectPages(t *testing.T) {
	for _, tc := range []struct {
		brief string
		names []string
	}{
		{"Design a website for a studio", []string{"Home", "About", "Contact"}},
		{"Design a website with Home, Services, and Contact pages", []string{"Home", "Services", "Contact"}},
		{"Design a website\nPages:\n- Work\n- Pricing\n- Contact", []string{"Work", "Pricing", "Contact"}},
	} {
		result, err := (generator{}).flow(context.Background(), flowBrief{Name: "Studio", Surface: "website", Device: "desktop", Prompt: tc.brief})
		if err != nil || len(result.Screens) != len(tc.names) {
			t.Fatalf("%s: %v, %+v", tc.brief, err, result)
		}
		for i, page := range result.Screens {
			if page.Name != tc.names[i] || page.Design.Title != page.Name || (i+1 < len(tc.names) && page.Link != result.Screens[i+1].ID) {
				t.Fatalf("Incorrect page or destination: %+v", page)
			}
		}
		if final := result.Screens[len(result.Screens)-1]; final.Design.Layout != "form" || !slices.Contains(final.Design.Items, "Email") {
			t.Fatal("The contact page did not get its own form layout")
		}
	}
}

func TestLargePageListIsEditableAsOneProject(t *testing.T) {
	var names []string
	for i := 1; i <= 25; i++ {
		names = append(names, fmt.Sprintf("Page %d", i))
	}
	p := blankProject("Long website")
	p.Brief = strings.Repeat("Support keyboard navigation throughout the site. ", 100) + "\nPages: " + strings.Join(names, ", ")
	draft, err := (generator{}).flow(context.Background(), flowBrief{Name: p.Name, Surface: "website", Device: "mobile", Prompt: p.Brief})
	if err != nil {
		t.Fatal(err)
	}
	p.Screens = draft.Screens
	if !validProject(p) || len(p.Screens) != len(names) || p.Screens[24].Name != "Page 25" {
		t.Fatal("Lost pages while building a large project")
	}
}

func TestModelFlowRetainsPagesAcrossProviderFailure(t *testing.T) {
	attempts := map[string]int{}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Messages []struct{ Content string } }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		prompt := body.Messages[1].Content
		_, tail, isPage := strings.Cut(prompt, "\nPage: ")
		if !isPage {
			jsonResponse(w, 200, map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": testMarkdownPlan("Home", "Services", "Contact")}}}})
			return
		}
		name, _, _ := strings.Cut(tail, "\n")
		attempts[name]++
		if name == "Services" && attempts[name] == 1 {
			jsonResponse(w, 200, map[string]any{"choices": []any{map[string]any{"finish_reason": "length"}}})
			return
		}
		if name == "Contact" && attempts[name] == 1 {
			w.WriteHeader(402)
			return
		}
		if name == "Services" && !strings.Contains(prompt, "--accent: #204020") {
			t.Error("Missing shared design settings")
		}
		jsonResponse(w, 200, map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": testPageSource(name)}}}})
	}))
	defer provider.Close()
	g := generator{endpoint: provider.URL, model: "test", openRouter: true, client: provider.Client()}
	b := flowBrief{Name: "Studio", Surface: "website", Device: "desktop", Prompt: "Design a website\nPages: Home, Services, Contact"}
	draft, err := g.flow(context.Background(), b)
	if err != nil || len(draft.Screens) != 2 || !slices.Equal(draft.Remaining, []string{"Contact"}) || !strings.Contains(draft.Warning, "credits") {
		t.Fatalf("Wrong partial flow: %v, %+v", err, draft)
	}
	b.PageNames = draft.Remaining
	rest, err := g.flow(context.Background(), b)
	if err != nil || len(rest.Screens) != 1 || rest.Screens[0].Name != "Contact" || len(rest.Remaining) != 0 || attempts["Home"] != 1 {
		t.Fatalf("Wrong continuation: %v, %+v", err, rest)
	}
}

func TestFlowBuilderLinksMobileScreens(t *testing.T) {
	result, err := (generator{}).flow(context.Background(), flowBrief{
		Prompt: "A platform called \"Studio Tools\"\nScreens: Sign in, Dashboard\nFields: Email, Access code\nMetrics: Bookings",
		Device: "mobile", Surface: "app",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Name != "Studio Tools" || len(result.Screens) != 2 {
		t.Fatalf("Unexpected project: %+v", result)
	}
	first, second := result.Screens[0], result.Screens[1]
	if first.Width != 390 || first.Surface != "app" || first.Design.Layout != "form" ||
		len(first.Design.Items) != 2 || first.Design.Items[1] != "Access code" ||
		first.Link != second.ID || second.Design.Layout != "dashboard" || second.Design.Items[0] != "Bookings" {
		t.Fatalf("Unexpected flow: %+v", result.Screens)
	}
}

func TestFreshWorkspaceAndLegacyRemoval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspace.json")
	db, err := testStore(t, path)
	if err != nil {
		t.Fatal(err)
	}
	a := &app{store: db, attempts: make(map[string]attempt)}
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/workspace", nil))
	var current workspace
	if err := json.Unmarshal(w.Body.Bytes(), &current); err != nil || w.Code != http.StatusOK || current.Projects == nil || len(current.Projects) != 0 {
		t.Fatalf("Fresh workspace should be empty: %d %s", w.Code, w.Body)
	}
	stock, edited := legacyStarterProject(), legacyStarterProject()
	edited.Screens[0].Design.Title = "My revised headline"
	if err := db.update(func(s *snapshot) error {
		s.Projects[stock.ID] = projectRecord{Owner: "owner", Data: stock}
		s.Projects[edited.ID] = projectRecord{Owner: "owner", Data: edited}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	loaded, err := testStore(t, path)
	if err != nil {
		t.Fatal(err)
	}
	data, readErr := loaded.fetch(scope{all: true, pages: true})
	if readErr != nil || len(data.Projects) != 1 || data.Projects[edited.ID].Data.ID != edited.ID {
		t.Fatalf("Only the edited project should be present")
	}
}

func TestHTMLModuleValidation(t *testing.T) {
	if err := checkHTMLModule(`<div class="panel"><h2>Settings</h2><input type="text" /></div>`,
		`.panel { padding: 16px; display: grid; } .panel h2 { color: var(--ink); }`); err != nil {
		t.Fatal(err)
	}
	if err := checkHTMLModule(`<form><label>Search<input type=search required></label><a href="#" data-spindle-action="primary">Results</a></form>`,
		`form > label { display: grid; } a::after { content: ' Open'; } @media (width < 600px) { form { display: block; } }`); err != nil {
		t.Fatal(err)
	}
	for _, item := range [][2]string{
		{`<div onload="code">Settings</div>`, ""},
		{`<![CDATA[><script></script>]]>`, ""},
		{`</module><module><div>x</div>`, ""},
		{`<div class="panel"></div>`, `.panel { background: url(https://example.com); }`},
		{`<div class="panel"></div>`, `.panel { color: red; }</style>`},
		{`<div>Search</div>`, `/* </style><div> */`},
		{`<form action="https://example.com"><input></form>`, ""},
	} {
		if err := checkHTMLModule(item[0], item[1]); err == nil {
			t.Errorf("Unsafe input accepted: %q %q", item[0], item[1])
		}
	}
}
