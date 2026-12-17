package backend

import (
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

type navIdentity struct {
	position int
	label    string
}

// Check repeated navigation destinations, allowing local links and active states.
// Read markup one page at a time. This does not measure computed browser styles.
func navigationOf(page screen) map[string]navIdentity {
	links := make(map[string]navIdentity)
	if page.Design.SourceHTML == "" {
		return links
	}
	doc, err := html.Parse(strings.NewReader(page.Design.SourceHTML))
	if err != nil {
		return links
	}
	var visit func(*html.Node, string)
	visit = func(n *html.Node, region string) {
		if n.Type == html.ElementNode {
			if region == "" && (n.Data == "nav" || n.Data == "header" || n.Data == "footer") {
				region = n.Data
			}
			if region != "" && n.Data == "a" {
				var target, label string
				for _, attr := range n.Attr {
					switch attr.Key {
					case "href":
						target = attr.Val
					case "aria-label":
						label = attr.Val
					}
				}
				if target == "" || target == "#" {
					return
				}
				// The same destination can have separate labels in the menu and footer.
				target = region + "\x00" + target
				if _, seen := links[target]; seen {
					return
				}
				if label == "" {
					var parts []string
					var readLabel func(*html.Node)
					readLabel = func(child *html.Node) {
						if child.Type == html.TextNode {
							parts = append(parts, child.Data)
						}
						for c := child.FirstChild; c != nil; c = c.NextSibling {
							readLabel(c)
						}
					}
					readLabel(n)
					label = strings.Join(parts, " ")
				}
				links[target] = navIdentity{position: len(links), label: strings.Join(strings.Fields(label), " ")}
				return
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child, region)
		}
	}
	visit(doc, "")
	return links
}

func consistencyReport(pages []screen) string {
	if len(pages) == 0 {
		return ""
	}
	first := pages[0]
	baseline := navigationOf(first)
	var issues []string
	for _, page := range pages[1:] {
		var diff []string
		a, b := first.Design, page.Design
		if !strings.EqualFold(a.Accent, b.Accent) || !strings.EqualFold(a.Paper, b.Paper) || !strings.EqualFold(a.Ink, b.Ink) {
			diff = append(diff, "palette")
		}
		if !strings.EqualFold(a.Font, b.Font) {
			diff = append(diff, "typeface")
		}
		links := navigationOf(page)
		changedLabel, changedOrder := false, false
		order := make([]int, len(links))
		for target, item := range links {
			original, shared := baseline[target]
			if !shared {
				continue
			}
			order[item.position] = original.position + 1
			if item.label != "" && original.label != "" && item.label != original.label {
				changedLabel = true
			}
		}
		previous := 0
		for _, next := range order {
			if next == 0 {
				continue
			}
			if next < previous {
				changedOrder = true
			}
			previous = next
		}
		if changedLabel {
			diff = append(diff, "navigation labels")
		}
		if changedOrder {
			diff = append(diff, "navigation order")
		}
		if len(diff) > 0 {
			issues = append(issues, page.Name+" · "+strings.Join(diff, ", "))
		}
	}
	summary := fmt.Sprintf("Compared %d screens with %s using saved colors, typeface and repeated navigation links.", len(pages), first.Name)
	if len(issues) > 0 {
		return summary + "\nReview these differences\n" + strings.Join(issues, "\n")
	}
	return summary + " No differences found in these checks."
}

func (g generator) checkConsistency(input flowBrief, draft flowDraft) []string {
	if len(draft.Remaining) > 0 || draft.Warning != "" {
		return nil
	}
	pages := draft.Screens
	if w := input.workspace; w != nil && len(w.state.PageIDs) > 0 {
		byID := make(map[string]screen)
		w.app.store.view(withPages(w.projectID), func(data snapshot) {
			record := data.Projects[w.projectID]
			if record.role(w.owner) == "" {
				return
			}
			for _, page := range record.Data.Screens {
				byID[page.ID] = page
			}
		})
		// A collaborator may have rearranged the project during generation.
		pages = nil
		for _, id := range w.state.PageIDs {
			if page, ok := byID[id]; ok {
				pages = append(pages, page)
			}
		}
	}
	if len(pages) < 2 {
		return nil
	}
	g.report("consistency", "Checked cross-page consistency", consistencyReport(pages), "consistency")
	ids := make([]string, len(pages))
	for i, page := range pages {
		ids[i] = page.ID
	}
	return ids
}
