package backend

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestGenerationStreamsActivityBeforeResult(t *testing.T) {
	const privateMarker = "provider-internal-metadata"
	release := make(chan struct{})
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Stream   bool
			Messages []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || !input.Stream {
			t.Error("Studio requested live generation without streaming the provider response")
		}
		if len(input.Messages) != 2 {
			t.Error("Missing page request")
			return
		}
		_, tail, isPage := strings.Cut(input.Messages[1].Content, "\nPage: ")
		name, _, _ := strings.Cut(tail, "\n")
		draft := testPageSource(name)
		if !isPage {
			draft = testMarkdownPlan("Routes", "Timetable")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunk := func(text string) {
			event, _ := json.Marshal(map[string]any{"choices": []any{
				map[string]any{"delta": map[string]string{"content": text, "reasoning": privateMarker}},
			}})
			fmt.Fprintf(w, "data: %s\n\n", event)
			w.(http.Flusher).Flush()
		}
		chunk(draft[:32])
		if isPage {
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		chunk(draft[32:])
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer provider.Close()
	var released sync.Once
	finishProvider := func() { released.Do(func() { close(release) }) }
	defer finishProvider()

	db, err := testStore(t, filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	p := blankProject("Transit desk")
	err = db.update(func(data *snapshot) error {
		data.Projects[p.ID] = projectRecord{Owner: "owner", Data: p}
		data.Sessions["test-session"] = session{Owner: "owner", Expires: time.Now().Add(time.Hour)}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	a := &app{store: db, router: newOpenRouter(provider.URL, provider.Client()), attempts: make(map[string]attempt)}
	if _, err := a.store.configureRouter("test-session", &routerConfiguration{Key: "test-router-key", Model: "example/test"}); err != nil {
		t.Fatal(err)
	}
	studio := httptest.NewServer(a.routes())
	defer studio.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	input, _ := json.Marshal(flowBrief{Research: researchOptions{Mode: "off"}, ProjectID: p.ID, Prompt: "Design a route app\nPages: Routes, Timetable", Device: "mobile", Surface: "app"})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, studio.URL+"/api/generate/flow", strings.NewReader(string(input)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", generationMediaType)
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: "test-session"})
	response, err := studio.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if !strings.HasPrefix(response.Header.Get("Content-Type"), generationMediaType) {
		t.Fatal("Studio did not get an event stream")
	}
	scanner := bufio.NewScanner(response.Body)
	steps := []string{}
	var sourceReady bool
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, privateMarker) {
			t.Fatal("Provider metadata reached the browser")
		}
		var event generationEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			t.Fatal(err)
		}
		if event.Step == "screen-1" && strings.Contains(event.Detail, "first part") {
			finishProvider()
		}
		sourceReady = sourceReady || strings.Contains(event.Detail, "standalone HTML")
		if event.Type == "result" && strings.Contains(line, "Routes") {
			steps = append(steps, "result")
			break
		}
		if event.Type == "error" {
			t.Fatalf("Unexpected error: %s", event.Error)
		}
		steps = append(steps, event.Step)
	}
	if got := strings.Join(steps, ","); !sourceReady || !strings.HasPrefix(got, "brief,safety,") || !strings.Contains(got, ",outline,") || !strings.Contains(got, ",direction,plan,screen-1,") ||
		!strings.Contains(got, ",screen-2,") || !strings.HasSuffix(got, ",checking,prototype,consistency,result") {
		t.Fatalf("Unexpected activity sequence: %s (%v)", got, scanner.Err())
	}
}

func TestProviderFailureDuringStreaming(t *testing.T) {
	frames := "data: {\"choices\":[{\"delta\":{\"content\":\"{\"}}]}\n\n" +
		"data: {\"error\":{\"message\":\"test failure\"},\"choices\":[{\"finish_reason\":\"error\"}]}\n\n"
	output, err := (generator{}).readOpenRouterStream(strings.NewReader(frames))
	if err == nil || output != "" {
		t.Fatal("An interrupted provider stream produced a result")
	}
	if _, err := (generator{}).readOpenRouterStream(io.LimitReader(strings.NewReader(frames), 7)); err == nil {
		t.Fatal("A truncated provider stream produced a result")
	}
}
