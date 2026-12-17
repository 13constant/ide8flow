package backend

import (
	"context"
	"io"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

const blankArtwork = "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7"

var artworkAttribute = regexp.MustCompile("(?i)data-(ide8flow-art|art-prompt)")

// Only completed, validated img elements can request artwork. Preserve all
// unrelated source bytes, including whitespace, styles and escaped markup.
func (g generator) resolveArtwork(ctx context.Context, source string) (string, error) {
	if !artworkAttribute.MatchString(source) {
		return source, nil
	}
	tokens := html.NewTokenizer(strings.NewReader(source))
	var out strings.Builder
	// A tiny generated document must not be able to expand a single large
	// response into unbounded copies by repeating the same identifier.
	budget := 24 << 20
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		kind := tokens.Next()
		if kind == html.ErrorToken {
			if tokens.Err() != io.EOF {
				return "", tokens.Err()
			}
			return out.String(), nil
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			out.Write(tokens.Raw())
			continue
		}
		raw := string(tokens.Raw())
		tag := tokens.Token()
		if tag.Data != "img" {
			out.WriteString(raw)
			continue
		}
		node := &html.Node{Attr: tag.Attr}
		id := strings.TrimSpace(elementAttr(node, "data-ide8flow-art"))
		prompt := strings.TrimSpace(elementAttr(node, "data-art-prompt"))
		ratio := elementAttr(node, "data-art-ratio")
		src := elementAttr(node, "src")
		if prompt == "" && ratio == "" && (id == "" || src != "") {
			out.WriteString(raw)
			continue
		}
		var generated string
		if budget > 0 {
			generated = g.requestArt(ctx, id, prompt, ratio)
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if len(generated) > budget {
			g.report("image-size", "Repeated image skipped", "The repeated artwork would make this page too large. Kept the layout fallback.", artSkill)
			generated = ""
			budget = 0
		}
		tag.Attr = slices.DeleteFunc(tag.Attr, func(a html.Attribute) bool {
			switch a.Key {
			case "data-art-prompt", "data-art-ratio", "data-ide8flow-art":
				return true
			case "src", "srcset":
				return generated != "" || src == ""
			}
			return false
		})
		if generated != "" {
			budget -= len(generated)
			tag.Attr = append(tag.Attr, html.Attribute{Key: "src", Val: generated}, html.Attribute{Key: "data-ide8flow-art", Val: id})
		} else if src == "" {
			tag.Attr = append(tag.Attr, html.Attribute{Key: "src", Val: blankArtwork})
		}
		out.WriteString(tag.String())
	}
}

// Recover the original pixels from saved pages on Resume. Never import a
// network URL or let a saved page trigger a provider call.
func (run *imageRun) remember(n *html.Node) {
	if run == nil || n.Data != "img" {
		return
	}
	id := elementAttr(n, "data-ide8flow-art")
	src := elementAttr(n, "src")
	if artSlug.MatchString(id) && (strings.HasPrefix(src, "data:image/jpeg;base64,") || strings.HasPrefix(src, "data:image/png;base64,")) && run.assets[id] == "" {
		run.assets[id] = src
	}
}
