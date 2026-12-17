package backend

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// A website flow has one reference page. Only its site-level landmarks are
// shared. Local headers and footers inside main, articles and sections stay put.
type websiteLayout struct {
	header, footer, css string
	anchors             map[string]bool
	announcement        string
	theme               design
}

func childElement(parent *html.Node, name string) *html.Node {
	if parent == nil {
		return nil
	}
	for n := parent.FirstChild; n != nil; n = n.NextSibling {
		if n.Type == html.ElementNode && n.Data == name {
			return n
		}
	}
	return nil
}

func renderNode(n *html.Node) string {
	if n == nil {
		return ""
	}
	var out strings.Builder
	if html.Render(&out, n) != nil {
		return ""
	}
	return out.String()
}

func websiteReference(d design) websiteLayout {
	doc, err := html.Parse(strings.NewReader(d.SourceHTML))
	if err != nil {
		return websiteLayout{}
	}
	root := childElement(doc, "html")
	body := childElement(root, "body")
	header, footer := childElement(body, "header"), childElement(body, "footer")
	if header == nil && footer == nil {
		return websiteLayout{}
	}
	info, err := inspectPageSource(d.SourceHTML)
	if err != nil {
		return websiteLayout{}
	}
	anchors := pageAnchors(body)
	return websiteLayout{header: renderNode(header), footer: renderNode(footer), css: info.CSS, theme: d, anchors: anchors, announcement: renderNode(siteNotice(body))}
}

func (l websiteLayout) guidance(index int) string {
	if l.header == "" && l.footer == "" {
		return ""
	}
	return fmt.Sprintf("\n\nSite layout for page %d. ide8flow reuses the following site landmarks and their CSS from the first page. Keep this exact branding, type scale, spacing and navigation. Reuse the reference CSS for shared buttons, inputs and other recurring controls inside main as well. Design the complete, distinct main content for the requested destination. Do not add another menu or site footer in main. Scope page-specific styles to main or unique classes.\n%s\n%s\n<style>%s</style>", index+1, l.header, l.footer, l.css)
}

func pageAnchors(root *html.Node) map[string]bool {
	ids := map[string]bool{}
	walkElements(root, func(n *html.Node) {
		if id := elementAttr(n, "id"); id != "" {
			ids["#"+id] = true
		}
	})
	return ids
}

func siteNotice(body *html.Node) *html.Node {
	if body == nil {
		return nil
	}
	for n := body.FirstChild; n != nil; n = n.NextSibling {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "header" || n.Data == "main" {
			break
		}
		for _, class := range strings.Fields(elementAttr(n, "class")) {
			if class == "announce" || class == "announcement-bar" || class == "announcement" {
				return n
			}
		}
	}
	return nil
}

func (l websiteLayout) connectLandmark(node *html.Node, index int, local map[string]bool) {
	current := false
	walkElements(node, func(n *html.Node) {
		if n.Data != "a" {
			return
		}
		href := elementAttr(n, "href")
		if l.anchors[href] && !local[href] && blockID.MatchString(strings.TrimPrefix(href, "#")) {
			for i, a := range n.Attr {
				if a.Key == "href" {
					n.Attr[i].Val = "#page-1" + href
				}
			}
		}
		n.Attr = slices.DeleteFunc(n.Attr, func(a html.Attribute) bool {
			return a.Key == "data-ide8flow-action" || a.Key == "data-spindle-action" || (a.Key == "aria-current" && a.Val == "page")
		})
		if !current && sourceLinkIndex(href) == index && sourceFragment(href) == "" {
			n.Attr = append(n.Attr, html.Attribute{Key: "aria-current", Val: "page"})
			current = true
		}
	})
}

func (l websiteLayout) apply(d design, index int) design {
	if l.header == "" && l.footer == "" {
		return d
	}
	doc, err := html.Parse(strings.NewReader(d.SourceHTML))
	if err != nil {
		return d
	}
	root := childElement(doc, "html")
	body, head := childElement(root, "body"), childElement(root, "head")
	if body == nil || head == nil {
		return d
	}
	local := pageAnchors(body)
	var shared []string
	for _, part := range []struct{ name, markup string }{{"header", l.header}, {"footer", l.footer}} {
		if part.markup == "" {
			continue
		}
		fragment, err := html.ParseFragment(strings.NewReader(part.markup), body)
		if err != nil || len(fragment) != 1 {
			return d
		}
		replacement := fragment[0]
		l.connectLandmark(replacement, index, local)
		if old := childElement(body, part.name); old != nil {
			body.InsertBefore(replacement, old)
			body.RemoveChild(old)
		} else if part.name == "header" {
			body.InsertBefore(replacement, body.FirstChild)
		} else {
			body.AppendChild(replacement)
		}
		shared = append(shared, part.name)
	}
	if l.announcement != "" {
		notice, err := html.ParseFragment(strings.NewReader(l.announcement), body)
		if err == nil && len(notice) == 1 {
			if old := siteNotice(body); old != nil {
				body.RemoveChild(old)
			}
			l.connectLandmark(notice[0], index, local)
			body.InsertBefore(notice[0], childElement(body, "header"))
			shared = append(shared, ".announce", ".announcement-bar", ".announcement")
		}
	}
	// Isolate both sets of selectors so .btn or .nav on one page cannot
	// restyle the site menu, and reference-page cards cannot affect main.
	landmarks := strings.Join(shared, ", ")
	for n := head.FirstChild; n != nil; {
		next := n.NextSibling
		if n.Type == html.ElementNode && n.Data == "style" {
			var role string
			for _, attr := range n.Attr {
				if attr.Key == "data-ide8flow-css" || attr.Key == "data-spindle-css" {
					role = attr.Val
				}
			}
			switch role {
			case "shared":
				head.RemoveChild(n)
			case "local":
			default:
				if css := n.FirstChild; css != nil && css.Type == html.TextNode && !strings.Contains(strings.ToLower(css.Data), "@import") {
					css.Data = "@scope (:root) to (body > :is(" + landmarks + ")) {\n" + scopedRules(css.Data) + "\n}"
					n.Attr = append(n.Attr, html.Attribute{Key: "data-ide8flow-css", Val: "local"})
				}
			}
		}
		n = next
	}
	style := &html.Node{Type: html.ElementNode, Data: "style", Attr: []html.Attribute{{Key: "data-ide8flow-css", Val: "shared"}}}
	style.AppendChild(&html.Node{Type: html.TextNode, Data: "@scope (:root) to (body > :not(" + landmarks + ")) {\n" + scopedRules(l.css) + "\n}"})
	head.AppendChild(style)
	source := renderNode(doc)
	if _, err := inspectPageSource(source); err != nil {
		return d
	}
	d.SourceHTML = source
	d.Accent, d.Ink, d.Paper = l.theme.Accent, l.theme.Ink, l.theme.Paper
	return d
}

func scopedRules(css string) string {
	// In a scope a bare :root would match descendants of the root only.
	return strings.ReplaceAll(css, ":root", ":scope")
}

// Compute an undoable patch for a previously generated flow. Studio commits
// it through the usual revision-checked save, preserving the original on undo.
func (a *app) syncWebsiteLayout(w http.ResponseWriter, r *http.Request) {
	owner := a.requireOwner(w, r)
	if owner == "" {
		return
	}
	var input struct {
		Revision int
		Screen   string
	}
	if !decode(w, r, &input) {
		return
	}
	var p project
	a.store.view(withPages(r.PathValue("id")), func(data snapshot) {
		rec := data.Projects[r.PathValue("id")]
		if role := rec.role(owner); role == "owner" || role == "edit" {
			p = rec.Data
		}
	})
	if p.ID == "" {
		fail(w, denied)
		return
	}
	if p.Revision != input.Revision {
		fail(w, conflict)
		return
	}
	var routes []string
	for _, page := range p.Screens {
		if page.ID == input.Screen && page.Surface == "website" {
			routes = page.Design.SourceRoutes
		}
	}
	if len(routes) < 2 {
		fail(w, apiError{422, "This page has no connected website layout."})
		return
	}
	var layout websiteLayout
	for _, page := range p.Screens {
		if page.ID == routes[0] {
			layout = websiteReference(page.Design)
		}
	}
	patch := make(map[string]design)
	for _, s := range p.Screens {
		index := slices.Index(routes, s.ID)
		if index < 1 || s.Surface != "website" || !slices.Equal(routes, s.Design.SourceRoutes) {
			continue
		}
		if revised := layout.apply(s.Design, index); revised.SourceHTML != s.Design.SourceHTML {
			patch[s.ID] = revised
		}
	}
	jsonResponse(w, http.StatusOK, patch)
}
