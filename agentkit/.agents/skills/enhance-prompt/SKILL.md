---
name: enhance-prompt
description: Use Google Stitch prompt assessment to give short design briefs specific structure and visual language.
license: Apache-2.0
metadata:
  triggers: enhance prompt, vague brief
  source: https://github.com/google-labs-code/stitch-skills/blob/953d8f86cb1d19517afc93350e376b56778ee73e/plugins/stitch-utilities/skills/enhance-prompt/SKILL.md
  changes: Selected passages adapted for the ide8flow HTML workflow. License in ../../licenses/stitch-skills.txt.
---

Resolve the applicable gaps during planning. Keep explicit requirements intact and use the requested plan format.

### Step 1: Assess the Input

Evaluate what's missing from the user's prompt:

| Element | Check for | If missing... |
|---------|-----------|---------------|
| **Platform** | "web", "mobile", "desktop" | Infer from the brief and target viewport |
| **Page type** | "landing page", "dashboard", "form" | Infer from description |
| **Structure** | Numbered sections/components | Create logical page structure |
| **Visual style** | Adjectives, mood, vibe | Add appropriate descriptors |
| **Colors** | Specific values or roles | Add design system or suggest |
| **Components** | UI-specific terms | Translate to proper keywords |

#### A. Add UI/UX Keywords

Replace vague terms with specific component names:

| Vague | Enhanced |
|-------|----------|
| "menu at the top" | "navigation bar with logo and menu items" |
| "button" | "primary call-to-action button" |
| "list of items" | "card grid layout" or "vertical list with thumbnails" |
| "form" | "form with labeled input fields and submit button" |
| "picture area" | "hero section with full-width image" |

## Tips for Best Results

1. **Be specific early** — Vague inputs need more enhancement
2. **Match the user's intent** — Don't over-design if they want simple
3. **Keep it structured** — Numbered sections help the planner understand hierarchy
4. **Include the design system** — Consistency is key for multi-page projects
5. **One change at a time for edits** — Don't bundle unrelated changes
