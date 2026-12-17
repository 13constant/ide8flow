package backend

import (
	"context"
	"fmt"
	"io"
	"strings"

	"golang.org/x/net/html"
)

type pageSelection struct {
	Kind    string `json:"kind"`
	HTML    string `json:"html"`
	Context string `json:"context"`
}

func (g generator) editSelection(ctx context.Context, b brief) (string, error) {
	selection := b.Selection
	if selection.Kind == "text" {
		g.art = nil
	}
	contextText := fmt.Sprintf("\nPage context: %s\nSelected %s only:\n%s", selection.Context, selection.Kind, selection.HTML)
	plan := flowBrief{Name: b.Name, Prompt: b.Prompt, Device: b.Device, Surface: b.Surface, single: true, revision: true, skillRoot: b.skillRoot,
		context: contextText + "\nPlan an isolated change to this selection only. Preserve everything outside the selection."}
	_, err := g.planPages(ctx, &plan)
	if err != nil {
		return "", err
	}
	skills := skillNames("content-safety", "content-design", "craft-floor", "consistency")
	if g.art != nil {
		skills = append(skills, artSkill)
	}
	notes, err := plan.guidance(skills)
	if err != nil {
		return "", err
	}
	g.report("direction", "Selection edit", plan.direction, skills...)
	instruction := studioRole + "\nReplace only the selected " + selection.Kind + ". Return only the replacement HTML fragment, without fences, commentary, document tags, style elements or JavaScript. Keep local styles inline. Preserve IDs, routes and unrequested text, attributes and controls. For a wording change return only the requested replacement words, HTML escaped. For styling selected words use a span. For a selected element return its complete outer HTML."
	request := "Edit request: " + b.Prompt + "\nApproved edit scope: " + plan.direction + contextText + "\nApply relevant checks only inside this selection:\n" + notes
	instruction += g.artInstructions()
	for attempt := 0; attempt < 2; attempt++ {
		reply, err := g.completeText(ctx, instruction, request)
		if err != nil && !recoverableDesignError(err) {
			return "", err
		}
		replacement := unwrapModelArtifact(publicCompletion(reply), "html")
		if err == nil && validReplacement(replacement, selection.Kind) {
			if problem := g.review.check(ctx, reviewHTML(replacement)); problem != nil {
				return "", problem
			}
			g.report("checking", "Checking the selection", "Validating the replacement before applying it to the page.")
			resolved, err := g.resolveArtwork(ctx, replacement)
			if err == nil && strings.Contains(resolved, blankArtwork) && !strings.Contains(replacement, blankArtwork) {
				return "", pageFailure("The replacement image was unavailable. Your selection is unchanged.")
			}
			return resolved, err
		}
		instruction += " Return a valid replacement for the selection only. Do not return a whole page."
	}
	return "", pageFailure("The model did not return a usable replacement. Your selection is unchanged.")
}

func validReplacement(markup, kind string) bool {
	if strings.TrimSpace(markup) == "" {
		return false
	}
	tokens := html.NewTokenizer(strings.NewReader(markup))
	hasElement := false
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return tokens.Err() == io.EOF && (kind == "text" || hasElement)
		case html.DoctypeToken:
			return false
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			tag := tokens.Token()
			if allowedCode("|html|head|body|title|style|meta|link|script|iframe|object|embed|base|frame|frameset|portal|fencedframe|", tag.Data) {
				return false
			}
			for _, a := range tag.Attr {
				if validatePageAttribute(tag.Data, a) != nil {
					return false
				}
			}
			hasElement = true
		}
	}
}
