# Studio guide

[Quick start](../README.md) · [Self-hosting](self-hosting.md) · [Agent API](agents.md)

## Working in Studio

1. Describe a frontend on the homepage or in **Studio**. The prompt determines whether to make a website, app, component, individual page or revision. Mention phone, tablet or desktop when the viewport matters. **Design in Studio** requires a project name. Use **Open Studio** and **Projects** to return to existing work.
2. Double-click or double-tap an HTML screen to open the preview. Highlight text or choose **Select element** and click an item. Use **Select parent** to widen the selection or choose a section from **Layers**. Use **Design** to adjust text, weight, size, text color, fill, padding or corners in a live preview. Select one word to change only that word. **Apply** validates and saves a single undoable edit. **Cancel** restores the page. You can also start from **Edit visually** in the Design inspector. Manual changes work without an AI key. To change a selection with the model, describe the change and choose **Edit with AI**. Whole-page refinements show a proposal first.
3. Use **Collaborate** to invite a teammate or issue an agent key. Each entry has view or edit access to one project. **Activity** shows the revision and author after each save.
4. Under **Prototype**, set where the primary action opens. Use **Preview** to test the flow or **Share** to create a revocable preview link.
5. Use **Export** to download a connected frontend ZIP, the selected screen as standalone HTML, or its colors and typography as machine-readable `DESIGN.md` tokens. Extract the ZIP and open `index.html` to use the generated page links outside ide8flow.

The homepage accepts text and Markdown briefs, keeps drafts in the current tab and lists your recent projects. Use **Add pages** to supply a comma-separated list of destinations, or **Start blank** to open a new project without the draft.

The sidebar has two tabs. **Project** contains Screens, Layers and Design system. **Generation activity** contains the plan, live progress and recovery controls. Click the active tab again to collapse it. Shortcuts, project history, settings and account access stay at the bottom. On smaller screens, use the sidebar button beside **Canvas**. Press **Ctrl + K** or **⌘ + K** to search project screens and layers on the selected screen. Use the arrow keys and Enter to choose a result.

On desktop, drag the sidebar edge or focus it and use the left and right arrows. Hold Shift for larger changes. Double-click or press Enter to restore the default width. Settings also includes the sidebar reset, canvas grid and external asset controls. Use Ctrl or ⌘ with S to save, Enter to preview, Shift + E to export, or the comma key to open Settings.

Preview includes a page picker and phone, tablet, desktop and fit controls. **Share** lets the owner choose the opening page, replace a link or turn it off. The link gives access to every screen and its source in the shared project. A visible shared preview checks for changes every five seconds and on focus. Revoking access cannot erase material already copied.

Starting a design opens **Generation activity**. The timeline shows the plan, page decisions, retries and saves. **Stop generation** closes the pending request. **Continue** resumes a saved flow, including after reloading Studio. [OpenRouter streaming behavior](https://learn.openrouter.ai/courses/first-request/stream-it)

**Multi-page flow** creates separate pages in one project. Describe the site or app in ordinary language, or list exact destinations on a line such as `Pages: Home, Work, Services, Contact`. Studio saves the design plan and requests each page separately using the full brief and shared visual direction. Each validated page appears on the canvas while the next page is being designed.

The 49 bundled skills include eight adaptations from pinned GitHub sources. The planner uses [Stitch Enhance Prompt](https://github.com/google-labs-code/stitch-skills/blob/953d8f86cb1d19517afc93350e376b56778ee73e/plugins/stitch-utilities/skills/enhance-prompt/SKILL.md) and [Impeccable Shape](https://github.com/pbakaus/impeccable/blob/f62fb69834780a3794a15656a1121ed51e915c05/skill/reference/shape.md) to interpret the brief. The page generator uses Impeccable’s Operate, Read or Persuade guidance according to the task and applies Craft Floor checks. Each adapted file records its source and changes. Source links are available under **skills selected**. The Deep Research adaptation retains its MIT license. Licenses travel with the project and exports in `.agents/licenses`.

## Build by hand

Create or open a project. Use **Build by hand** on an empty canvas, or add a screen and choose **Build by hand · HTML & CSS**. Choose Website, App frontend or UI component. The Design inspector also opens the builder for the selected page. Existing structured frames become editable HTML pages when applied. Undo on the canvas restores the previous frame.

- Select a container and insert a heading, text, a button, a form input or an image. Insert a section, row or grid to group controls. Select **Page** in the layer tree to insert at the top level. Drag a layer onto a container to nest it, or onto another element to place it after that element. Move up, move down, duplicate and delete are available below the layer tree.
- Change layout, spacing, typography and colors. Set a button or link's **Link to** field to another screen. Use the viewport picker to check smaller widths. **Code** edits the whole HTML and CSS source. **Design** returns to the preview after validation.
- **Apply** validates the document, stores it as an editable page and creates a single canvas undo step. Blank documents need visible content first. Use **Preview** to follow links and **Export** for linked HTML files. The preview sandbox still excludes scripts.
- Drag the inside edge of either desktop sidebar to resize it. Arrow keys resize in eight-pixel steps and Shift increases the step. Double-click a handle or press Enter to reset it. Preferences persist in the browser.

## Image references and placed images

Choose **Image** on the homepage, use the paperclip beside a Studio prompt or selection edit, or paste or drop a screenshot into the brief. Connect a model that accepts image input. The OpenRouter picker can filter for this capability. Type what to follow from each image. A reference without accompanying text starts a general design brief.

The browser accepts PNG, JPEG and WebP files up to 24 MiB each. It scales them to fit 1,920 pixels per side and strips file metadata. Reference images are sent as JPEG data URLs with a combined encoded budget of 3 MiB per prompt. Each plan and relevant design, revision or continuation request includes the images as image input. Providers can charge for each of these calls. Web research receives a text topic. Models can reproduce visible information, so redact sensitive details before uploading.

The browser uses tab storage for the homepage handoff and unfinished flows. The server keeps an image digest with a saved plan. Reattach the same references when resuming in another tab. The **Image** tool inside **Build by hand** instead embeds the chosen asset into the page and its export, preserving transparency when supported. The agent sees temporary paths in place of embedded raster data when editing the page. Attach an image to the brief as well if the agent needs to see its pixels.

## Generate artwork

In **Settings → AI model**, choose a design model for HTML and CSS. Under **Image generation**, select an [OpenRouter image model](https://openrouter.ai/docs/guides/overview/multimodal/image-generation), set **Max per run** and choose **Use model**. Image generation is off by default. Enabling it allows the agent to request artwork during design runs. The default allowance is one image request, adjustable up to eight. Each run, including a resumed flow or a new edit, gets a fresh allowance. Provider pricing varies. The allowance counts requests, including failed requests, and does not cap dollar cost. **Test model** checks text only.

Try a brief like “Design a ceramics shop. Generate an editorial photo of a cobalt teapot on oak, with soft side light. Reuse that photo on the product page. Keep the headline editable.”

The [image direction skill](../agentkit/.agents/skills/image-direction/SKILL.md) guides the composition, crop and placement. The design model chooses where original imagery helps. Studio checks the HTML and the image description before requesting the artwork. Only the visual description and generation parameters go to the image model. Reference screenshots stay with the design model. **Generation activity** shows requests and failures. A missing asset leaves the layout fallback in place. Review each image at mobile and desktop widths before sharing.

In **Preview**, choose **Select element**, click an image and open **Design**. Edit alt text, fit and focal point, download the embedded image, or replace a standalone image with a local file. **Apply** saves the change. Generated images are stored in the page at up to 1,920 pixels on the long side and travel with its HTML export.

## Consistency across screens

The [consistency skill](../agentkit/.agents/skills/consistency/SKILL.md) applies during planning, page generation and edits. It adapts the [Google Stitch design-md categories](https://github.com/google-labs-code/stitch-skills/blob/953d8f86cb1d19517afc93350e376b56778ee73e/plugins/stitch-utilities/skills/design-md/SKILL.md) and follows W3C guidance on [repeated navigation](https://www.w3.org/WAI/WCAG22/Understanding/consistent-navigation.html) and [identifying controls](https://www.w3.org/WAI/WCAG22/Understanding/consistent-identification.html). Studio sends the first page’s shared styles and navigation as a reference for later pages, including on resume. For an added screen of the same kind, Studio uses the selected screen. Native frames supply colors and type. A style element with the attribute `data-ide8flow-system` can identify reusable CSS for app screens.

Once the flow is complete, Generation activity compares saved theme values, navigation labels and order. It also compares computed page, header and footer styles as the canvas renders screens at the same width. Use **Project → Design system → Check rendered styles** to rerun that comparison and jump to a difference. Review changes before editing. The report leaves the original HTML intact.

AI flows, single screens and refinements begin with a plan. Studio supplies a catalog of 49 built-in skills to the planner, selects guidance from the brief and loads relevant instructions for each page. Expand **skills selected** in Generation activity to see their names and purposes. Include a skill such as `$typography` in a brief to request it across the flow. The plan records the public design decisions and checks. On OpenRouter, Studio also requests [private reasoning](https://openrouter.ai/docs/guides/best-practices/reasoning-tokens) where supported. Planning and reasoning can increase model usage. Studio runs web research separately from the HTML writer. External agents can read the approved project notes with their scoped credential.

For an interrupted page, Studio keeps available HTML from the provider and can request the missing portion up to three times per run. It can also ask once for a corrected page after failed validation. These requests can incur provider charges. In a multi-page flow, unfinished HTML stays in the private project checkpoint until validation succeeds. Reopen the project and choose **Resume flow** to continue. Only validated pages appear on the canvas or in exports.

Project folders live beside the database in `workspace.json.projects` by default. Each folder contains `AGENTS.md`, the skill library, `BRIEF.md`, `DESIGN-PLAN.md` and standalone files under `pages/`. Keep the folder and database on persistent storage. Remote agents can update `design.sourceHTML` through the project API. Studio saves the updated HTML with its stylesheet and relative links to the project folder.

Drag any screen or its title to position it freely. Drag the background, use the hand tool, or hold Space and drag to pan. Use Ctrl or Command with the wheel to zoom at the cursor. Press Enter on a focused screen to preview it, or **Alt + arrow** to move it. Studio remembers freeform positions in this browser. Choose a grid layout to arrange screens again. These controls stay available during generation.

New website flows reuse the first page’s site header, footer and scoped CSS. Choose **Sync header & footer** in the Design inspector to apply the first page’s layout to older pages in the same flow. This change supports Undo. Standalone pages allow native HTML forms, inline SVG and modern CSS. HTTPS stylesheets, fonts and images may contact external hosts and require connectivity. Studio disables scripts and embedded browsing contexts. The legacy section editor retains its narrower markup rules.

Website menus and app navigation link the project’s pages on the same output surface. The frontend ZIP includes a separate HTML file for every page, with relative links that work when opened locally or hosted.

Sessions start in a guest workspace. Create an account from the avatar to sign back in to that workspace on another browser. The default active database is `data/workspace.json.sqlite`. Keep it on local persistent storage alongside the project and encryption sidecars.

## Research and project memory

Choose a research mode on the homepage, beside the Studio brief or under **Settings → Design research**. This preference is local to the browser. Additional [OpenRouter web search](https://openrouter.ai/docs/guides/features/web-search) requests consume credits on the connected account.

| Mode | Behavior |
| --- | --- |
| Auto | Searches once for relevant new briefs. Skips short, generic requests and uses existing context for revisions and resumed work. |
| Deep | Requests separate searches for interaction patterns and for visual design and accessibility. |
| Off | Omits the web search and saved web findings. The brief and existing design context still apply. |

The isolated search request uses a predefined topic derived from the brief, the device category and surface. It excludes the raw brief, project name and page source. Only HTTPS source annotations from the configured design and accessibility domains are accepted. The HTML writer receives the filtered recommendations as reference material. It has no direct search tool. If a search fails or has no usable citations, Studio says so and continues. A local layout builder or a generic server connection can use saved findings without initiating a web search.

Generation activity shows sources. The Research dialog lists the latest saved findings and design direction and provides Markdown downloads. Similar new work can reuse findings for 30 days. Select **Refresh findings** to repeat a search on the next design request. Selection edits skip new searches. Notes are project-specific and available through the agent kit, frontend ZIP, `GET /api/projects/{id}/notes` and `GET /api/agent/notes`. Treat exports as private. Hand-edited copies of RESEARCH.md and DESIGN.md on disk are preserved. The app uses the project's stored notes.

## Content safety

The [content safety skill](../agentkit/.agents/skills/content-safety/SKILL.md) guides generation. The server independently checks text in briefs, generated pages, selections, saved projects, agent edits and public sharing. Prototype forms use internal destinations. Repeated rejected submissions from the same workspace identity or agent key can cause a ten-minute pause after five rejections in ten minutes. Revocation remains available.

Local checks use text patterns, primarily in English. They may miss context, other languages, imagery and obfuscated text. An operator may enable the [OpenAI moderation endpoint](https://developers.openai.com/api/docs/guides/moderation) with a separate server key. This sends text for additional review and blocks the operation if that service is unavailable. Approved text fingerprints can be cached in memory for one hour. A change in moderation settings can pause existing preview links until the owner rechecks them. See **Settings → Content safety** for the current policy. Test against representative requests and review the policy, provider data handling and abuse response process before public release.

## Model-backed generation

To use OpenRouter, open **Settings** in Studio, enter an API key and choose a text model. **Test model** sends a short plain-text prompt. **Use model** saves the model and encrypted API key for the current Studio session, including across restarts and updates. Paste a new key in AI settings to replace it. Disconnect and sign-out clear the saved connection. Preserve the workspace file and its `.openrouter.key` sidecar across deployments. [OpenRouter models API](https://openrouter.ai/docs/api/api-reference/models/get-models) · [OpenRouter chat completions](https://openrouter.ai/docs/api/api-reference/chat/send-chat-completion-request)

Set the variables below before launching the server to use an OpenAI-compatible Chat Completions provider. The model writes a Markdown plan and then a complete HTML document with CSS for each page. The document owns its layout and navigation. Studio validates and renders the source, resolves page references in Preview and in the ZIP, and lets you edit the document through **Code → Edit page source**. Refinement sends the existing source and proposes an updated page.

The local layout builder works without credentials. It creates interface scaffolding and understands explicit `Screens:`, `Fields:`, `Metrics:`, `Title:`, and `Action:` lines. Both modes generate browser frontends with HTML and CSS. Connected previews test navigation within ide8flow, and standalone HTML export gives you each screen’s HTML and CSS for a codebase. App data, account logic, and native packages are separate integration work.
