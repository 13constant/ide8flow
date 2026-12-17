package backend

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

type pressureProvider struct {
	source                        string
	delay                         time.Duration
	calls, searches, active, peak atomic.Int32
}

func pressureHTML(size int) string {
	page := strings.Replace(testPageSource("Design"), "<body>", `<body><header><nav><a href="#page-1">Home</a><a href="#page-2">Collection</a><a href="#page-3">Detail</a></nav></header>`, 1)
	var rules, items strings.Builder
	for rules.Len() < size*2/3 {
		fmt.Fprintf(&rules, ".item-%d{display:grid;gap:12px;color:var(--ink);background:var(--paper)}", rules.Len())
	}
	for rules.Len()+items.Len()+len(page) < size {
		fmt.Fprintf(&items, "<article><h2>Collection %d</h2><p>Choose a journal or view the details.</p></article>", items.Len())
	}
	page = strings.Replace(page, "</style>", rules.String()+"</style>", 1)
	return strings.Replace(page, "</main>", items.String()+"</main>", 1)
}

// Reply with a real search envelope or streamed OpenRouter delta frames. Batch
// chunks into periodic writes, retaining the cost of parsing individual events.
func (m *pressureProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	payload, err := io.ReadAll(r.Body)
	if err != nil || r.URL.Path != "/chat/completions" {
		http.Error(w, "mock request", 400)
		return
	}
	active := m.active.Add(1)
	for p := m.peak.Load(); active > p && !m.peak.CompareAndSwap(p, active); p = m.peak.Load() {
	}
	defer m.active.Add(-1)
	seq := m.calls.Add(1)
	if bytes.Contains(payload, []byte(`"plugins":`)) {
		m.searches.Add(1)
		time.Sleep(m.delay / 8)
		io.WriteString(w, `{"choices":[{"message":{"content":"Keep product images visible alongside the selected option and check keyboard focus.","annotations":[{"type":"url_citation","url_citation":{"url":"https://www.w3.org/WAI/"}}]}}]}`)
		return
	}
	if !bytes.Contains(payload, []byte(`"stream":true`)) {
		http.Error(w, "stream expected", 400)
		return
	}
	body := strings.Replace(m.source, "<h1>Design", fmt.Sprintf("<h1>Design %d", seq), 1)
	delay := m.delay
	if bytes.Contains(payload, []byte("Before writing any page,")) {
		body = testMarkdownPlan("Home", "Collection", "Item", "Contact")
		delay = m.delay / 4
	}
	w.Header().Set("Content-Type", "text/event-stream")
	start := time.Now()
	const frames = 24
	var out bytes.Buffer
	for k := 1; k <= frames; k++ {
		end := len(body) * k / frames
		out.Reset()
		for i := len(body) * (k - 1) / frames; i < end; i += 80 {
			chunk, _ := json.Marshal(body[i:min(i+80, end)])
			fmt.Fprintf(&out, "data: {\"choices\":[{\"delta\":{\"content\":%s}}]}\n\n", chunk)
		}
		time.Sleep(time.Until(start.Add(delay * time.Duration(k) / frames)))
		if _, err := w.Write(out.Bytes()); err != nil {
			return
		}
		w.(http.Flusher).Flush()
	}
	io.WriteString(w, "data: [DONE]\n\n")
}
