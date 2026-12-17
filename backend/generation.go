package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type project struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Brief    string    `json:"brief"`
	Screens  []screen  `json:"screens"`
	Revision int       `json:"revision"`
	Updated  time.Time `json:"updated"`
}

type screen struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Link    string `json:"link,omitempty"`
	Surface string `json:"surface,omitempty"`
	Design  design `json:"design"`
}

type design struct {
	SourceHTML   string   `json:"sourceHTML,omitempty"`
	SourceRoutes []string `json:"sourceRoutes,omitempty"`
	Layout       string   `json:"layout"`
	Image        string   `json:"image"`
	Font         string   `json:"font"`
	Brand        string   `json:"brand"`
	Label        string   `json:"label"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Action       string   `json:"action"`
	Heading      string   `json:"heading"`
	Items        []string `json:"items"`
	Accent       string   `json:"accent"`
	Paper        string   `json:"paper"`
	Ink          string   `json:"ink"`
	Order        []string `json:"order,omitempty"`
	Blocks       []block  `json:"blocks,omitempty"`
}

type block struct {
	ID    string   `json:"id"`
	Kind  string   `json:"kind"`
	Title string   `json:"title"`
	Text  string   `json:"text"`
	Items []string `json:"items,omitempty"`
	HTML  string   `json:"html,omitempty"`
	CSS   string   `json:"css,omitempty"`
}

func legacyStarterProject() project {
	art := design{
		Layout: "editorial", Image: "northline", Font: "serif",
		Brand: "Northline", Label: "SMALL-GROUP EXPEDITIONS",
		Title:       "Go where the\nroad ends.",
		Description: "Small-group adventures in the world's wildest places.",
		Action:      "Explore trips", Heading: "The wild is calling.",
		Items:  []string{"Faroe Islands", "The Dolomites", "Iceland"},
		Accent: "#D6E894", Paper: "#F3F0E7", Ink: "#212720",
	}
	return project{
		ID: token(), Name: "Northline Studio", Revision: 1, Updated: time.Now(),
		Brief: "An editorial travel site for small-group expeditions. Pair expansive landscape photography with warm paper and moss tones.",
		Screens: []screen{
			{ID: "desktop", Name: "Landing page", Width: 1440, Height: 1024, Design: art},
			{ID: "mobile", Name: "Mobile landing", Width: 390, Height: 844, Design: art},
		},
	}
}

func blankProject(name string) project {
	return project{ID: token(), Name: name, Screens: []screen{}, Revision: 1, Updated: time.Now()}
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var quotedName = regexp.MustCompile(`(?i)\b(?:called|named|for)\s+["“]([^"”]+)["”]|\b(?:called|named)\s+([\p{L}\p{N}][\p{L}\p{N} &-]{0,32})`)
var colorInPrompt = regexp.MustCompile(`(?i)#[0-9a-f]{6}\b`)
var blockID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func validDesign(d design) bool {
	if d.SourceHTML != "" {
		if len(d.Blocks) != 0 || len(d.Order) != 0 {
			return false
		}
		for _, id := range d.SourceRoutes {
			if !blockID.MatchString(id) {
				return false
			}
		}
		if _, err := inspectPageSource(d.SourceHTML); err != nil {
			return false
		}
	}
	switch d.Layout {
	case "blank", "editorial", "landing", "dashboard", "storefront", "portfolio", "app", "form", "component":
	default:
		return false
	}
	if (d.Font != "serif" && d.Font != "sans" && d.Font != "mono") ||
		(d.Image != "northline" && d.Image != "dolomites" && d.Image != "iceland" && d.Image != "none") ||
		!hexColor.MatchString(d.Accent) || !hexColor.MatchString(d.Paper) || !hexColor.MatchString(d.Ink) {
		return false
	}
	for _, item := range d.Items {
		if strings.TrimSpace(item) == "" {
			return false
		}
	}
	return validBlocks(d)
}

func validBlocks(d design) bool {
	if d.Order == nil {
		return len(d.Blocks) == 0
	}
	if len(d.Order) == 0 {
		return false
	}
	remaining := map[string]bool{"intro": true, "content": true}
	for _, item := range d.Blocks {
		if remaining[item.ID] || !blockID.MatchString(item.ID) || item.ID == "header" || item.ID == "footer" ||
			strings.TrimSpace(item.Title) == "" {
			return false
		}
		switch item.Kind {
		case "text", "features", "callout", "form", "table", "component":
			if item.HTML != "" || item.CSS != "" {
				return false
			}
		case "html":
			if checkHTMLModule(item.HTML, item.CSS) != nil {
				return false
			}
		default:
			return false
		}
		for _, sub := range item.Items {
			if strings.TrimSpace(sub) == "" {
				return false
			}
		}
		remaining[item.ID] = true
	}
	for _, id := range d.Order {
		if !remaining[id] {
			return false
		}
		delete(remaining, id)
	}
	for _, item := range d.Blocks {
		if remaining[item.ID] {
			return false
		}
	}
	return true
}

func validText(value string, max int) bool {
	return strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= max
}

func validProject(p project) bool { return validProjectChanges(project{}, p) }

func validProjectChanges(before, p project) bool {
	if !validText(p.Name, 96) || p.Screens == nil || !validLinks(p.Screens) {
		return false
	}
	prior := make(map[string]screen, len(before.Screens))
	for _, s := range before.Screens {
		prior[s.ID] = s
	}
	for _, page := range p.Screens {
		if old, ok := prior[page.ID]; ok && reflect.DeepEqual(page, old) {
			continue
		}
		if !validScreen(page) {
			return false
		}
	}
	return true
}

type generator struct {
	provider string
	imageOptions
	art                 *imageRun
	images              imageReferences
	review              contentReview
	memory              *designMemory
	endpoint            string
	key                 string
	model               string
	client              *http.Client
	openRouter          bool
	maxCompletionTokens int
	progress            func(step, title, detail string, names ...string)
}

type brief struct {
	Images      imageReferences `json:"images,omitempty"`
	Research    researchOptions `json:"research,omitempty"`
	ReferenceID string          `json:"referenceId,omitempty"`
	reference   *screen
	ProjectID   string         `json:"projectId,omitempty"`
	Prompt      string         `json:"prompt"`
	Current     *design        `json:"current,omitempty"`
	Device      string         `json:"device"`
	Section     string         `json:"section,omitempty"`
	Selection   *pageSelection `json:"selection,omitempty"`
	Surface     string         `json:"surface,omitempty"`
	Name        string         `json:"name,omitempty"`
	skillRoot   string
}

func validSurface(value string) bool {
	return value == "" || value == "website" || value == "app" || value == "component"
}

func (g generator) propose(ctx context.Context, input brief) (design, error) {
	if g.enabled() || (input.Current != nil && input.Current.SourceHTML != "") {
		return g.generate(ctx, input)
	}
	if input.Current == nil {
		return g.generate(ctx, input)
	}
	g.report("selection", "Preparing the selection", "Loading the current design so the changes can be reviewed against it.")
	before := *input.Current
	editing := before
	editing.Blocks, editing.Order = nil, nil
	if input.Section == "content" {
		editing.Title = before.Heading
	}
	if input.Section != "" {
		index := slices.IndexFunc(before.Blocks, func(item block) bool { return item.ID == input.Section })
		if index >= 0 {
			item := before.Blocks[index]
			editing.Title, editing.Description = item.Title, item.Text
			if item.Kind == "html" {
				editing.Blocks, editing.Order = []block{item}, []string{item.ID}
			}
			if item.Items != nil {
				editing.Items = item.Items
			}
		}
	}
	input.Current = &editing
	after, err := g.generate(ctx, input)
	if err != nil {
		return design{}, err
	}
	if input.Section == "" {
		after.Order, after.Blocks = before.Order, before.Blocks
		return after, nil
	}
	switch input.Section {
	case "intro":
		before.Title, before.Description, before.Label, before.Action, before.Image = after.Title, after.Description, after.Label, after.Action, after.Image
	case "content":
		before.Heading, before.Items = after.Heading, after.Items
		if after.Heading == editing.Heading && after.Title != editing.Title && strings.TrimSpace(after.Title) != "" {
			before.Heading = after.Title
		}
	default:
		before.Blocks = slices.Clone(before.Blocks)
		for i, item := range before.Blocks {
			if item.ID == input.Section {
				item.Title, item.Text = after.Title, after.Description
				if item.Kind == "features" || item.Kind == "form" || item.Kind == "table" {
					item.Items = after.Items
				}
				if item.Kind == "html" {
					if index := slices.IndexFunc(after.Blocks, func(candidate block) bool { return candidate.ID == item.ID && candidate.Kind == "html" }); index >= 0 {
						item.HTML, item.CSS = after.Blocks[index].HTML, after.Blocks[index].CSS
					}
				}
				before.Blocks[i] = item
			}
		}
	}
	return before, nil
}

func (g generator) enabled() bool {
	return g.endpoint != "" && g.model != ""
}

func (g generator) generate(ctx context.Context, input brief) (design, error) {
	if !g.enabled() {
		if input.Current != nil && input.Current.SourceHTML != "" {
			return design{}, errors.New("Connect an AI model to refine this page, or edit its HTML and CSS in Code.")
		}
		g.report("drafting", "Building the screen", "Matching the brief to a local layout and applying its fields and style.")
		return starterDesign(input)
	}
	plan := flowBrief{Name: input.Name, Surface: input.Surface, Device: input.Device, Prompt: input.Prompt, single: true,
		skillRoot: input.skillRoot, revision: input.Current != nil}
	if ref := input.reference; ref != nil {
		g.report("reference", "Using the selected screen", "Matching recurring controls and visual styles to "+ref.Name+".", "consistency")
		plan.context = "\n\nSelected design reference: " + ref.Name + referenceGuidance(ref.Design)
		if ref.Design.SourceHTML != "" {
			plan.context += fmt.Sprintf("\nKeep existing #page-N link targets. The new screen is #page-%d in this flow.", max(len(ref.Design.SourceRoutes), 1)+1)
		}
	}
	if input.Current != nil {
		plan.context = "\n\nExisting page title: " + input.Current.Title
		if input.Current.SourceHTML != "" {
			plan.context += "\nCurrent page source:\n" + input.Current.SourceHTML
		}
	}
	steps, err := g.planPages(ctx, &plan)
	if err != nil {
		return design{}, err
	}
	step := steps[0]
	skills := plan.selectSkills(&step)
	notes, err := plan.guidance(skills)
	if err != nil {
		return design{}, err
	}
	g.report("direction", "Design plan", strings.TrimSpace(plan.direction+"\n"+step.Purpose), skills...)
	request := fmt.Sprintf("Project: %s\nSurface: %s\nViewport: %s\nPage: %s\n\nBrief:\n%s\n\nDesign plan:\n%s\n%s\n\nPage design guidance:\n%s", input.Name, input.Surface, input.Device, step.Name, input.Prompt, plan.direction, step.Purpose, notes)
	if input.reference != nil {
		request += plan.context
	} else {
		request += g.designEvidence()
	}
	if input.Current != nil {
		g.report("selection", "Preparing the existing page", "Loading its source for a focused revision.")
		if input.Current.SourceHTML != "" {
			request += "\n\nCurrent page source:\n" + input.Current.SourceHTML
		} else {
			request += "\n\nExisting heading: " + input.Current.Title + "\nExisting content: " + input.Current.Description
			for _, block := range input.Current.Blocks {
				request += "\n\n" + block.Title + "\n" + block.Text + "\n" + block.HTML + "\n" + block.CSS
			}
		}
	}
	d, err := g.writePageSource(ctx, pageRequest{input: request, surface: input.Surface, project: input.Name, title: step.Name})
	if err != nil {
		return design{}, err
	}
	d.SourceHTML, err = g.resolveArtwork(ctx, d.SourceHTML)
	if err != nil {
		return design{}, err
	}
	if input.Current != nil {
		d.SourceRoutes = input.Current.SourceRoutes
	} else if input.reference != nil {
		d.SourceRoutes = slices.Clone(input.reference.Design.SourceRoutes)
	}
	g.report("checking", "Checked page source", "The complete HTML document and stylesheet are ready to render.")
	return d, nil
}

func describeDesign(d design, rationale string) string {
	layout := map[string]string{
		"editorial": "Editorial page", "landing": "Landing page", "dashboard": "Dashboard",
		"storefront": "Storefront", "portfolio": "Portfolio", "app": "App workspace",
		"form": "Form", "component": "Component", "blank": "Blank frame",
	}[d.Layout]
	sections := make([]string, 0, len(d.Blocks))
	for _, block := range d.Blocks {
		sections = append(sections, block.Title)
	}
	var lines []string
	if rationale = strings.TrimSpace(rationale); rationale != "" {
		lines = append(lines, rationale)
	}
	lines = append(lines, fmt.Sprintf("%s · %s type · %s accent", layout, d.Font, d.Accent))
	if len(sections) > 0 {
		lines = append(lines, "Editable sections · "+strings.Join(sections, ", "))
	}
	return strings.Join(lines, "\n")
}

var errIncompleteDesign = errors.New("the model did not return a complete design")

func (g generator) completeText(ctx context.Context, instruction, input string) (string, error) {
	return g.requestText(ctx, instruction, input, "")
}

// A continuation carries the unfinished document as assistant output. It is
// never part of the system instructions, and never includes reasoning fields.
func (g generator) requestText(ctx context.Context, instruction, input, partial string) (string, error) {
	assets := make(embeddedImages)
	input = assets.compact(input)
	partial = assets.compact(partial)
	if len(assets) > 0 {
		instruction += "\nKeep each existing ide8flow-asset path intact in its original image slot unless asked to remove or replace it. Do not list these paths in design notes."
	}
	reply, err := g.sendText(ctx, instruction, input, partial)
	if len(assets) > 0 {
		reply = assets.restore(reply)
	}
	return reply, err
}

func (g generator) sendText(ctx context.Context, instruction, input, partial string) (string, error) {
	messages := g.designMessages(instruction, input)
	if partial != "" {
		messages = append(messages,
			map[string]any{"role": "assistant", "content": partial},
			map[string]any{"role": "user", "content": "Continue the unfinished HTML from the exact next character, even if inside a word, CSS rule or tag. Return only the missing suffix through </html>. Do not repeat any source or add Markdown or explanations."})
	}
	request := map[string]any{
		"model":    g.model,
		"messages": messages,
	}
	stream := (g.openRouter || g.provider != "") && g.progress != nil
	if stream {
		request["stream"] = true
	}
	path := "/chat/completions"
	if g.provider == "claude" {
		path = "/messages"
		request["system"] = messages[0]["content"]
		request["messages"] = messages[1:]
		request["max_tokens"] = 8192
		if g.maxCompletionTokens > 0 {
			request["max_tokens"] = g.maxCompletionTokens
		}
	} else if g.maxCompletionTokens > 0 && (g.provider == "" || g.provider == "openai") {
		request["max_completion_tokens"] = g.maxCompletionTokens
	} else if g.maxCompletionTokens > 0 {
		request["max_tokens"] = g.maxCompletionTokens
	} else if g.openRouter {
		request["reasoning"] = map[string]bool{"enabled": true, "exclude": true}
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpoint+path, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if stream {
		req.Header.Set("Accept", "text/event-stream")
	}
	if g.openRouter {
		req.Header.Set("X-OpenRouter-Title", "ide8flow")
	}
	g.authorize(req)
	provider := g.providerName()
	label := "Requesting a design"
	if partial != "" {
		label = "Requesting the rest of the page"
	}
	g.report("request", label, "Using "+g.model+" through "+provider+".")
	res, err := g.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", g.designRequestError(res)
	}
	if stream && strings.HasPrefix(strings.ToLower(res.Header.Get("Content-Type")), "text/event-stream") {
		return g.readDesignStream(res.Body)
	}
	g.report("drafting", "Reading the model response", "Receiving the screen structure and design code.")
	if g.provider == "claude" {
		return readClaudeMessage(res.Body)
	}
	var result struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string
			}
		}
	}
	decoder := json.NewDecoder(res.Body)
	if err := decoder.Decode(&result); err != nil {
		return "", err
	}
	if len(result.Choices) == 0 {
		return "", errIncompleteDesign
	}
	choice := result.Choices[0]
	switch choice.FinishReason {
	case "length":
		return choice.Message.Content, errIncompleteDesign
	case "error", "content_filter":
		return "", errors.New("the model ended its response with an error")
	}
	return choice.Message.Content, nil
}

func has(text string, terms ...string) bool {
	for _, term := range terms {
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}

func starterDesign(input brief) (design, error) {
	prompt := strings.ToLower(input.Prompt)
	if input.Current != nil {
		result := *input.Current
		if strings.HasPrefix(prompt, "headline:") {
			result.Title = strings.TrimSpace(input.Prompt[len("headline:"):])
			if validDesign(result) {
				return result, nil
			}
		}
		if applyStyle(&result, prompt, true) && validDesign(result) {
			return result, nil
		}
		return design{}, errors.New("Starter mode supports color, light and dark themes, type, and layout. Try “Make it dark” or “Headline: Your new headline”.")
	}

	result := design{
		Layout: targetLayout(input.Surface, prompt), Image: "none", Font: "sans",
		Brand: strings.TrimSpace(input.Name), Title: strings.TrimSpace(input.Name), Items: []string{},
		Accent: "#5353C7", Paper: "#F8F8FC", Ink: "#232433",
	}
	if names := quotedName.FindStringSubmatch(input.Prompt); len(names) > 0 {
		name := strings.TrimSpace(names[1] + names[2])
		if name != "" {
			result.Brand, result.Title = name, name
		}
	}
	switch result.Layout {
	case "dashboard":
		result.Title, result.Heading = "Overview", "Metrics"
	case "form":
		switch {
		case has(prompt, "sign in", "log in", "login"):
			result.Title, result.Action, result.Items = "Sign in", "Sign in", []string{"Email", "Password"}
		case has(prompt, "sign up", "register", "onboarding"):
			result.Title, result.Action = "Create account", "Continue"
			if has(prompt, "email") {
				result.Items = append(result.Items, "Email")
			}
			if has(prompt, "password") {
				result.Items = append(result.Items, "Password")
			}
		}
	case "editorial":
		result.Font = "serif"
	}
	if ref := input.reference; ref != nil {
		d := ref.Design
		result.Accent, result.Ink, result.Paper, result.Font = d.Accent, d.Ink, d.Paper, d.Font
	}
	for _, line := range strings.Split(strings.ReplaceAll(input.Prompt, ";", "\n"), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "title", "headline":
			result.Title = value
		case "description":
			result.Description = value
		case "action":
			result.Action = value
		case "fields", "items", "metrics":
			result.Items = []string{}
			for _, field := range strings.Split(value, ",") {
				name := strings.TrimSpace(field)
				if name != "" {
					result.Items = append(result.Items, name)
				}
			}
		}
	}
	applyStyle(&result, prompt, false)
	return result, nil
}

func targetLayout(surface, prompt string) string {
	switch surface {
	case "component":
		if has(prompt, "form", "inputs", "fields") {
			return "form"
		}
		return "component"
	case "app":
		switch {
		case has(prompt, "dashboard", "analytics", "metrics"):
			return "dashboard"
		case has(prompt, "sign in", "log in", "login", "sign up", "register", "onboarding", "settings form"):
			return "form"
		default:
			return "app"
		}
	case "website":
		switch {
		case isMerchBrief(prompt) || has(prompt, "storefront", "commerce", "shop"):
			return "storefront"
		case has(prompt, "portfolio"):
			return "portfolio"
		case has(prompt, "editorial", "journal", "magazine"):
			return "editorial"
		default:
			return "landing"
		}
	default:
		if has(prompt, "app", "dashboard", "analytics", "login", "sign in") {
			return targetLayout("app", prompt)
		}
		return targetLayout("website", prompt)
	}
}

func applyStyle(result *design, prompt string, changeLayout bool) bool {
	switch {
	case has(prompt, "dark", "night"):
		result.Paper, result.Ink = "#1C2027", "#F2EFE7"
	case has(prompt, "light", "cream"):
		result.Paper, result.Ink = "#F7F2E7", "#262724"
	}
	switch {
	case has(prompt, "blue", "navy"):
		result.Accent = "#9ABFF4"
	case has(prompt, "orange", "warm", "terracotta"):
		result.Accent = "#EDAF89"
	case has(prompt, "green", "lime", "sage"):
		result.Accent = "#D6E894"
	case has(prompt, "purple", "lavender"):
		result.Accent = "#C5B4F8"
	}
	if color := colorInPrompt.FindString(prompt); color != "" {
		result.Accent = strings.ToUpper(color)
	}
	switch {
	case has(prompt, "sans"):
		result.Font = "sans"
	case has(prompt, "serif", "editorial"):
		result.Font = "serif"
	case has(prompt, "mono"):
		result.Font = "mono"
	}
	if has(prompt, "minimal", "no image", "remove image") {
		result.Image = "none"
	}
	if changeLayout {
		switch {
		case has(prompt, "dashboard"):
			result.Layout = "dashboard"
		case has(prompt, "storefront"):
			result.Layout = "storefront"
		case has(prompt, "portfolio"):
			result.Layout = "portfolio"
		case has(prompt, "landing"):
			result.Layout = "landing"
		}
	}
	return has(prompt, "dark", "night", "light", "cream", "blue", "navy", "orange", "warm", "terracotta",
		"green", "lime", "sage", "purple", "lavender", "sans", "serif", "editorial", "mono", "minimal",
		"no image", "remove image", "dashboard", "storefront", "portfolio", "landing") || colorInPrompt.MatchString(prompt)
}
