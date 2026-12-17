package backend

import (
	"strings"
	"testing"
)

func TestFullPageFormAssociationAndCSS(t *testing.T) {
	source := strings.Replace(testPageSource("Discover"), "</style>", `@layer controls{button{background:url("data:image/svg+xml,%3Csvg%3E%3C/svg%3E")}} @keyframes appear {from{opacity:0}to{opacity:1}}</style>`, 1)
	source = strings.Replace(source, "</main>", `<form id="lookup" action="#page-2"><label>Search<input type="search"></label></form>
	<button type="submit" form="lookup" formaction="#page-3">Discover</button>
	<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M0 0h2v2Z"/></svg>
	<details name="help"><summary>More</summary><p>Info</p></details></main>`, 1)
	if _, err := inspectPageSource(source); err != nil {
		t.Fatal(err)
	}
	files := workspacePageSource(screen{Design: design{SourceHTML: source, SourceRoutes: []string{"first", "second", "third"}}})
	for _, expected := range []string{`form="lookup"`, `action="second.html"`, `formaction="third.html"`} {
		if !strings.Contains(files, expected) {
			t.Fatalf("Missing %v in %s", expected, files)
		}
	}
	for _, unsafe := range []string{`<script>example()</script>`, `<svg onload="example()"></svg>`, `<meta http-equiv="refresh" content="0">`, `<a href="java&#x09;script:example()">Bad</a>`} {
		if _, err := inspectPageSource(strings.Replace(source, "</body>", unsafe+"</body>", 1)); err == nil {
			t.Errorf("Accepted active content %s", unsafe)
		}
	}
}

func TestSiteLandmarksRemainConsistent(t *testing.T) {
	home := strings.Replace(testPageSource("Home"), "<body>", `<body><header><nav><a href="#page-1" aria-current="page">Home</a><a href="#page-2">Discover</a></nav></header>`, 1)
	home = strings.Replace(home, "</body>", "<footer>Help</footer></body>", 1)
	layout := websiteReference(design{SourceHTML: home})
	other := strings.Replace(testPageSource("Discover"), "<main>", "<header>Incorrect brand</header><main><article><header>Article heading</header></article>", 1)
	result := layout.apply(design{SourceHTML: other}, 1)
	if src := result.SourceHTML; strings.Contains(src, "Incorrect brand") || !strings.Contains(src, "<header>Article heading</header>") ||
		!strings.Contains(src, `href="#page-2" aria-current="page"`) || !strings.Contains(src, "<footer>Help</footer>") ||
		!strings.Contains(src, "<h1>Discover</h1>") || strings.Count(src, `aria-current="page"`) != 1 {
		t.Fatal(src)
	}
	if again := layout.apply(result, 1); again.SourceHTML != result.SourceHTML {
		t.Fatal("Repeated syncing changed the source")
	}
}

func TestSelectedEditIsFragmentOnly(t *testing.T) {
	if !validReplacement("Concerts", "text") || !validReplacement(`<aside style="padding:12px">Contact</aside>`, "element") {
		t.Fatal("Valid selection rejected")
	}
	for _, bad := range []string{testPageSource("Full page"), "<style>body{display:none}</style>", "<button onclick='run()'>Go</button>", "<script></script>"} {
		if validReplacement(bad, "element") {
			t.Fatalf("Accepted unscoped change: %s", bad)
		}
	}
}
