package backend

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Check the actual user material before sending anything to search or to a
// generation provider. The model may use any selected design skill, but
// cannot opt the project out of these checks.
func (a *app) beginDesign(ctx context.Context, g *generator, stream generationResponse, user, id, brief, surface, device string, options researchOptions, current *design, selection *pageSelection, continuing bool) bool {
	if options.Mode == "" {
		options.Mode = "auto"
	}
	if options.Mode != "off" && options.Mode != "auto" && options.Mode != "deep" {
		stream.fail(apiError{400, "Choose Auto, Deep or Off for research."})
		return false
	}
	var notes *projectNotes
	var name string
	a.store.view(metadata(id), func(data snapshot) {
		r := data.Projects[id]
		if role := r.role(user); role == "owner" || role == "edit" {
			notes = r.Notes
			name = r.Data.Name
		}
	})
	if name == "" {
		stream.fail(denied)
		return false
	}
	g.report("safety", "Checking the request", "Reviewing the brief and supplied content before contacting design or search providers.", "content-safety")
	review := a.reviewer(user)
	inputs := []string{name, brief}
	if current != nil {
		inputs = append(inputs, designWords(*current))
	}
	if selection != nil {
		inputs = append(inputs, selection.Context, reviewHTML(selection.HTML))
	}
	for _, input := range inputs {
		if err := review.check(ctx, input); err != nil {
			stream.policyError(err)
			return false
		}
	}
	// Model output and third-party material cannot count against the user.
	g.review = a.reviewer("")
	g.memory = &designMemory{app: a, id: id, user: user}
	if notes != nil && (continuing || current != nil) && selection == nil {
		g.memory.previous = notes.Design
	}
	if options.Mode == "off" {
		g.report("research", "Research off", "Skipping web search and saved web findings.")
		return true
	}
	topic := researchTopic(brief, surface, device)
	var cached *researchNotes
	if notes != nil && notes.Research != nil {
		prev := notes.Research
		if prev.Topic == topic || continuing || strings.HasSuffix(topic, "interface design") && strings.HasPrefix(prev.Topic, device+" "+surface+" ") {
			cached = prev
		}
	}
	if cached != nil && g.memory.previous == "" && selection == nil {
		g.memory.previous = notes.Design
	}
	if cached != nil && !options.Refresh && (continuing || time.Since(cached.Updated) < 30*24*time.Hour && (options.Mode == "auto" || cached.Mode == "deep")) {
		g.useResearch(cached, "Using saved project research")
		return true
	}
	if selection != nil || continuing && !options.Refresh {
		g.report("research", "Using existing design context", "No new search is needed for this edit or resumed plan.")
		return true
	}
	if options.Mode == "auto" && !options.Refresh && strings.HasSuffix(topic, "interface design") && len(strings.Fields(brief)) < 6 && !strings.Contains(strings.ToLower(brief), "research") {
		g.report("research", "Working from the brief", "This short brief has no specific research topic. Choose Deep for general design research.")
		return true
	}
	if !g.openRouter || !g.enabled() {
		g.report("research", "No web search", "Connect OpenRouter in Settings to research design patterns. Continuing with the brief and bundled skills.")
		return true
	}
	if ctx.Err() != nil {
		return false
	}
	found := g.collectResearch(ctx, topic, options.Mode)
	if ctx.Err() != nil {
		return false
	}
	if found == nil {
		if cached != nil {
			g.useResearch(cached, "Search unavailable · using saved research")
		} else {
			g.report("research", "No cited findings available", "Search did not return usable sources. Continuing with the brief and bundled skills.", "deep-research")
		}
		return true
	}
	g.useResearch(found, "Research complete")
	if err := g.memory.storeNote("RESEARCH.md", found.markdown(), found); err != nil {
		g.report("research-note", "Check project notes", "Could not update RESEARCH.md. Existing custom files are preserved.")
	}
	return true
}

func (g generator) useResearch(n *researchNotes, title string) {
	g.memory.evidence = n
	detail := []string{fmt.Sprintf("%s · %s", n.Topic, n.Updated.Format("02 Jan 2006"))}
	if n.Mode == "partial" {
		detail = append(detail, "One of the two searches returned usable sources.")
	}
	for _, f := range n.Findings {
		detail = append(detail, f.Advice)
		detail = append(detail, f.Sources...)
	}
	g.report("research", title, strings.Join(detail, "\n"), "deep-research")
}
