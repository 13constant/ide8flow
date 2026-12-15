---
name: craft-floor
description: Apply Impeccable checks for legibility, spacing, state coverage and usability to generated HTML and CSS.
license: Apache-2.0
metadata:
  triggers: polish, visual review
  source: https://github.com/pbakaus/impeccable/blob/f62fb69834780a3794a15656a1121ed51e915c05/skill/reference/craft-floor.md
  changes: Selected passages adapted for the ide8flow HTML workflow. License in ../../licenses/impeccable.txt.
---

Check the implementation against the relevant criteria below. Do not claim browser measurements without a rendered check.

- **Contrast:** body/placeholder ≥4.5:1, large text ≥3:1. On colored surfaces, tint secondary text from that hue or foreground; never gray.
- **Depth:** shadows carry an offset and soft blur; zero-offset colored halos are decoration.
- **Spacing:** tight groups, generous separation, more space above a heading than below it. Check computed values.
- **Type:** body measure 65-75ch, display max 6rem, tracking floor -0.04em, balanced headings, clear scale/weight steps. Test real copy at every breakpoint and fix overflow.
- **States:** hover, disabled, loading, error, empty, plus real content, working controls, responsive layout, keyboard focus.
- **Browser surfaces:** theme text selection, caret, scrollbars, focus rings, underline offset, and tabular numerals from the palette instead of shipping browser defaults.
- **Copy:** the product's own language; controls name their action; errors name problem and recovery. Keep supplied facts and avoid unsupported claims.
- **Coverage:** every brief requirement present and findable within seconds.
