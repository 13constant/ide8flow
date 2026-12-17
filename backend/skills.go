package backend

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

type designSkill struct {
	name, description, path, source string
	triggers                        []string
	content                         []byte
}

type skillSummary struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Source      string `json:"source,omitempty"`
}

func describeSkills(names []string) []skillSummary {
	var list []skillSummary
	for _, item := range skillCatalog {
		if slices.Contains(names, item.name) {
			list = append(list, skillSummary{Name: item.name, Description: item.description, Source: item.source})
		}
	}
	return list
}

// The bundled files use single-line plain YAML scalars. Only bundled names
// become paths. Project overrides supply guidance, never routing metadata.
var skillCatalog = func() []designSkill {
	paths, err := fs.Glob(agentKit, ".agents/skills/*/SKILL.md")
	if err != nil {
		panic(err)
	}
	var catalog []designSkill
	for _, path := range paths {
		content, err := agentKit.ReadFile(path)
		if err != nil {
			panic(err)
		}
		header, _, _ := skillParts(content)
		s := designSkill{path: path, content: content}
		for _, line := range strings.Split(header, "\n") {
			key, value, _ := strings.Cut(strings.TrimSpace(line), ": ")
			switch key {
			case "name":
				s.name = value
			case "description":
				s.description = value
			case "source":
				s.source = value
			case "triggers":
				s.triggers = strings.Split(value, ", ")
			}
		}
		if s.path != ".agents/skills/"+s.name+"/SKILL.md" || s.description == "" || len(s.triggers) == 0 {
			panic("Invalid bundled skill " + path)
		}
		catalog = append(catalog, s)
	}
	return catalog
}()

func skillParts(content []byte) (string, string, bool) {
	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	text, _ = strings.CutPrefix(text, "---\n")
	return strings.Cut(text, "\n---\n")
}

func skillNames(names ...string) []string {
	var found []string
	for _, skill := range skillCatalog {
		if slices.Contains(names, skill.name) {
			found = append(found, skill.name)
		}
	}
	return found
}

func skillCatalogText() string {
	var out strings.Builder
	for _, skill := range skillCatalog {
		fmt.Fprintf(&out, "- %s: %s\n", skill.name, skill.description)
	}
	return out.String()
}

func matchesSkills(text string) []string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	query := " " + strings.Join(words, " ") + " "
	var matches []string
	for _, skill := range skillCatalog {
		for _, trigger := range skill.triggers {
			if strings.Contains(query, " "+trigger+" ") {
				matches = append(matches, skill.name)
				break
			}
		}
	}
	return matches
}

// Choose one primary layout approach for a page. An explicit choice takes
// precedence over the planner, then the page's job and the project surface.
func (input flowBrief) pageMode(step *flowStep, explicit []string) string {
	for _, choices := range [][]string{explicit, step.Skills} {
		for _, name := range choices {
			if isPageMode(name) {
				return name
			}
		}
	}
	texts := []string{step.Name, step.Purpose}
	if input.single {
		texts = append(texts, input.Prompt)
	}
	for _, text := range texts {
		for _, name := range matchesSkills(text) {
			if isPageMode(name) {
				return name
			}
		}
	}
	if input.Surface == "website" && strings.EqualFold(step.Name, "Home") {
		return "persuade"
	}
	return "operate"
}

func isPageMode(name string) bool {
	return name == "read" || name == "operate" || name == "persuade"
}

func (input flowBrief) selectSkills(step *flowStep) []string {
	names := []string{"content-safety"}
	for _, word := range strings.Fields(input.Prompt) {
		if slug, ok := strings.CutPrefix(strings.Trim(word, ".,()!?:;"), "$"); ok {
			names = append(names, slug)
		}
	}
	if step == nil {
		names = append(names, "general", "shape", "enhance-prompt", "information-architecture", "design-system", "consistency")
		// A multi-page brief may mention several mutually exclusive layouts.
		names = append(names, slices.DeleteFunc(matchesSkills(input.Prompt), isPageMode)...)
	} else {
		explicit := slices.Clone(names)
		names = append(names, "html-css", "responsive-layout", "accessibility", "design-system", "craft-floor", "consistency")
		if !input.single && input.Surface != "component" {
			names = append(names, "prototyping")
		}
		names = append(names, step.Skills...)
		names = append(names, matchesSkills(step.Name+" "+step.Purpose)...)
		if input.single || input.Surface == "component" {
			names = append(names, matchesSkills(input.Prompt)...)
		}
		if isStoreBrief(input.Prompt) {
			if isStorePage(step) {
				names = append(names, "commerce")
			}
			// A gallery of products is common in a shop. The word gallery
			// alone is insufficient evidence of a creative portfolio.
			if !slices.Contains(explicit, "portfolio") && !portfolioIntent.MatchString(input.Prompt+" "+step.Name+" "+step.Purpose) {
				names = slices.DeleteFunc(names, func(n string) bool { return n == "portfolio" })
			}
		}
		names = slices.DeleteFunc(names, isPageMode)
		if input.Surface != "component" {
			names = append(names, input.pageMode(step, explicit))
		} else {
			names = append(names, explicit...)
		}
	}
	if input.Surface == "component" {
		names = append(names, "component-states")
	}
	if input.Device == "mobile" && input.Surface == "app" {
		names = append(names, "mobile-app")
	}
	if input.revision {
		names = append(names, "source-refinement")
	}
	if input.art != nil {
		names = append(names, artSkill)
	}
	return skillNames(names...)
}

func (input flowBrief) guidance(names []string) (string, error) {
	var out strings.Builder
	if input.skillRoot != "" && slices.Contains(names, "general") {
		guide, err := os.ReadFile(filepath.Join(input.skillRoot, "AGENTS.md"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		// Keep external runner API instructions out of design completions.
		guidance, _, _ := strings.Cut(string(guide), "## Work and save")
		if _, plan, ok := strings.Cut(guidance, "## Plan before editing"); ok {
			out.WriteString(plan)
		}
	}
	for _, skill := range skillCatalog {
		if !slices.Contains(names, skill.name) {
			continue
		}
		content := skill.content
		if input.skillRoot != "" {
			local, err := os.ReadFile(filepath.Join(input.skillRoot, filepath.FromSlash(skill.path)))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return "", err
			}
			if err == nil {
				content = local
			}
		}
		_, body, ok := skillParts(content)
		if !ok {
			body = string(content)
		}
		fmt.Fprintf(&out, "\n%s\n%s\n", skill.name, strings.TrimSpace(body))
	}
	return out.String(), nil
}
