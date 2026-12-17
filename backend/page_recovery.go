package backend

import (
	"context"
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

const studioRole = "ide8flow handles all API calls, file operations, validation and progress reports. Use the project references for design guidance only. Do not request access, call tools, describe your work or include a report. Avoid decorative emoji and sparkle icons unless explicitly requested. Choose icons that describe the action."

type pageRequest struct {
	input, surface, project, title string
	workspace                      *flowWorkspace
}

// Some compatible endpoints put a thinking block directly in content.
// Remove it before parsing a public plan or checkpointing any source.
func publicCompletion(text string) string {
	for _, tag := range []string{"think", "thinking", "analysis"} {
		if strings.HasPrefix(strings.TrimSpace(text), "<"+tag+">") {
			_, rest, found := strings.Cut(text, "</"+tag+">")
			if !found {
				return ""
			}
			text = strings.TrimLeft(rest, "\r\n")
		}
	}
	return text
}

// Only the provider path tolerates a wrapper. Keep the original bytes of the
// document and use HTML tokens so a closing tag in a CSS string or comment
// cannot be mistaken for the end of the page.
func modelDocument(text, title string) (string, bool) {
	tokens := html.NewTokenizer(strings.NewReader(text))
	start, end, headEnd, bodyEnd := -1, -1, -1, -1
	var offset int
	var doctype, root, hasTitle, viewport bool
	for end < 0 {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			break
		}
		pos := offset
		offset += len(tokens.Raw())
		switch kind {
		case html.DoctypeToken:
			if start < 0 && rawPageStart.Match(tokens.Raw()) {
				start, doctype = pos, true
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tag := tokens.Token()
			if start < 0 {
				if tag.Data != "html" && tag.Data != "head" {
					continue
				}
				start = pos
			}
			switch tag.Data {
			case "html":
				root = true
			case "title":
				hasTitle = true
			case "meta":
				for _, attr := range tag.Attr {
					viewport = viewport || (attr.Key == "name" && strings.EqualFold(attr.Val, "viewport"))
				}
			}
		case html.EndTagToken:
			if start < 0 {
				continue
			}
			switch tokens.Token().Data {
			case "head":
				headEnd = pos
			case "body":
				bodyEnd = offset
			case "html":
				end = offset
			}
		}
	}
	if start < 0 {
		return "", false
	}
	if end < 0 && bodyEnd < 0 {
		return text[start:], false
	}
	if end < 0 {
		end = bodyEnd
	}
	source := text[start:end]
	if headEnd >= start && headEnd < end && (!hasTitle || !viewport) {
		var meta string
		if !hasTitle {
			meta += "<title>" + html.EscapeString(title) + "</title>"
		}
		if !viewport {
			meta += "<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">"
		}
		source = source[:headEnd-start] + meta + source[headEnd-start:]
	}
	if !root {
		source = strings.TrimPrefix(source, rawPageStart.FindString(source))
		source = "<html>" + source
		doctype = false
	}
	if !doctype {
		source = "<!doctype html>\n" + source
	}
	if end == bodyEnd {
		source += "</html>"
	}
	return source, true
}

func joinPageChunks(previous, reply string) string {
	if previous == "" {
		return reply
	}
	// Some providers restart the page or echo the last lines on continuation.
	// Never trim ordinary whitespace at the seam, which may be mid-sentence.
	if strings.HasPrefix(strings.TrimSpace(reply), "```") {
		reply = unwrapModelArtifact(reply, "html")
	}
	trimmed := strings.TrimSpace(reply)
	onlyDoctype := strings.TrimSpace(strings.TrimPrefix(previous, rawPageStart.FindString(previous))) == ""
	if rawPageStart.MatchString(trimmed) || (strings.HasPrefix(strings.ToLower(trimmed), "<html") && !onlyDoctype) {
		return reply
	}
	// A long repeated prefix is safe to de-duplicate. Short runs of closing
	// tags are often intentional in deeply nested layouts.
	const match = 32
	if len(reply) >= match {
		at := strings.LastIndex(previous, reply[:match])
		if at >= 0 && strings.HasPrefix(reply, previous[at:]) {
			return previous[:at] + reply
		}
	}
	return previous + reply
}

// Unvalidated source stays in the private generation checkpoint. It is never
// exposed as a screen, page file, or export until it passes inspectPageSource.
func (r pageRequest) checkpoint(source string) error {
	if r.workspace == nil || r.workspace.state.PendingHTML == source {
		return nil
	}
	r.workspace.state.PendingHTML = source
	return r.workspace.record()
}

type pageFailure string

func (e pageFailure) Error() string { return string(e) }
func (e pageFailure) Unwrap() error { return errIncompleteDesign }

func (g generator) writePageSource(ctx context.Context, r pageRequest) (design, error) {
	instruction := studioRole + "\n" + pageSourceInstruction +
		" Use real HTML and CSS throughout. Keep internal routes as numbered anchors. An optional section is written #page-1#section-id. A local #section must exist in this document. Every navigation label must describe its destination. Do not send unrelated controls to a convenient page. Put site-wide banners inside the shared header. Use real native interactions, including accessible details, popovers or labels with CSS state. Leave out controls that cannot do anything. Never display design instructions, filler disclaimers, placeholder labels, internal checks or invented claims in the UI. No JavaScript, event handlers or embedded browsing contexts. Output the document alone, without a code fence."
	instruction += g.artInstructions()
	var partial string
	if r.workspace != nil {
		partial = r.workspace.state.PendingHTML
	}
	input := r.input
	repaired := false
	// Bound automatic repeat calls on a paid provider. Resume flow can keep
	// extending the saved document without a byte, token or page-count limit.
	const automaticContinuations = 3
	continued := 0
	for {
		if err := ctx.Err(); err != nil {
			return design{}, err
		}
		if partial != "" {
			if continued == automaticContinuations {
				return design{}, pageFailure("The model stopped before the end of the page.")
			}
			continued++
			g.report("repair", "Continuing the page", fmt.Sprintf("Continuing from %.1f KB of unfinished HTML and CSS.", float64(len(partial))/1024))
		}
		reply, err := g.requestText(ctx, instruction, input, partial)
		reply = publicCompletion(reply)
		if ctx.Err() != nil {
			return design{}, ctx.Err()
		}
		if err != nil && !recoverableDesignError(err) {
			return design{}, err
		}
		var issue string
		var rejected string
		source, complete := modelDocument(joinPageChunks(partial, reply), r.title)
		if source != "" {
			if err := g.review.check(ctx, reviewHTML(source)); err != nil {
				return design{}, err
			}
		}
		switch {
		case complete:
			doc, problem := inspectPageSource(source)
			if problem == nil {
				return designFromSource(doc, source, r.surface, r.project), nil
			}
			issue, rejected = problem.Error(), source
		case strings.TrimSpace(reply) == "":
			issue = "The model returned no page content."
		case source == "":
			issue = "The model replied without an HTML document."
		case partial != "" && (len(source) <= len(partial) || strings.TrimSpace(source) == strings.TrimSpace(partial)):
			issue = "The model repeated the unfinished page."
		default:
			partial = source
			if err := r.checkpoint(partial); err != nil {
				return design{}, err
			}
			continue
		}
		if repaired {
			return design{}, pageFailure(issue)
		}
		repaired = true
		partial = ""
		g.report("repair", "Repairing page source", issue+" Requesting a corrected document.")
		input = r.input
		if rejected != "" {
			input += "\n\nPrevious page to correct:\n" + rejected
		}
		input += "\n\nThe last response failed validation. " + issue + " Return one full corrected HTML page from <!doctype html> through </html>, including all CSS and body content."
	}
}
