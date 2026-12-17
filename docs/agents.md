# Project API

[Quick start](../README.md) · [Studio guide](studio.md)

## Access for people and agents

Teammates accept a one-time invitation after signing in. An agent key is shown once when it is created. Team invitations expire after seven days if unused and agent keys expire after 30 days. Owners can change existing permissions between View and Edit or revoke access. Preview links expose all screen sources to anyone with the link. They do not grant edit access.

Send the project key as an `Authorization: Bearer <key>` header. The endpoints work against the same project document and revision used by the browser.

| Request | Body | Action |
| --- | --- | --- |
| `GET /api/agent/project` | — | Read the project and permission, including screen IDs and the current revision. |
| `PATCH /api/agent/screens/{screen}` | `{ "revision": 3, "summary": "Clarified CTA", "screen": { "design": { "action": "Plan a trip" } } }` | Edit individual fields of a screen. Supplied arrays replace their prior values. |
| `PUT /api/agent/project` | `{ "project": { … }, "summary": "Added the booking step" }` | Save the complete project from the GET response, including its ID and revision. |

Use an edit key for writes. On `409 Conflict`, read the latest project and reconsider the patch before retrying. The browser refreshes remote changes when there is no local save in progress. If a save conflicts, the browser keeps the local draft available for download.

Every project has generated `AGENTS.md` instructions. Use **Collaborate → Download agent kit** or export the frontend ZIP to get the instructions and all 49 bundled skills. The library follows the [Agent Skills specification](https://agentskills.io/specification) and [skill authoring guidance](https://agentskills.io/skill-creation/best-practices). Startup adds missing skills and upgrades recognized unmodified templates while preserving locally edited files. An agent can read its instructions at `GET /api/agent/AGENTS.md` and a bundled skill at `GET /api/agent/skills/consistency/SKILL.md` using its project key. Agent edit keys can add and edit pages and sections. Only human editors can remove existing pages, sections, and links. A future runner can save via the project API using the ide8flow base URL and a scoped key from its secret store.

## Read a project

Set `IDE8FLOW_PROJECT_KEY` in your shell or secret manager. Use a View key for a read-only integration.

```sh
curl --fail --silent --show-error \
  -H "Authorization: Bearer $IDE8FLOW_PROJECT_KEY" \
  http://127.0.0.1:8080/api/agent/project
```

Keep project keys out of client-side code, screenshots, issues and logs. A project key grants access to this workspace. OpenRouter API keys serve a different purpose and belong in Studio settings.
