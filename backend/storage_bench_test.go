package backend

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Run explicitly on a single CPU. This measures fixture load, request encoding,
// handlers, validation, response encoding and local disk, without AI or network.
func TestWorkspaceScale(t *testing.T) {
	if os.Getenv("IDE8FLOW_SCALE_TEST") != "1" {
		t.Skip("optional storage load test")
	}
	t.Setenv("IDE8FLOW_MODERATION_KEY", "")
	t.Setenv("IDE8FLOW_AI_KEY", "")
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	for _, count := range []int{20, 100, 300} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "bench.json")
			db, err := newStore(file)
			if err != nil {
				t.Fatal(err)
			}
			raw := strings.Replace(testPageSource("Page"), "</style>", strings.Repeat(".panel{display:grid;gap:16px;background:var(--paper);color:var(--ink)}", 150)+"</style>", 1)
			raw = strings.Replace(raw, "</main>", strings.Repeat("<section class='panel'><h2>Travel planning</h2><p>Where would you like to go?</p></section>", 62)+"</main>", 1)
			info, e := inspectPageSource(raw)
			if e != nil {
				t.Fatal(e)
			}
			design := designFromSource(info, raw, "website", "Trip")
			err = db.update(func(d *snapshot) error {
				for i := 0; i < count; i++ {
					id := fmt.Sprintf("p%d", i)
					p := blankProject("Workspace")
					p.ID = id
					for j := 0; j < 8; j++ {
						p.Screens = append(p.Screens, screen{ID: fmt.Sprintf("s%d", j), Name: "Design", Width: 1440, Height: 1024, Surface: "website", Design: design})
					}
					d.Projects[id] = projectRecord{Owner: id, Data: p}
					d.Sessions[id] = session{Owner: id, Expires: time.Now().Add(time.Hour)}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			db.Close()
			st, _ := os.Stat(file + ".sqlite")
			db, err = newStore(file)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			a := &app{store: db}
			h := a.routes()
			run := func(workers int, method string) time.Duration {
				var wg sync.WaitGroup
				start := time.Now()
				for i := 0; i < workers; i++ {
					wg.Add(1)
					go func(i int) {
						defer wg.Done()
						id := fmt.Sprintf("p%d", i)
						var payload []byte
						if method == "PUT" || method == "PATCH" {
							var p project
							db.view(withPages(id), func(d snapshot) { p = d.Projects[id].Data })
							p.Screens = slices.Clone(p.Screens)
							p.Screens[0].Design.SourceHTML = strings.Replace(raw, "<title>Page", "<title>Page "+fmt.Sprint(p.Revision), 1)
							if method == "PUT" {
								payload, _ = json.Marshal(p)
							} else {
								payload, _ = json.Marshal(projectPatch{Revision: p.Revision, Screens: p.Screens[:1]})
							}
						}
						r := httptest.NewRequest(method, "/api/projects/"+id, bytes.NewReader(payload))
						r.Header.Set("Content-Type", "application/json")
						r.AddCookie(&http.Cookie{Name: sessionCookie, Value: id})
						w := httptest.NewRecorder()
						h.ServeHTTP(w, r)
						if w.Code != 200 {
							t.Errorf("error: %d %.100s", w.Code, w.Body.String())
						}
					}(i)
				}
				wg.Wait()
				return time.Since(start)
			}
			runtime.GC()
			for _, verb := range []string{"PUT", "PATCH"} {
				_ = run(1, verb)
				var singles []time.Duration
				for i := 0; i < 9; i++ {
					singles = append(singles, run(1, verb))
				}
				slices.Sort(singles)
				batch := run(5, verb)
				initial := run(20, "GET")
				get := run(20, "GET")
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				t.Logf("%s %d projects (%.1f MiB) median %v, batch of five %v, 20 reads %v, repeat %v, Go Sys %.0f MiB", verb, count, float64(st.Size())/(1<<20), singles[len(singles)/2], batch, initial, get, float64(m.Sys)/(1<<20))
			}
		})
	}
}
