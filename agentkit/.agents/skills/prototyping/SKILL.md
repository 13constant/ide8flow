---
name: prototyping
description: Wire a multi-screen ide8flow prototype to its numbered routes without changing established links.
metadata:
  triggers: prototype, navigation, next step, links
---

- Map destinations to the supplied page list using one-based #page-N anchors. Reserve data-ide8flow-action="primary" for the anchor that follows Studio’s configured next page.
- Keep local section IDs distinct from page routes. Preserve established anchor IDs and alternate paths during edits.
- Trace a forward action and a return path from each destination. Make the last page useful without chaining it to an unrelated step.
