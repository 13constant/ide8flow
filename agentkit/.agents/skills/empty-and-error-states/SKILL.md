---
name: empty-and-error-states
description: Handle first use, unavailable data, no matches, interruptions and retries.
metadata:
  triggers: empty state, no results, errors, offline, retry, loading, unavailable, empty states, error state
---

- Separate first use, no matches, missing permission and a failed request. Keep surrounding navigation, filters and user input intact.
- Offer the recovery suited to that state, such as changing a filter or returning to the collection. Use neutral wording when the cause is unknown.
- Reserve enough room for loading content without simulating progress or fabricated data. Avoid presenting mutually exclusive states simultaneously.
