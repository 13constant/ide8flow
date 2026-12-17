package backend

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPlanRoutesSkillsByTask(t *testing.T) {
	if len(skillCatalog) != 49 {
		t.Fatalf("Loaded %d skills", len(skillCatalog))
	}
	if slices.Contains(matchesSkills("a platform for accounting"), "forms-and-checkout") {
		t.Fatal("Matched a partial word")
	}
	brief := flowBrief{Surface: "website", Prompt: "Ticketing platform with checkout. Use $typography."}
	direction, steps := readPagePlan("<think>private</think>\n# Design direction\nA compact date list.\n## Pages\n- Home | Find events | visual-direction, invalid, ../../secret\n- Seat Selection | Select seats | booking\n- Checkout | Pay | forms-and-checkout")
	if direction != "A compact date list." || len(steps) != 3 {
		t.Fatalf("Unexpected public plan: %s %+v", direction, steps)
	}
	if !slices.Equal(steps[0].Skills, []string{"visual-direction"}) {
		t.Fatal("Unexpected skill from the provider")
	}
	for i, step := range steps {
		names := brief.selectSkills(&step)
		if !slices.Contains(names, "typography") || !slices.Contains(names, "html-css") || !slices.Contains(names, "accessibility") {
			t.Fatalf("Missing requested or core skill: %v", names)
		}
		if slices.Contains(names, "forms-and-checkout") != (i == 2) || slices.Contains(names, "seat-selection") != (i == 1) {
			t.Fatalf("Unrelated page skills: %v", names)
		}
	}
	phone := flowBrief{Surface: "app", Device: "mobile", revision: true, single: true, Prompt: "Improve the inbox"}
	names := phone.selectSkills(&flowStep{Name: "Messages"})
	for _, s := range []string{"source-refinement", "mobile-app", "messaging"} {
		if !slices.Contains(names, s) {
			t.Fatalf("Missing skill %s on mobile edit", s)
		}
	}
}

func TestImportedSkillRouting(t *testing.T) {
	b := flowBrief{Surface: "website", Prompt: "Landing page, article and dashboard"}
	plan := b.selectSkills(nil)
	if !slices.Contains(plan, "shape") || !slices.Contains(plan, "enhance-prompt") || slices.ContainsFunc(plan, isPageMode) {
		t.Fatalf("unexpected planning skills %v", plan)
	}
	for _, tc := range []struct {
		step flowStep
		mode string
	}{
		{flowStep{Name: "Landing page"}, "persuade"},
		{flowStep{Name: "Documentation"}, "read"},
		{flowStep{Name: "Dashboard", Purpose: "Read an article"}, "operate"},
		{flowStep{Name: "Home", Skills: []string{"read"}}, "read"},
	} {
		names := b.selectSkills(&tc.step)
		if !slices.Contains(names, tc.mode) || !slices.Contains(names, "craft-floor") {
			t.Fatalf("missing page skills for %s: %v", tc.step.Name, names)
		}
		for _, n := range names {
			if isPageMode(n) && n != tc.mode {
				t.Fatalf("multiple page modes for %s: %v", tc.step.Name, names)
			}
		}
	}
	b.Prompt = "Use $operate"
	if names := b.selectSkills(&flowStep{Name: "Article", Skills: []string{"read"}}); !slices.Contains(names, "operate") || slices.Contains(names, "read") {
		t.Fatalf("explicit override ignored: %v", names)
	}
	b = flowBrief{Surface: "component", Prompt: "dashboard filter", single: true}
	if names := b.selectSkills(&flowStep{Name: "Dashboard filter"}); slices.ContainsFunc(names, isPageMode) || !slices.Contains(names, "component-states") {
		t.Fatalf("page layout applied to a component: %v", names)
	}
	for _, name := range []string{"enhance-prompt", "shape", "operate", "read", "persuade", "craft-floor", "consistency"} {
		summary := describeSkills([]string{name})
		body, err := b.guidance([]string{name})
		if len(summary) != 1 || !strings.HasPrefix(summary[0].Source, "https://github.com/") || err != nil || len(body) < 300 || strings.Contains(body, "{{") {
			t.Fatalf("incomplete import %s", name)
		}
	}
}

func TestSkillUpdatesPreserveProjectOverrides(t *testing.T) {
	db, err := testStore(t, filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := app{store: db}
	p := blankProject("Tickets")
	if err := db.update(func(s *snapshot) error { s.Projects[p.ID] = projectRecord{Owner: "owner", Data: p}; return nil }); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(db.path+".projects", p.ID)
	const custom = "Use aisle labels supplied by the venue."
	const old = "---\nname: design-system\ndescription: Keep page typography, color, spacing and shared interface patterns consistent.\n---\n\nDefine roles for text, surfaces, borders, feedback and primary actions. Share the same tokens and interaction patterns across pages. Reserve strong emphasis for changes in priority. Keep focus, hover, disabled and error states legible and consistent.\n"
	for name, body := range map[string]string{"AGENTS.md": "Custom instructions", ".agents/skills/seat-selection/SKILL.md": custom, ".agents/skills/design-system/SKILL.md": old} {
		if err := writeProjectArtifact(root, name, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	a.refreshProjectKits()
	a.refreshProjectKits()
	guide, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil || string(guide) != "Custom instructions" {
		t.Fatal("Overwrote custom agent instructions")
	}
	input := flowBrief{skillRoot: root}
	body, err := input.guidance([]string{"seat-selection", "design-system"})
	if err != nil || !strings.Contains(body, custom) || !strings.Contains(body, "--accent") {
		t.Fatalf("Wrong project guidance: %v %s", err, body)
	}
	files, err := filepath.Glob(filepath.Join(root, ".agents", "skills", "*", "SKILL.md"))
	if err != nil || len(files) != len(skillCatalog) {
		t.Fatal("Missing project skills")
	}
}
