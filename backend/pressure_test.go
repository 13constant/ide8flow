package backend

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type pressureRun struct {
	Editors, Slots, Jobs, DelayMS, SpreadMS, EditSeconds, KiB int
}

func pressureID(i int) string { return fmt.Sprintf("bench%d", i) }
func pressureSeed(t *testing.T, p pressureRun, raw string) (string, screen) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "workspace.json")
	db, err := newStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	info, err := inspectPageSource(raw)
	if err != nil {
		t.Fatal(err)
	}
	page := screen{ID: "s0", Name: "Page", Width: 1440, Height: 1024, Surface: "website", Design: designFromSource(info, raw, "website", "Trip")}
	if err := db.update(func(data *snapshot) error {
		for i := 0; i < p.Editors+p.Jobs; i++ {
			user := pressureID(i)
			item := blankProject("Collection")
			item.ID = user
			if i < p.Editors {
				for j := range 8 {
					copy := page
					copy.ID = fmt.Sprintf("s%d", j)
					item.Screens = append(item.Screens, copy)
				}
			}
			data.Projects[user] = projectRecord{Owner: user, Data: item}
			data.Sessions[user] = session{Owner: user, Expires: time.Now().Add(time.Hour)}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	a := &app{store: db}
	for i := p.Editors; i < p.Editors+p.Jobs; i++ {
		if _, err := db.configureRouter(pressureID(i), &routerConfiguration{Key: "only-local-synthetic", Model: "test/design"}); err != nil {
			t.Fatal(err)
		}
		if err := a.prepareProjectDirectory(pressureID(i)); err != nil {
			t.Fatal(err)
		}
	}
	return path, page
}

func pressureP95(d []time.Duration) float64 {
	if len(d) == 0 {
		return 0
	}
	slices.Sort(d)
	return float64(d[(95*len(d)+99)/100-1]) / 1e6
}

func TestGenerationPressure(t *testing.T) {
	cases := os.Getenv("IDE8FLOW_PRESSURE")
	if cases == "" {
		t.Skip("opt-in mixed workload")
	}
	for _, spec := range strings.Split(cases, ";") {
		var p pressureRun
		if _, err := fmt.Sscanf(spec, "%d,%d,%d,%d,%d,%d,%d", &p.Editors, &p.Slots, &p.Jobs, &p.DelayMS, &p.SpreadMS, &p.EditSeconds, &p.KiB); err != nil || p.Editors < 0 || p.Slots < 1 || p.Jobs < 0 || p.DelayMS < 1 || p.SpreadMS < 0 || p.EditSeconds < 1 || p.KiB < 1 {
			t.Fatal("expected editors,slots,jobs,page-ms,spread-ms,edit-seconds,page-KiB")
		}
		if !t.Run(spec, func(t *testing.T) { p.run(t) }) {
			break
		}
	}
}

func (p pressureRun) run(t *testing.T) {
	source := pressureHTML(p.KiB * 1024)
	path, page := pressureSeed(t, p, source)
	mock := &pressureProvider{source: source, delay: time.Duration(p.DelayMS) * time.Millisecond}
	provider := httptest.NewServer(mock)
	defer provider.Close()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestPressureServer$", "-test.timeout=4m")
	cpus, limit := "1", "1200MiB"
	if os.Getenv("IDE8FLOW_PRESSURE_CPUS") == "2" {
		cpus, limit = "2", "2600MiB"
	}
	cmd.Env = append(os.Environ(), "IDE8FLOW_BENCH_CHILD=yes", "GOMAXPROCS="+cpus, "GOMEMLIMIT="+limit)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cancel()
			_ = cmd.Wait()
		}
	}()
	config := pressureConfig{Store: path, Provider: provider.URL, Slots: p.Slots, Profile: os.Getenv("IDE8FLOW_PRESSURE_PROFILE") == "1"}
	if err = json.NewEncoder(in).Encode(config); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(out)
	if !lines.Scan() || !strings.HasPrefix(lines.Text(), "http://127.0.0.1:") {
		t.Fatal("server did not start", lines.Text())
	}
	base := lines.Text()
	trans := &http.Transport{MaxIdleConns: 512, MaxIdleConnsPerHost: 512}
	defer trans.CloseIdleConnections()
	client := http.Client{Transport: trans}
	watcherCtx, stopWatching := context.WithCancel(ctx)
	defer stopWatching()
	var failures atomic.Int32
	request := func(i int, method, url string, body []byte) (io.ReadCloser, bool) {
		requestCtx := ctx
		if strings.HasSuffix(url, "/events") {
			requestCtx = watcherCtx
		}
		r, _ := http.NewRequestWithContext(requestCtx, method, base+url, bytes.NewReader(body))
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: pressureID(i)})
		if method != "GET" {
			r.Header.Set("Content-Type", "application/json")
		}
		if method == "POST" {
			r.Header.Set("Accept", generationMediaType)
		}
		res, err := client.Do(r)
		if err != nil {
			failures.Add(1)
			return nil, false
		}
		if res.StatusCode != 200 {
			res.Body.Close()
			failures.Add(1)
			return nil, false
		}
		return res.Body, true
	}
	var listeners sync.WaitGroup
	for i := 0; i < p.Editors+p.Jobs; i++ {
		body, ok := request(i, "GET", "/api/projects/"+pressureID(i)+"/events", nil)
		if !ok {
			t.Fatal("watch failed")
		}
		listeners.Add(1)
		go func() { defer listeners.Done(); defer body.Close(); _, _ = io.Copy(io.Discard, body) }()
	}
	fmt.Fprintln(in, "start")
	if !lines.Scan() || lines.Text() != "ready" {
		t.Fatal("no ready signal", lines.Text())
	}
	var wg sync.WaitGroup
	var completed, queued, pages atomic.Int32
	first, flow := make([]time.Duration, p.Jobs), make([]time.Duration, p.Jobs)
	start := time.Now()
	for j := 0; j < p.Jobs; j++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			i := j + p.Editors
			data, _ := json.Marshal(flowBrief{ProjectID: pressureID(i), Prompt: fmt.Sprintf("Design a desktop website for a travel collection, version %d", j), Surface: "website", Device: "desktop", Progressive: true, Research: researchOptions{Mode: "auto"}})
			due := start.Add(time.Duration(p.SpreadMS) * time.Millisecond * time.Duration(j) / time.Duration(p.Jobs))
			time.Sleep(time.Until(due))
			body, ok := request(i, "POST", "/api/generate/flow", data)
			if !ok {
				return
			}
			defer body.Close()
			dec := json.NewDecoder(body)
			got, wait := 0, false
			for {
				var e struct{ Type, Step string }
				if dec.Decode(&e) != nil || e.Type == "error" {
					failures.Add(1)
					return
				}
				if e.Step == "queue" && !wait {
					wait = true
					queued.Add(1)
				}
				if e.Type == "checkpoint" {
					pages.Add(1)
					got++
					if got == 1 {
						first[j] = time.Since(due)
					}
				}
				if e.Type == "result" {
					if got != 4 {
						failures.Add(1)
						return
					}
					flow[j] = time.Since(due)
					completed.Add(1)
					return
				}
			}
		}()
	}
	var mu sync.Mutex
	var saves, reads []time.Duration
	for i := 0; i < p.Editors; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			endpoint := "/api/projects/" + pressureID(i)
			screenCopy := page
			for pass := 0; ; pass++ {
				offset := 5 * time.Second * time.Duration(pass*p.Editors+i) / time.Duration(p.Editors)
				if offset >= time.Duration(p.EditSeconds)*time.Second {
					return
				}
				due := start.Add(offset)
				time.Sleep(time.Until(due))
				screenCopy.Design.SourceHTML = strings.Replace(source, "</main>", fmt.Sprintf("<p>Update %d revision %d</p></main>", i, pass), 1)
				data, _ := json.Marshal(projectPatch{Revision: pass + 1, Screens: []screen{screenCopy}})
				body, ok := request(i, "PATCH", endpoint, data)
				if !ok {
					return
				}
				var reply struct{ Revision int }
				err := json.NewDecoder(body).Decode(&reply)
				body.Close()
				if err != nil || reply.Revision != pass+2 {
					failures.Add(1)
					return
				}
				mu.Lock()
				saves = append(saves, time.Since(due))
				mu.Unlock()
				if (i+pass)%3 == 0 {
					before := time.Now()
					resp, ok := request(i, "GET", endpoint, nil)
					if !ok {
						return
					}
					_, err = io.Copy(io.Discard, resp)
					resp.Close()
					if err != nil {
						failures.Add(1)
						return
					}
					mu.Lock()
					reads = append(reads, time.Since(before))
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	fmt.Fprintln(in, "finish")
	var stats pressureStats
	if !lines.Scan() || json.Unmarshal(lines.Bytes(), &stats) != nil {
		t.Fatal("missing metrics", lines.Text())
	}
	in.Close()
	trans.CloseIdleConnections()
	// Closing the watchers releases the child server's graceful shutdown.
	stopWatching()
	listeners.Wait()
	for lines.Scan() {
	}
	if err = cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	fmt.Printf("BENCH cpu%s %d,%d,%d,%d,%d,%d,%d saves=%d save95=%.1f read95=%.1f first95=%.2f flow95=%.2f seconds=%.2f cpu=%.1f rss=%.1f pin=%t active=%d upstream=%d queued=%d completed=%d pages=%d calls=%d searches=%d errors=%d\n", cpus, p.Editors, p.Slots, p.Jobs, p.DelayMS, p.SpreadMS, p.EditSeconds, p.KiB, len(saves), pressureP95(saves), pressureP95(reads), pressureP95(first)/1000, pressureP95(flow)/1000, stats.Seconds, stats.CPU, stats.PeakMiB, stats.Pinned, stats.ActivePeak, mock.peak.Load(), queued.Load(), completed.Load(), pages.Load(), mock.calls.Load(), mock.searches.Load(), failures.Load())
	if p.Editors == 0 && p.Jobs > 0 {
		var size, allocated int64
		var files int
		err := filepath.Walk(filepath.Dir(path), func(name string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.Mode().IsRegular() {
				size += info.Size()
				allocated += (info.Size() + 4095) / 4096 * 4096
				files++
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("STORE projects=%d files=%d logical=%d rounded4096=%d\n", p.Jobs, files, size, allocated)
	}
	if failures.Load() != 0 || int(completed.Load()) != p.Jobs || int(mock.searches.Load()) != p.Jobs || int(mock.calls.Load()) != 6*p.Jobs {
		t.Error("incomplete workload")
	}
}
