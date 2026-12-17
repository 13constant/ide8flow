package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModelPageEnvelope(t *testing.T) {
	want := strings.Replace(testPageSource("Café"), "<body>", "<body><!-- </html> -->", 1)
	for _, reply := range []string{
		want, "\ufeffHere is the finished page.\n```HTML\n" + want + "\n```\nDone.",
		strings.TrimSuffix(want, "</html>"),
		"<think>" + testPageSource("hidden") + "</think>\n" + want,
	} {
		got, ok := modelDocument(publicCompletion(reply), "Other")
		if !ok || got != want {
			t.Fatalf("Page source changed: %q", got)
		}
	}
	got, ok := modelDocument("<html><head><style>main{color:blue}</style></head><body><main>News</main></body>", "A & B")
	doc, err := inspectPageSource(got)
	if !ok || err != nil || doc.Title != "A & B" {
		t.Fatalf("Missing document metadata: %q, %v", got, err)
	}
	for _, bad := range []string{"Unable to generate HTML.", "<html><head><style>p{color:", strings.Split(want, "</main>")[0]} {
		if _, complete := modelDocument(bad, "Test"); complete {
			t.Fatal("Accepted a partial page")
		}
	}
}

func TestContinueSourceAcrossProviderCutoffs(t *testing.T) {
	page := testPageSource("Travel tickets")
	cut := strings.Index(page, "display:grid") + 5
	body := strings.LastIndex(page, "tickets")
	for _, mode := range []string{"length", "stop", "stream-length", "stream-eof", "restart", "overlap"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Messages  []struct{ Role, Content string }
					Reasoning struct{ Enabled, Exclude bool }
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				stream := strings.HasPrefix(mode, "stream")
				if stream && (!req.Reasoning.Enabled || !req.Reasoning.Exclude) {
					t.Error("missing private reasoning configuration")
				}
				calls++
				var reply string
				finish := "length"
				switch calls {
				case 1:
					reply = "Your source\n```html\n" + page[:cut]
				case 2, 3:
					prefix := page[:cut]
					if calls == 3 {
						prefix = page[:body]
					}
					if len(req.Messages) != 4 || req.Messages[2].Role != "assistant" || req.Messages[2].Content != prefix {
						t.Error("Missing exact partial source in continuation")
						w.WriteHeader(400)
						return
					}
					reply = page[cut:body]
					if mode == "overlap" {
						reply = page[cut-48 : body]
					}
					if calls == 3 {
						reply, finish = page[body:], "stop"
					}
					if mode == "restart" {
						reply, finish = page, "stop"
					}
				default:
					t.Error("unexpected extra request")
					w.WriteHeader(500)
					return
				}
				if mode == "stop" {
					finish = "stop"
				}
				if stream {
					w.Header().Set("Content-Type", "text/event-stream")
					if mode == "stream-eof" && calls < 3 {
						finish = ""
					}
					content, _ := json.Marshal(reply)
					fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%s,\"reasoning\":\"private\"},\"finish_reason\":%q}]}\n\n", content, finish)
					if finish != "" {
						fmt.Fprint(w, "data: [DONE]\n\n")
					}
				} else {
					jsonResponse(w, 200, map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": reply}, "finish_reason": finish}}})
				}
			}))
			defer provider.Close()
			g := generator{endpoint: provider.URL, model: "model", client: provider.Client(), openRouter: strings.HasPrefix(mode, "stream"), progress: func(string, string, string, ...string) {}}
			d, err := g.writePageSource(context.Background(), pageRequest{title: "Home", project: "Tickets", surface: "website"})
			if err != nil || d.SourceHTML != page {
				t.Fatalf("Bad recovered document: %v %q", err, d.SourceHTML)
			}
		})
	}
}

func TestHomeCheckpointSurvivesRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "workspace.json")
	db, err := testStore(t, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	p := blankProject("Travel")
	if err := db.update(func(s *snapshot) error { s.Projects[p.ID] = projectRecord{Owner: "owner", Data: p}; return nil }); err != nil {
		t.Fatal(err)
	}
	input := flowBrief{Name: p.Name, Surface: "website", Device: "desktop", Prompt: "Single page ticket site"}
	page := testPageSource("Home")
	cut := strings.Index(page, "<main>") + 6
	calls := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct{ Role, Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		calls++
		var reply string
		switch calls {
		case 1:
			reply = "# Design direction\nA focused search.\n## Pages\n- Home | Find tickets | booking, search-and-filtering"
		case 2:
			reply = page[:cut]
		case 3:
			w.WriteHeader(503)
			return
		case 4:
			if len(req.Messages) != 4 || req.Messages[2].Content != page[:cut] {
				t.Error("Did not resume the saved markup")
			}
			reply = page[cut:]
		default:
			t.Error("repeated plan or page")
			w.WriteHeader(500)
			return
		}
		jsonResponse(w, 200, map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": reply}}}})
	}))
	defer provider.Close()
	g := generator{endpoint: provider.URL, model: "model", client: provider.Client()}
	for run := 1; run <= 2; run++ {
		a := app{store: db}
		work, err := a.prepareFlowWorkspace("owner", p.ID, input, func(generationCheckpoint) {})
		if err != nil {
			t.Fatal(err)
		}
		input.workspace, input.skillRoot = work, work.root
		_, err = g.flow(context.Background(), input)
		if (run == 1) != (err != nil) {
			t.Fatalf("Run %d: %v", run, err)
		}
		db, err = testStore(t, dbPath)
		if err != nil {
			t.Fatal(err)
		}
		current, readErr := db.fetch(withPages(p.ID))
		if readErr != nil {
			t.Fatal(readErr)
		}
		record := current.Projects[p.ID]
		if run == 1 {
			if record.Generation == nil || record.Generation.PendingHTML != page[:cut] || len(record.Data.Screens) > 0 {
				t.Fatal("Invalid private checkpoint")
			}
			if _, err := os.Stat(filepath.Join(work.root, "pages")); !os.IsNotExist(err) {
				t.Fatal("Exposed unfinished page")
			}
		} else if len(record.Data.Screens) != 1 || record.Data.Screens[0].Design.SourceHTML != page || record.Generation.PendingHTML != "" {
			t.Fatal("Failed to finish exactly one page and clear the checkpoint")
		}
	}
}
