---
name: localization
description: Support translated interfaces, long labels, mixed scripts and right-to-left reading.
metadata:
  triggers: localization, internationalization, language, translation, multilingual, rtl, arabic, hindi, bilingual
---

- Set document language and direction from the brief. Prefer logical spacing and alignment properties. Mirror directional navigation while preserving the meaning of symbols and data.
- Give translated controls room to wrap. Isolate mixed-direction identifiers with dir="auto" where appropriate and preserve names verbatim.
- Keep a consistent locale for dates, units and money. Leave ambiguous currency or time zones explicit.
