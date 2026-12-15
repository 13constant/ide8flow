---
name: responsive-layout
description: Adapt grids, navigation and content for narrow, wide or zoomed viewports.
metadata:
  triggers: responsive, layout, viewport, tablet, desktop
---

- Identify the element that first stops fitting. Collapse rails before the task column becomes cramped.
- Use minmax(0, 1fr) for flexible grid tracks. Set min-inline-size on shrinking children and wrap long names. Give wide tables their own scrolling region.
- Check a narrow phone, the requested frame and a zoomed view. Preserve DOM order when columns stack and let content grow beyond the viewport.
