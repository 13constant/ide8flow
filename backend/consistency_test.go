package backend

import (
	"strings"
	"testing"
)

func TestConsistencyComparesRepeatedLinksByRegion(t *testing.T) {
	page := func(name, html string) screen {
		return screen{ID: name, Name: name, Design: design{
			Accent: "#AABBCC", Font: "sans", SourceHTML: html,
		}}
	}
	home := page("Home", `<header><a href="#page-1">Home</a><a href="#page-2">Store</a></header>
    <main><a href="#page-2">Shop now</a></main><footer><a href="#page-2">Shop</a></footer>`)
	store := page("Store", `<header><a href="#page-1" aria-label="Home">Logo</a>
    <a href="#special">Offers</a><a href="#page-2" aria-current="page"> Store </a></header>
    <footer><a href="#page-2">Shop</a></footer>`)
	store.Design.Accent = "#aabbcc"
	if got := consistencyReport([]screen{home, store}); !strings.Contains(got, "No differences") {
		t.Fatal(got)
	}
	changed := page("Basket", `<header><a href="#page-2">Store</a><a href="#page-1">Home</a></header>
    <footer><a href="#page-2">Visit</a></footer>`)
	changed.Design.Font, changed.Design.Ink = "mono", "#101010"
	got := consistencyReport([]screen{home, store, changed})
	if !strings.Contains(got, "Basket · palette, typeface, navigation labels, navigation order") || strings.Contains(got, "Store ·") {
		t.Fatal(got)
	}
}

func TestReviewWaitsForFinalScreenAndUsesPlanOrder(t *testing.T) {
	var updates []string
	g := generator{progress: func(step, title, detail string, names ...string) {
		updates = append(updates, step+" "+detail+" "+strings.Join(names, ","))
	}}
	draft := flowDraft{Remaining: []string{"Last"}, Screens: []screen{{ID: "one"}, {ID: "two"}}}
	if ids := g.checkConsistency(flowBrief{}, draft); len(updates) > 0 || len(ids) > 0 {
		t.Fatal("Reviewed an unfinished flow")
	}
	data := snapshot{Projects: map[string]projectRecord{"p": {Owner: "owner", Data: project{ID: "p", Screens: []screen{
		{ID: "two", Name: "Second"}, {ID: "outside", Name: "Unrelated"}, {ID: "one", Name: "First"},
	}}}}}
	input := flowBrief{workspace: &flowWorkspace{
		app: &app{store: seedStore(t, data)}, owner: "owner", projectID: "p",
		state: projectGeneration{PageIDs: []string{"one", "two"}},
	}}
	ids := g.checkConsistency(input, flowDraft{Checkpointed: true})
	if strings.Join(ids, ",") != "one,two" || len(updates) != 1 ||
		!strings.Contains(updates[0], "consistency Compared 2 screens with First") || !strings.HasSuffix(updates[0], " consistency") {
		t.Fatalf("Unexpected review for %v: %v", ids, updates)
	}
}
