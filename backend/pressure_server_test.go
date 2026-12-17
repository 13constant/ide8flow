package backend

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"runtime"
	"runtime/pprof"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// The load driver and artificial OpenRouter run in the parent. Only the Go
// application, its database and its HTTP clients run in the measured process.
type pressureConfig struct {
	Store, Provider string
	Slots           int
	Profile         bool
}
type pressureStats struct {
	Seconds, CPU, PeakMiB float64
	ActivePeak            int32
	Pinned                bool
}

var pressureProcess = func() (cpu, peak float64) { return -1, -1 }
var pressurePin = func(int) bool { return false }

func TestPressureServer(t *testing.T) {
	if os.Getenv("IDE8FLOW_BENCH_CHILD") != "yes" {
		t.Skip("launched by TestGenerationPressure")
	}
	lines := bufio.NewScanner(os.Stdin)
	var c pressureConfig
	if !lines.Scan() || json.Unmarshal(lines.Bytes(), &c) != nil || !regexp.MustCompile(`^http://127\.0\.0\.1:[0-9]+$`).MatchString(c.Provider) {
		t.Fatal("missing local provider")
	}
	cpus := runtime.GOMAXPROCS(0)
	pinned := pressurePin(cpus)
	t.Setenv("IDE8FLOW_MODERATION_KEY", "")
	t.Setenv("IDE8FLOW_BLOCK_PROFANITY", "1")
	t.Setenv("IDE8FLOW_GENERATION_WORKERS", strconv.Itoa(c.Slots))
	db, err := newStore(c.Store)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	transport := &http.Transport{MaxIdleConnsPerHost: 256}
	defer transport.CloseIdleConnections()
	a := &app{store: db, router: newOpenRouter(c.Provider, &http.Client{Transport: transport, Timeout: 2 * time.Minute})}
	routes := a.routes()
	var active, peak atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/generate/flow" {
			count := active.Add(1)
			defer active.Add(-1)
			for p := peak.Load(); count > p && !peak.CompareAndSwap(p, count); p = peak.Load() {
			}
		}
		routes.ServeHTTP(w, r)
	}))
	defer srv.Close()
	fmt.Println(srv.URL)
	if !lines.Scan() || lines.Text() != "start" {
		return
	}
	runtime.GC()
	if c.Profile {
		f, err := os.CreateTemp(".local", "generation-*.pprof")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		fmt.Fprintln(os.Stderr, "CPU profile", f.Name())
		if err := pprof.StartCPUProfile(f); err != nil {
			t.Fatal(err)
		}
		defer pprof.StopCPUProfile()
		runtime.SetBlockProfileRate(1000000)
		defer func() {
			runtime.SetBlockProfileRate(0)
			bf, err := os.CreateTemp(".local", "wait-*.pprof")
			if err != nil {
				t.Error(err)
				return
			}
			defer bf.Close()
			fmt.Fprintln(os.Stderr, "Wait profile", bf.Name())
			if err := pprof.Lookup("block").WriteTo(bf, 0); err != nil {
				t.Error(err)
			}
		}()
	}
	cpuStart, _ := pressureProcess()
	start := time.Now()
	fmt.Println("ready")
	if !lines.Scan() {
		return
	}
	seconds := time.Since(start).Seconds()
	cpuEnd, peakMiB := pressureProcess()
	stats := pressureStats{Seconds: seconds, CPU: -1, PeakMiB: peakMiB, ActivePeak: peak.Load(), Pinned: pinned}
	if cpuStart >= 0 && cpuEnd >= cpuStart {
		stats.CPU = 100 * (cpuEnd - cpuStart) / seconds
	}
	if err := json.NewEncoder(os.Stdout).Encode(stats); err != nil {
		t.Fatal(err)
	}
}
