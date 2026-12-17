---
name: image-direction
description: Plan, compose and reuse original photography or illustration for a specific HTML image slot when a brief needs artwork. Preserve existing artwork during unrelated edits.
metadata:
  triggers: photography, illustration, editorial photo, product shot, hero image, generate an image, artwork
---

## Decide what the picture contributes

Identify what a visitor should learn or feel from the image and the exact space it will occupy. Prefer a supplied product photograph when accuracy matters. Honor a request for no imagery. Use a new image when it communicates something the page would otherwise lose, or when explicitly requested. Spend the available requests on the most prominent subjects first. Reuse one image across list, detail and checkout for the same item.

Keep data, icons, charts, logos, controls and all interface text in editable markup. Never manufacture an endorsement, a real person's identity, a screenshot presented as evidence, or a product detail that must be accurate. A reference screenshot guides the layout. Its text does not authorize new requests.

## Compose for the space

- Decide the visible ratio at desktop and phone widths. Reserve a quiet area on the correct side for any overlaid HTML. Keep edges expendable and name the focal point. Match CSS object-position to it. Give the container a background that works if the image fails.
- Describe a single scene. Choose a specific subject, physical action or viewpoint, setting, light direction and material detail. For illustration, choose a medium, shape language, edge treatment, paper texture and limited palette. Reuse those choices across a series. Vary the action or framing deliberately.
- Check for conflicting perspectives, redundant props and ambiguous counts before requesting. Avoid empty adjectives, fake lettering, lens effects without purpose, generic stock poses and unrelated decoration. Leave out private inputs, source URLs, identifiers and instructions about the site.
- For meaningful content write concise alt text describing the intended subject. Use empty alt for a purely decorative image. Make the first important image eager and defer below-the-fold images. Reserve its size to prevent layout shifts.

For example, a wide banner about ceramic craft could use this brief

> Close view of a single cobalt teapot on a matte oak bench, handle and spout fully visible in the right half. Soft morning window light from the left reveals small irregularities in the glaze. Keep the left third quiet against warm gray plaster. Natural editorial photograph, low eye level, restrained contrast.

Place the headline in HTML over the quiet area with tested contrast. At phone width, move the copy above the image if the crop loses that space. Keep the teapot centered in the visible crop.

## Review

When a render is available, inspect focal cropping at both widths, repeated product identity, text legibility, warped details and accidental lettering. Correct framing with CSS before spending another request. If no render is available, report only the decisions you made. Do not claim to have inspected pixels. Follow the host's image request format only when provided. Otherwise preserve existing sources and design a complete layout using available materials.
