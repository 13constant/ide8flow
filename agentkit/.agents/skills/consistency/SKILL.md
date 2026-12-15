---
name: consistency
description: Use before planning, adding, editing or reviewing related screens and component states to preserve their shared visual system and navigation.
license: Apache-2.0
metadata:
  triggers: consistency, consistent, shared navigation, design drift, same style, match existing, shared layout
  source: https://github.com/google-labs-code/stitch-skills/blob/953d8f86cb1d19517afc93350e376b56778ee73e/plugins/stitch-utilities/skills/design-md/SKILL.md
  changes: Adapted the design-md categories for reuse and review of HTML and CSS across related screens. License in ../../licenses/stitch-skills.txt.
---

## Before writing a page

Find the approved design system, the first saved page of this flow or the selected reference for an addition. Inspect its actual CSS and repeated markup. On resume, return to the same reference. Never let successive copies of a page become the new standard.

For a new flow, decide what stays fixed before designing the first destination. Define semantic CSS properties for surfaces, text, actions, borders and focus. Establish type sizes, line heights, spacing, corner radii, control heights and breakpoints. Put shared rules in a separate `<style data-ide8flow-system>` when practical. Keep the document complete and usable on its own.

## While composing the next screen

- Reuse the reference values, selectors, icon style and component markup for the same roles. Keep button priority, field labels, keyboard focus, disabled and error states predictable.
- Preserve the brand mark and wordmark, navigation labels, destination IDs, order, alignment and hit areas. For sites, keep the same header and footer. For apps, reuse the appropriate sidebar, top bar or tab bar. Update the active destination and local page title.
- Design the main content for its actual task. A list and a detail page may need different layouts. Preserve intentional exceptions such as onboarding without navigation, checkout with a reduced menu, translated labels and explicit theme changes. At mobile widths adapt layout while keeping the same navigation priorities.
- Scope new local rules to the page content. For a targeted edit, change only the requested selection. Keep instructions, reports and unrelated content out of generated HTML.

## Before saving and after the flow

Compare each repeated control with its reference in the same state and at a matching width. Check the header, sidebar and footer first. Then check color roles, type, spacing, borders and responsive behavior. Correct accidental differences in the proposed page before saving. For existing screens outside the requested scope, report the page and differing property for review. Include pages saved before an interruption.

Use [USWDS design tokens](https://designsystem.digital.gov/design-tokens/) for guidance on reusable style values and W3C guidance on [consistent navigation](https://www.w3.org/WAI/WCAG22/Understanding/consistent-navigation.html) and [consistent identification](https://www.w3.org/WAI/WCAG22/Understanding/consistent-identification.html).
