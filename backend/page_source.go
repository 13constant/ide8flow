package backend

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

const pageSourceInstruction = `Write the complete source for one original, production-quality frontend page. Return raw HTML5 only. Start with <!doctype html>. Include html with a language, head with a title and viewport, and body with the actual page. Put plain CSS in a style element in the head. Implement the entire layout, including the page's navigation, header, content, controls and footer when appropriate. Use intentional typography, a clear visual hierarchy, a responsive grid, and shared color and spacing variables. Use --accent, --paper and --ink for the primary theme colors. Use custom layout and distinct, task-appropriate interaction patterns. Use native form controls and accessible labels, with useful empty states where the brief supplies no records. Use the page list to make meaningful navigation anchors with href="#page-1", href="#page-2", and so on, matching its numbered order. Mark the main flow anchor using data-ide8flow-action="primary" when it should follow the page's configurable next action. Maintain stable anchor IDs and existing navigation when revising. Use the full HTML and CSS language, including semantic landmarks, native HTML form associations, inline SVG, responsive media, custom properties, container queries and rich CSS states where useful. Prefer self-contained assets or real supplied HTTPS resources. Use fallbacks. Keep site-wide header and footer as direct children of body and keep page-specific content inside main. Do not add scripts or fabricated data. End with </html>.`

var rawPageStart = regexp.MustCompile(`(?i)^<!doctype\s+html\s*>`)
var unsafePageScheme = regexp.MustCompile(`(?i)^(?:javascript|vbscript|file|filesystem|blob):`)
var sourceColor = regexp.MustCompile(`(?i)--(accent|paper|ink)\s*:\s*(#[a-f0-9]{6})\b`)

type pageDocument struct {
	Title string
	CSS   string
}

func inspectPageSource(source string) (pageDocument, error) {
	if !rawPageStart.MatchString(strings.TrimSpace(source)) || !strings.HasSuffix(strings.ToLower(strings.TrimSpace(source)), "</html>") {
		return pageDocument{}, errors.New("Return a complete HTML document from <!doctype html> through </html>.")
	}
	tokens := html.NewTokenizer(strings.NewReader(source))
	var info pageDocument
	var capture string
	var body, head, viewport, content, styled bool
	for {
		switch kind := tokens.Next(); kind {
		case html.ErrorToken:
			if err := tokens.Err(); err != io.EOF {
				return pageDocument{}, err
			}
			if !head || !body || !viewport || !content || strings.TrimSpace(info.Title) == "" || (!styled && strings.TrimSpace(info.CSS) == "") {
				return pageDocument{}, errors.New("Include a title, viewport, stylesheet and visible page content.")
			}
			return info, nil
		case html.DoctypeToken, html.CommentToken:
			continue
		case html.TextToken:
			value := tokens.Token().Data
			switch capture {
			case "title":
				info.Title += value
			case "style":
				info.CSS += value + "\n"
			default:
				content = content || (body && strings.TrimSpace(value) != "")
			}
		case html.EndTagToken:
			if tokens.Token().Data == capture {
				capture = ""
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			element := tokens.Token()
			name := element.Data
			// Standalone pages use browser HTML/CSS semantics. The stricter
			// fragment allowlist belongs only to the legacy section editor.
			if allowedCode("|script|iframe|object|embed|base|frame|frameset|portal|fencedframe|", name) {
				return pageDocument{}, fmt.Errorf("The <%s> element is unavailable in a standalone page.", name)
			}
			if name == "meta" {
				for _, attr := range element.Attr {
					viewport = viewport || (attr.Key == "name" && strings.EqualFold(attr.Val, "viewport"))
				}
			}
			for _, attr := range element.Attr {
				styled = styled || (attr.Key == "style" && strings.TrimSpace(attr.Val) != "") ||
					(name == "link" && attr.Key == "rel" && strings.EqualFold(attr.Val, "stylesheet"))
				if err := validatePageAttribute(name, attr); err != nil {
					return pageDocument{}, err
				}
			}
			switch name {
			case "head":
				head = true
			case "body":
				body = true
			case "style", "title":
				capture = name
			case "img", "svg", "input", "video", "audio", "canvas", "progress", "meter":
				content = content || body
			}
		}
	}
}

func validatePageAttribute(tag string, attr html.Attribute) error {
	name := attr.Key
	if strings.HasPrefix(name, "on") || name == "srcdoc" || name == "data-target" ||
		name == "data-ide8flow-layer" || name == "data-spindle-layer" || name == "ping" || (tag == "meta" && name == "http-equiv") {
		return fmt.Errorf("Remove the active %s attribute from <%s>.", name, tag)
	}
	switch name {
	case "href", "xlink:href", "action", "formaction", "src", "poster":
		value := strings.Map(func(r rune) rune {
			if r <= ' ' || r == 0x7f {
				return -1
			}
			return r
		}, strings.ToLower(attr.Val))
		if (name == "action" || name == "formaction") && (strings.Contains(value, ":") || strings.HasPrefix(value, "//") || strings.Contains(value, "\\")) {
			return errors.New("Use an internal form destination for a prototype.")
		}
		if unsafePageScheme.MatchString(value) || (strings.HasPrefix(value, "data:") &&
			!strings.HasPrefix(value, "data:image/") && !strings.HasPrefix(value, "data:audio/") &&
			!strings.HasPrefix(value, "data:video/")) {
			return fmt.Errorf("Use a safe resource URL for %s on <%s>.", name, tag)
		}
	case "attributename":
		if strings.HasSuffix(strings.ToLower(strings.TrimSpace(attr.Val)), "href") {
			return errors.New("Keep SVG destinations static.")
		}
	case "rel":
		if tag == "link" && !strings.EqualFold(attr.Val, "stylesheet") && !strings.EqualFold(attr.Val, "preconnect") &&
			!strings.EqualFold(attr.Val, "icon") && !strings.EqualFold(attr.Val, "preload") && !strings.EqualFold(attr.Val, "canonical") {
			return errors.New("Use resource links for page styles and assets.")
		}
	}
	return nil
}

func unwrapModelArtifact(source, language string) string {
	source = strings.TrimSpace(source)
	if header, body, ok := strings.Cut(source, "\n"); ok &&
		(strings.EqualFold(strings.TrimSpace(header), "```"+language) || strings.TrimSpace(header) == "```") {
		source = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(body), "```"))
	}
	return source
}

func designFromSource(doc pageDocument, source, surface, name string) design {
	d := design{Layout: targetLayout(surface, strings.ToLower(name)), Brand: name, Title: strings.TrimSpace(doc.Title),
		SourceHTML: source, Image: "none", Font: "sans", Items: []string{}, Accent: "#5353C7", Paper: "#F8F8FC", Ink: "#232433"}
	for _, color := range sourceColor.FindAllStringSubmatch(doc.CSS, -1) {
		switch strings.ToLower(color[1]) {
		case "accent":
			d.Accent = color[2]
		case "paper":
			d.Paper = color[2]
		case "ink":
			d.Ink = color[2]
		}
	}
	return d
}

func sourceFragment(href string) string {
	if _, id, ok := strings.Cut(strings.TrimPrefix(href, "#"), "#"); ok && blockID.MatchString(id) {
		return "#" + id
	}
	return ""
}

func sourceLinkIndex(href string) int {
	href = strings.TrimSuffix(href, sourceFragment(href))
	if value, ok := strings.CutPrefix(href, "#page-"); ok {
		if number, err := strconv.Atoi(value); err == nil && number > 0 {
			return number - 1
		}
	}
	return -1
}

func workspaceSourceName(id string) string {
	if blockID.MatchString(id) {
		return id + ".html"
	}
	return fmt.Sprintf("%x.html", sha256.Sum256([]byte(id)))
}

func workspacePageSource(page screen) string {
	var source strings.Builder
	d := page.Design
	tokens := html.NewTokenizer(strings.NewReader(d.SourceHTML))
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			return source.String()
		}
		raw := string(tokens.Raw())
		if kind == html.StartTagToken {
			tag := tokens.Token()
			if allowedCode("|a|area|form|button|input|", tag.Data) {
				var primary bool
				for _, attr := range tag.Attr {
					primary = primary || ((attr.Key == "data-ide8flow-action" || attr.Key == "data-spindle-action") && attr.Val == "primary")
				}
				for i, attr := range tag.Attr {
					if attr.Key != "href" && attr.Key != "action" && attr.Key != "formaction" {
						continue
					}
					index := sourceLinkIndex(attr.Val)
					if primary && page.Link != "" {
						tag.Attr[i].Val = workspaceSourceName(page.Link)
						raw = tag.String()
					} else if index >= 0 && index < len(d.SourceRoutes) {
						tag.Attr[i].Val = workspaceSourceName(d.SourceRoutes[index]) + sourceFragment(attr.Val)
						raw = tag.String()
					}
				}
			}
		}
		source.WriteString(raw)
	}
}

func (a *app) syncPageSources(before, after project) error {
	previous := make(map[string]screen, len(before.Screens))
	for _, page := range before.Screens {
		previous[page.ID] = page
	}
	root := filepath.Join(a.store.path+".projects", after.ID)
	for _, page := range after.Screens {
		old := previous[page.ID]
		if page.Design.SourceHTML == "" || (page.Design.SourceHTML == old.Design.SourceHTML &&
			page.Link == old.Link && slices.Equal(page.Design.SourceRoutes, old.Design.SourceRoutes)) {
			continue
		}
		if err := writeProjectArtifact(root, "pages/"+workspaceSourceName(page.ID), []byte(workspacePageSource(page))); err != nil {
			return err
		}
	}
	return nil
}

func pageLandmarks(source string) map[string]int {
	landmarks := make(map[string]int)
	tokens := html.NewTokenizer(strings.NewReader(source))
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return landmarks
		case html.StartTagToken:
			tag := tokens.Token()
			if !allowedCode("|header|nav|main|section|aside|footer|form|", tag.Data) {
				continue
			}
			key := tag.Data
			for _, attr := range tag.Attr {
				if attr.Key == "id" && attr.Val != "" {
					key += "#" + attr.Val
					break
				}
			}
			landmarks[key]++
		}
	}
}

func (a *app) validatePage(w http.ResponseWriter, r *http.Request) {
	if a.requireOwner(w, r) == "" {
		return
	}
	var input struct{ HTML string }
	if !decodeJSON(w, r.Body, &input) {
		return
	}
	owner, _ := a.owner(r)
	if err := a.reviewer(owner).check(r.Context(), reviewHTML(input.HTML)); err != nil {
		fail(w, err)
		return
	}
	if _, err := inspectPageSource(input.HTML); err != nil {
		fail(w, apiError{http.StatusUnprocessableEntity, err.Error()})
		return
	}
	jsonResponse(w, http.StatusOK, struct{}{})
}
