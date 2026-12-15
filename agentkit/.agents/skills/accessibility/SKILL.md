---
name: accessibility
description: Check keyboard use, reading order, control names, focus and nonvisual feedback.
metadata:
  triggers: accessibility, accessible, keyboard, contrast, wcag
---

- Use landmarks, one clear page heading and a skip link for long repeated navigation. Match DOM order to task order.
- Use anchors for destinations and native controls for actions. Bind visible labels by for and id. Include the affected item in repeated action names.
- Check keyboard traversal against sticky elements. Keep a visible :focus-visible outline. Pair status color with words and associate field errors using aria-describedby.
