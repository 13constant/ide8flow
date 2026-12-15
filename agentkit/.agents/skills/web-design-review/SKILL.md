---
name: web-design-review
description: Check a proposed ide8flow revision against the saved page, adjacent screens and the exported route map.
metadata:
  triggers: audit, redesign, review site, critique, usability, polish, improve design
---

- Record the screen name and the change the owner requested. Compare the original with the proposed HTML. Check that untouched navigation, labels, landmarks and page targets survived.
- Follow the main journey from the first screen to its destination in Preview. Inspect the same journey from index.html in the exported ZIP. Flag a route that works in only one place.
- Inspect the narrowest target viewport for clipped controls and the widest for unintended gaps. Check the focus order with the keyboard. When a browser is unavailable, identify the checks that still need to run.
- Report each defect with the screen, the affected control and the smallest edit that would resolve it. Preserve unrelated work.
