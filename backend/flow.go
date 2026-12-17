package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

type flowBrief struct {
	Images      imageReferences `json:"images,omitempty"`
	Research    researchOptions `json:"research,omitempty"`
	ProjectID   string          `json:"projectId,omitempty"`
	Prompt      string          `json:"prompt"`
	Surface     string          `json:"surface"`
	Device      string          `json:"device"`
	Name        string          `json:"name,omitempty"`
	PageNames   []string        `json:"pageNames,omitempty"`
	Progressive bool            `json:"progressive,omitempty"`
	workspace   *flowWorkspace
	art         *imageRun
	skillRoot   string
	single      bool
	revision    bool
	context     string
	direction   string
}

type flowDraft struct {
	Name         string   `json:"name"`
	Screens      []screen `json:"screens"`
	Remaining    []string `json:"remaining,omitempty"`
	Warning      string   `json:"warning,omitempty"`
	Checkpointed bool     `json:"checkpointed,omitempty"`
	ReviewIDs    []string `json:"reviewIds,omitempty"`
}

type plannedScreen struct {
	Name   string `json:"name"`
	Next   int    `json:"next"`
	Design design `json:"design"`
}

type flowPlan struct {
	Name    string          `json:"name"`
	Screens []plannedScreen `json:"screens"`
}

type flowStep struct {
	Name    string   `json:"name"`
	Purpose string   `json:"purpose,omitempty"`
	Next    int      `json:"next,omitempty"`
	Skills  []string `json:"skills,omitempty"`
}

const outlineInstruction = `Before writing any page, evaluate the user's task, missing data, alternative layouts and how to check the design. Return only the resulting short public Markdown design plan. Start with '# Design direction'. State the task, visual hierarchy, shared typography, palette, navigation and one concrete check. Then write '## Pages' and one '- Page name | primary action and layout | skill-name, skill-name' line for each requested page in order. Select only applicable specialist names from the catalog per page. Specify reusable type sizes, spacing, controls and landmarks. Name any intentional exceptions. Vary main content by task while keeping repeated elements consistent. No HTML, private reasoning or preamble.`

func recoverableDesignError(err error) bool {
	var syntax *json.SyntaxError
	var field *json.UnmarshalTypeError
	return errors.Is(err, errIncompleteDesign) || errors.As(err, &syntax) || errors.As(err, &field)
}

func readPagePlan(text string) (string, []flowStep) {
	var direction []string
	var steps []flowStep
	var readingPages bool
	for _, line := range strings.Split(unwrapModelArtifact(publicCompletion(text), "markdown"), "\n") {
		line = strings.TrimSpace(line)
		heading := strings.Trim(line, "# *:")
		if strings.EqualFold(heading, "Design direction") && !readingPages {
			direction = nil
			continue
		}
		if strings.EqualFold(heading, "Pages") {
			readingPages = true
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !readingPages {
			direction = append(direction, line)
			continue
		}
		bullet := listBullet.FindStringSubmatch(line)
		if bullet == nil {
			continue
		}
		name, rest, _ := strings.Cut(bullet[1], "|")
		purpose, chosen, _ := strings.Cut(rest, "|")
		var names []string
		for _, slug := range strings.Split(chosen, ",") {
			names = append(names, strings.Trim(slug, " *$`"))
		}
		if name = strings.TrimSpace(strings.Trim(name, "* ")); name != "" {
			steps = append(steps, flowStep{Name: name, Purpose: strings.TrimSpace(purpose), Skills: skillNames(names...)})
		}
	}
	return strings.Join(direction, "\n"), steps
}

func (g generator) planPages(ctx context.Context, input *flowBrief) ([]flowStep, error) {
	input.art = g.art
	if input.workspace != nil && len(input.workspace.state.Steps) > 0 {
		g.report("outline", "Using the saved plan", "Checking the next unfinished page against the project’s design direction.")
		input.direction = input.workspace.state.Direction
		return slices.Clone(input.workspace.state.Steps), nil
	}
	names := input.PageNames
	if len(names) == 0 {
		names = namedScreens(input.Prompt)
	}
	selected := input.selectSkills(nil)
	notes, err := input.guidance(selected)
	if err != nil {
		return nil, err
	}
	g.report("outline", "Thinking through the brief", g.model+" is choosing the primary task, layout and checks before writing HTML.", selected...)
	planner := g
	if g.progress != nil {
		// Keep the streamed plan under a single activity entry. Only publish
		// the resulting public plan after it has been parsed successfully.
		planner.progress = func(stage, _, _ string, _ ...string) {
			if stage == "drafting" {
				g.report("outline", "Thinking through the brief", g.model+" is preparing the design plan and page-specific skills.")
			}
		}
	}
	instruction := studioRole + "\n" + outlineInstruction + planGuidance(input.Prompt)
	if g.art != nil {
		instruction += fmt.Sprintf(" You have an optional allowance of %d image requests across this run. If original artwork is useful, plan which pages need it, shared subjects, crop, lighting and palette. Respect requests for no imagery. Keep technical image attributes out of the plan.", g.art.remaining)
	}
	input.context += g.designEvidence()
	if input.single {
		instruction += " Plan exactly one page. For an edit, identify what should change and preserve everything else."
		names = nil
	} else if input.Surface == "component" {
		instruction += " Plan one standalone component unless multiple states or components are requested."
	}
	if input.Surface != "component" {
		instruction += " Choose one principal layout skill per page based on the visitor's task. Use operate for working tools, read for long-form content, and persuade for evaluating an offer. Apply craft-floor during implementation."
	}
	request := fmt.Sprintf("Project: %s\nSurface: %s\nViewport: %s\n\nBrief:\n%s", input.Name, input.Surface, input.Device, input.Prompt)
	request += input.context + "\n\nSkill catalog:\n" + skillCatalogText() + "\nSelected design guidance:\n" + notes
	if len(names) > 0 {
		request += "\n\nUse these exact pages in this order:\n" + strings.Join(names, "\n")
	}
	var steps []flowStep
	for attempt := 0; attempt < 2; attempt++ {
		text, err := planner.completeText(ctx, instruction, request)
		if err == nil {
			input.direction, steps = readPagePlan(text)
			if len(steps) > 0 && input.direction != "" {
				if err := g.review.check(ctx, publicCompletion(text)); err != nil {
					return nil, err
				}
				if g.memory != nil {
					g.memory.direction = input.direction
				}
				break
			}
			err = pageFailure("The model omitted the design direction or page list from its plan.")
		}
		if attempt > 0 || !recoverableDesignError(err) || ctx.Err() != nil {
			return nil, err
		}
		g.report("outline", "Revising the plan", "The first response was missing a complete plan. Requesting the design direction and page list together.")
		instruction += " Include a design direction followed by the '## Pages' heading and a bulleted list."
	}
	if input.single {
		return steps[:1], nil
	}
	if len(names) > 0 {
		planned := make(map[string]flowStep, len(steps))
		for _, step := range steps {
			planned[strings.ToLower(step.Name)] = step
		}
		steps = nil
		for _, name := range names {
			step := planned[strings.ToLower(name)]
			step.Name = name
			steps = append(steps, step)
		}
	} else if len(steps) == 1 && input.Surface != "component" && !wantsSingleScreen(input.Prompt) {
		for _, name := range requestedScreens(*input) {
			if !strings.EqualFold(steps[0].Name, name) {
				steps = append(steps, flowStep{Name: name})
			}
		}
	}
	return steps, nil
}

func pageBriefText(input flowBrief, names []string, step flowStep, style map[string]string, notes string) string {
	var request strings.Builder
	fmt.Fprintf(&request, "Project: %s\nSurface: %s\nViewport: %s\nPage: %s\nPurpose: %s\n\nBrief:\n%s\n", input.Name, input.Surface, input.Device, step.Name, step.Purpose, input.Prompt)
	fmt.Fprintf(&request, "\nShared design direction:\n%s\n", input.direction)
	if len(style) > 0 {
		fmt.Fprintf(&request, "\nShared design tokens:\n--accent: %s\n--paper: %s\n--ink: %s\n", style["accent"], style["paper"], style["ink"])
	}
	request.WriteString("\nPages and navigation references:\n")
	for i, name := range names {
		fmt.Fprintf(&request, "- #page-%d: %s\n", i+1, name)
	}
	request.WriteString("\nPage design guidance:\n" + notes + "\nReturn only this page's complete HTML and inline CSS.")
	return request.String()
}

func (g generator) modelFlow(ctx context.Context, input flowBrief) (flowPlan, []string, error) {
	steps, err := g.planPages(ctx, &input)
	if err != nil {
		return flowPlan{}, nil, err
	}
	start := 0
	g.report("direction", "Design plan", input.direction)
	for i := range steps {
		steps[i].Skills = input.selectSkills(&steps[i])
	}
	if input.workspace != nil {
		input.workspace.state.ModelAuthored = true
		if err := input.workspace.savePlan(steps, input.direction); err != nil {
			return flowPlan{}, nil, err
		}
		start = input.workspace.state.Completed
	}
	names := make([]string, len(steps))
	for i, step := range steps {
		names[i] = step.Name
	}
	g.report("plan", fmt.Sprintf("%d pages planned", len(steps)), strings.Join(names, " → "))
	plan := flowPlan{Name: input.Name}
	continuity := newFlowContinuity(input, steps)
	first := input.workspace.firstDesign()
	layout, reference := flowReference(first, input.Surface)
	var style map[string]string
	if input.workspace != nil {
		style = input.workspace.state.Style
		if first.Accent != "" {
			style = map[string]string{"accent": first.Accent, "paper": first.Paper, "ink": first.Ink}
		}
	}
	for offset, step := range steps[start:] {
		index := start + offset
		stepKey := fmt.Sprintf("screen-%d", index+1)
		title := fmt.Sprintf("Designing page %d of %d · %s", index+1, len(steps), step.Name)
		purpose := strings.TrimSpace(step.Purpose)
		if purpose == "" {
			purpose = "Building the page requested in your brief."
		}
		if style != nil {
			purpose += "\nMatching typography, colors and recurring controls to " + names[0] + "."
		}
		if layout.header != "" || layout.footer != "" {
			purpose += "\nReusing the site layout from " + names[0] + "."
		}
		notes, err := input.guidance(step.Skills)
		if err != nil {
			return plan, names[index:], err
		}
		g.report(stepKey, title, purpose, step.Skills...)
		var repair string
		writer := g
		if g.progress != nil {
			writer.progress = func(stage, _, detail string, _ ...string) {
				if stage == "repair" {
					repair = "\n" + detail
					g.report(stepKey, title, purpose+repair)
					return
				}
				g.report(stepKey, title, purpose+repair+"\n"+detail)
			}
		}
		d, err := writer.writePageSource(ctx, pageRequest{
			input: pageBriefText(input, names, step, style, notes) + g.designEvidence() + reference + layout.guidance(index) + continuity.forPage(index), surface: input.Surface,
			project: input.Name, title: step.Name, workspace: input.workspace,
		})
		if err != nil {
			return plan, names[index:], fmt.Errorf("%s could not be completed. %w", step.Name, err)
		}
		if index > 0 && input.Surface == "website" {
			d = layout.apply(d, index)
		}
		d.SourceHTML, err = g.resolveArtwork(ctx, d.SourceHTML)
		if err != nil {
			return plan, names[index:], err
		}
		if index == 0 {
			layout, reference = flowReference(d, input.Surface)
		}
		if style == nil {
			style = map[string]string{"accent": d.Accent, "paper": d.Paper, "ink": d.Ink}
		}
		if input.workspace != nil {
			page := newFlowScreen(input, step.Name, d)
			if err := input.workspace.savePage(index, page, style); err != nil {
				return plan, names[index:], fmt.Errorf("saving %s: %w", step.Name, err)
			}
		}
		continuity.observe(index, d)
		if input.workspace == nil {
			plan.Screens = append(plan.Screens, plannedScreen{Name: step.Name, Next: step.Next, Design: d})
		}
		g.report(stepKey, step.Name, purpose+repair+"\n\nValidated the standalone HTML document and its CSS.")
	}
	return plan, nil, nil
}

func newFlowScreen(input flowBrief, name string, d design) screen {
	width, height := 1440, 1024
	switch input.Device {
	case "mobile":
		width, height = 390, 844
	case "tablet":
		width, height = 768, 1024
	default:
		if input.Surface == "component" {
			width, height = 640, 400
		}
	}
	return screen{ID: token(), Name: name, Width: width, Height: height, Surface: input.Surface, Design: d}
}

func flowDestination(next, index, count int) int {
	if next < 1 || next > count || next == index+1 {
		return index + 1
	}
	return next - 1
}

func normalizeFlowDesign(d *design, input flowBrief, name string) {
	d.Image = "none"
	if strings.TrimSpace(d.Brand) == "" {
		d.Brand = input.Name
	}
	if strings.TrimSpace(d.Title) == "" {
		d.Title = name
	}
	if !slices.Contains([]string{"editorial", "landing", "dashboard", "storefront", "portfolio", "app", "form", "component"}, d.Layout) {
		d.Layout = targetLayout(input.Surface, strings.ToLower(name))
	}
	if !slices.Contains([]string{"serif", "sans", "mono"}, d.Font) {
		d.Font = "sans"
	}
	if !hexColor.MatchString(d.Accent) {
		d.Accent = "#5353C7"
	}
	if !hexColor.MatchString(d.Paper) {
		d.Paper = "#F8F8FC"
	}
	if !hexColor.MatchString(d.Ink) {
		d.Ink = "#232433"
	}
	blank := func(s string) bool { return strings.TrimSpace(s) == "" }
	d.Items = slices.DeleteFunc(d.Items, blank)
	if d.Items == nil {
		d.Items = []string{}
	}
	used := map[string]bool{"intro": true, "content": true, "header": true, "footer": true}
	for i := range d.Blocks {
		b := &d.Blocks[i]
		if used[b.ID] || !blockID.MatchString(b.ID) {
			b.ID = token()
		}
		used[b.ID] = true
		if blank(b.Title) {
			b.Title = name
		}
		b.Items = slices.DeleteFunc(b.Items, blank)
	}
	if len(d.Order) > 0 || len(d.Blocks) > 0 {
		allowed := map[string]bool{"intro": true, "content": true}
		for _, b := range d.Blocks {
			allowed[b.ID] = true
		}
		order := make([]string, 0, len(allowed))
		for _, id := range d.Order {
			if allowed[id] {
				order = append(order, id)
				delete(allowed, id)
			}
		}
		for _, b := range d.Blocks {
			if allowed[b.ID] {
				order = append(order, b.ID)
			}
		}
		d.Order = order
	}
	if len(d.Order) == 0 {
		d.Order = nil
	}
}

func (g generator) flow(ctx context.Context, input flowBrief) (flowDraft, error) {
	var plan flowPlan
	var remaining []string
	var warning string
	if g.enabled() {
		var err error
		plan, remaining, err = g.modelFlow(ctx, input)
		if err != nil {
			if len(remaining) == 0 || (len(plan.Screens) == 0 && (input.workspace == nil || input.workspace.state.Completed == 0)) || ctx.Err() != nil {
				return flowDraft{}, err
			}
			var issue apiError
			if errors.As(err, &issue) {
				return flowDraft{}, issue
			}
			log.Printf("Partial flow: %v", err)
			warning = "The design provider stopped while building " + remaining[0] + "."
			if recoverableDesignError(err) {
				warning = err.Error()
			}
			if g.openRouter {
				warning = routerFailure(err, warning)
			}
		}
	} else {
		if input.workspace != nil && input.workspace.state.ModelAuthored {
			return flowDraft{}, apiError{http.StatusConflict, "Reconnect an AI model to resume this HTML and CSS flow."}
		}
		g.report("drafting", "Building the flow", "Choosing local layouts and connecting the screens requested in the brief.")
		if input.workspace != nil && len(input.workspace.state.Steps) > 0 {
			input.PageNames = nil
			for _, step := range input.workspace.state.Steps {
				input.PageNames = append(input.PageNames, step.Name)
			}
		}
		plan = localFlow(input)
		if input.workspace != nil {
			steps := make([]flowStep, len(plan.Screens))
			for i, page := range plan.Screens {
				steps[i] = flowStep{Name: page.Name, Next: page.Next}
			}
			if err := input.workspace.savePlan(steps, "Local component layouts and shared styling from the brief."); err != nil {
				return flowDraft{}, err
			}
			for index := input.workspace.state.Completed; index < len(input.workspace.state.Steps); index++ {
				step := input.workspace.state.Steps[index]
				if err := input.workspace.savePage(index, newFlowScreen(input, step.Name, plan.Screens[index].Design), nil); err != nil {
					return flowDraft{}, err
				}
			}
		}
		for i, page := range plan.Screens {
			g.report(fmt.Sprintf("screen-%d", i+1), page.Name, describeDesign(page.Design, ""))
		}
	}
	if input.workspace != nil {
		return flowDraft{Name: input.Name, Checkpointed: true, Remaining: remaining, Warning: warning}, nil
	}

	g.report("checking", "Checking screens and links", "Validating each layout, its HTML/CSS, and its prototype destinations.")
	draft := flowDraft{Name: plan.Name, Screens: make([]screen, len(plan.Screens)), Remaining: remaining, Warning: warning}
	for i, item := range plan.Screens {
		draft.Screens[i] = newFlowScreen(input, item.Name, item.Design)
	}
	var sourceRoutes []string
	for _, page := range draft.Screens {
		sourceRoutes = append(sourceRoutes, page.ID)
	}
	var routes []string
	for i, item := range plan.Screens {
		if draft.Screens[i].Design.SourceHTML != "" {
			draft.Screens[i].Design.SourceRoutes = sourceRoutes
		}
		next := flowDestination(item.Next, i, len(plan.Screens))
		if next < len(plan.Screens) {
			current, destination := &draft.Screens[i], draft.Screens[next]
			current.Link = destination.ID
			routes = append(routes, current.Name+" → "+destination.Name)
			if strings.TrimSpace(current.Design.Action) == "" {
				current.Design.Action = destination.Name
			}
		}
	}
	if len(routes) > 0 && g.enabled() {
		g.report("prototype", "Connected page actions", strings.Join(routes, "\n"))
	}
	return draft, nil
}

func localFlow(input flowBrief) flowPlan {
	projectName := strings.TrimSpace(input.Name)
	if projectName == "" {
		projectName = map[string]string{"app": "Untitled app", "website": "Untitled website", "component": "Untitled components"}[input.Surface]
		if names := quotedName.FindStringSubmatch(input.Prompt); len(names) > 0 {
			projectName = strings.TrimSpace(names[1] + names[2])
		}
	}
	names := requestedScreens(input)
	plan := flowPlan{Name: projectName}
	for index, name := range names {
		stylePrompt := input.Prompt
		if len(names) > 1 {
			lines := []string{name}
			layout := targetLayout(input.Surface, strings.ToLower(name))
			for _, line := range strings.Split(input.Prompt, "\n") {
				key, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(line)), ":")
				if key == "theme" || (key == "fields" && layout == "form") || (key == "metrics" && layout == "dashboard") {
					lines = append(lines, line)
				}
			}
			stylePrompt = strings.Join(lines, "\n")
		}
		d, _ := starterDesign(brief{Prompt: stylePrompt, Device: input.Device, Surface: input.Surface, Name: projectName})
		if len(names) > 1 {
			applyStyle(&d, strings.ToLower(input.Prompt), false)
			switch strings.ToLower(name) {
			case "contact", "contact us":
				d.Layout, d.Items = "form", []string{"Name", "Email", "Message"}
				d.Heading = ""
			case "cart", "shopping cart":
				d.Description = "Your cart is empty."
			case "checkout":
				d.Layout, d.Items = "form", []string{"Email", "Shipping address"}
			case "settings":
				d.Layout, d.Items = "form", []string{"Display name", "Email"}
			case "tasks":
				d.Heading = "Tasks"
				d.Description = "No tasks yet."
			}
		}
		if d.Title == "" || len(names) > 1 || d.Title == projectName {
			d.Title = name
		}
		next := 0
		if index+1 < len(names) {
			next = index + 2
			if d.Action == "" {
				d.Action = names[index+1]
			}
		}
		plan.Screens = append(plan.Screens, plannedScreen{Name: name, Next: next, Design: d})
	}
	return plan
}

var pageListHeader = regexp.MustCompile(`(?i)\b(?:pages|screens)\s*:\s*(.*)$`)
var naturalPageList = regexp.MustCompile(`(?i)\b(?:with|including|include|has|needs?)\s+([^.!?:\n]+?)\s+(?:pages|screens)\b`)
var listSeparator = regexp.MustCompile(`(?i)\s*(?:,\s*(?:and\s+)?|->|→|\s+and\s+)\s*`)
var listBullet = regexp.MustCompile(`^\s*(?:[-*•]|\d+[.)])\s+(.+)$`)
var singlePageRequest = regexp.MustCompile(`(?i)\b(?:one|single|1)[ -](?:screen|page)\b`)
var commonWebPages = regexp.MustCompile(`(?i)\b(home(?:page)?|about(?: us)?|services|pricing|contact(?: us)?|faq|blog|portfolio|team|careers|features|testimonials|gallery|events|resources)\b`)

func namedScreens(prompt string) []string {
	var names []string
	readingList := false
	for _, line := range strings.Split(prompt, "\n") {
		match := pageListHeader.FindStringSubmatch(line)
		if match == nil {
			if readingList {
				if bullet := listBullet.FindStringSubmatch(line); bullet != nil {
					names = append(names, strings.TrimSpace(bullet[1]))
					continue
				}
			}
			readingList = false
			continue
		}
		readingList = true
		for _, value := range strings.Split(strings.NewReplacer("->", ",", "→", ",").Replace(match[1]), ",") {
			if name := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(value), "and ")); name != "" {
				names = append(names, name)
			}
		}
	}
	if len(names) == 0 {
		if match := naturalPageList.FindStringSubmatch(prompt); match != nil {
			if parsed := listSeparator.Split(strings.TrimSpace(match[1]), -1); len(parsed) > 1 {
				names = parsed
			}
		}
	}
	return names
}

func wantsSingleScreen(prompt string) bool {
	return singlePageRequest.MatchString(prompt) && !has(strings.ToLower(prompt), "not just", "multiple pages", "multiple screens", "multi-page", "multi-screen")
}

func requestedScreens(input flowBrief) []string {
	if len(input.PageNames) > 0 {
		return input.PageNames
	}
	if names := namedScreens(input.Prompt); len(names) > 0 {
		return names
	}
	prompt := strings.ToLower(input.Prompt)
	if wantsSingleScreen(prompt) || input.Surface == "component" {
		layout := targetLayout(input.Surface, prompt)
		return []string{map[string]string{"landing": "Landing page", "editorial": "Editorial page", "portfolio": "Portfolio",
			"storefront": "Storefront", "dashboard": "Dashboard", "form": "Form", "app": "App screen", "component": "Component"}[layout]}
	}
	if input.Surface == "website" {
		var names []string
		for _, word := range commonWebPages.FindAllString(prompt, -1) {
			name := strings.ToUpper(word[:1]) + word[1:]
			if word == "homepage" {
				name = "Home"
			}
			if word == "faq" {
				name = "FAQ"
			}
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		if len(names) > 1 {
			return names
		}
	}
	switch {
	case has(prompt, "booking", "reservation"):
		return []string{"Browse", "Booking details", "Confirmation"}
	case input.Surface == "app" && has(prompt, "dashboard") && has(prompt, "sign in", "login"):
		return []string{"Sign in", "Dashboard"}
	case input.Surface == "app" && has(prompt, "onboarding"):
		return []string{"Create account", "Onboarding", "Home"}
	case isMerchBrief(prompt) && !has(prompt, "checkout", "payment", "order confirmation"):
		return []string{"Home", "Collection", "Product detail"}
	case has(prompt, "checkout", "storefront", "commerce", "shop"):
		return []string{"Catalog", "Product details", "Cart", "Checkout", "Order confirmation"}
	case has(prompt, "planner", "task", "assignment"):
		return []string{"Overview", "Tasks", "Task details", "Calendar"}
	case has(prompt, "portfolio"):
		return []string{"Work", "Project details", "Contact"}
	case has(prompt, "journal", "editorial", "magazine"):
		return []string{"Latest articles", "Article", "Archive"}
	case input.Surface == "website":
		return []string{"Home", "About", "Contact"}
	default:
		return []string{"Overview", "Details", "Settings"}
	}
}

func (a *app) generateFlow(w http.ResponseWriter, r *http.Request) {
	owner, sid := a.owner(r)
	if owner == "" {
		fail(w, apiError{http.StatusUnauthorized, "Open Studio to start a session."})
		return
	}
	var input flowBrief
	if !decodeJSON(w, r.Body, &input) {
		return
	}
	if strings.TrimSpace(input.Prompt) == "" || input.Surface == "" || !validSurface(input.Surface) ||
		(input.Device != "desktop" && input.Device != "mobile" && input.Device != "tablet") {
		fail(w, apiError{http.StatusBadRequest, "Enter a brief and choose an output type and frame size."})
		return
	}
	for _, name := range input.PageNames {
		if strings.TrimSpace(name) == "" {
			fail(w, apiError{http.StatusBadRequest, "Each page needs a name."})
			return
		}
	}
	name, ok := a.generationProject(w, owner, input.ProjectID)
	if !ok {
		return
	}
	projectID := input.ProjectID
	input.Name, input.ProjectID = name, ""
	g, status := a.designService(sid)
	if status.Reconnect {
		fail(w, apiError{http.StatusConflict, "Reconnect OpenRouter in AI settings to continue."})
		return
	}
	stream := startGeneration(w, r, &g, fmt.Sprintf("Preparing the %s flow for %s.", input.Device, name))
	if input.Progressive {
		if !a.lockProjectGeneration(projectID) {
			stream.fail(apiError{http.StatusConflict, "A generation is already running for this project."})
			return
		}
		defer a.unlockProjectGeneration(projectID)
	}
	if !a.acquireDesign(r, &g, stream, owner, projectID) {
		return
	}
	defer a.releaseDesign()
	if !g.useReferences(input.Images, stream) {
		return
	}
	if input.Progressive {
		g.report("skills", "Reviewing the brief", fmt.Sprintf("Matching the task and viewport against %d built-in skills.", len(skillCatalog)))
		workspace, err := a.prepareFlowWorkspace(owner, projectID, input, func(page generationCheckpoint) {
			if stream.flusher != nil {
				stream.emit(generationEvent{Type: "checkpoint", Result: page})
			}
		})
		if err != nil {
			log.Printf("Prepare project generation: %v", err)
			stream.fail(apiError{http.StatusInternalServerError, "ide8flow could not prepare this project's files."})
			return
		}
		g.report("workspace", "Prepared the project folder", "Checked AGENTS.md and the project’s skill library.")
		input.workspace, input.skillRoot = workspace, workspace.root
	}
	if !a.beginDesign(r.Context(), &g, stream, owner, projectID, input.Prompt+"\n"+strings.Join(input.PageNames, "\n"), input.Surface, input.Device, input.Research, nil, nil, input.workspace != nil && len(input.workspace.state.Steps) > 0) {
		return
	}
	if input.workspace != nil {
		input.workspace.ctx = r.Context()
		input.workspace.review = g.review
	}
	draft, err := g.flow(r.Context(), input)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		log.Printf("Flow generation: %v", err)
		message := "ide8flow could not finish the flow. Your brief is ready to retry."
		var statusErr apiError
		if errors.As(err, &statusErr) {
			stream.fail(statusErr)
			return
		}
		if recoverableDesignError(err) {
			message = err.Error()
		}
		if g.openRouter {
			message = routerFailure(err, message)
		}
		if input.workspace != nil && len(input.workspace.state.Steps) > 0 {
			if input.workspace.state.PendingHTML != "" {
				message += " ide8flow saved the unfinished HTML. Choose Resume flow to continue."
			} else {
				message += " Choose Resume flow to retry this page with your saved plan."
			}
		}
		stream.fail(apiError{http.StatusBadGateway, message})
		return
	}
	draft.ReviewIDs = g.checkConsistency(input, draft)
	if input.workspace != nil && input.workspace.state.Completed > 0 {
		g.saveDirection(input.workspace.state.Direction, input.workspace.firstDesign())
	} else if len(draft.Screens) > 0 {
		for _, page := range draft.Screens {
			if err := g.review.check(r.Context(), designWords(page.Design)); err != nil {
				stream.policyError(err)
				return
			}
		}
		g.saveDirection("", draft.Screens[0].Design)
	}
	stream.result(draft)
}
