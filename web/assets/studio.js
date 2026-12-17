import { createManualEditor } from "./manual-screen.js";
import { briefImages, homeImageKey, imageOnlyBrief } from "./image-input.js";
import { createProjectSync, projectStatus } from "./project-sync.js";
import { renderRow } from "./board-renderer.js";
import { researchMode, researchRequest, researchDialog, updateResearchLabels } from "./research.js";
import { createSharing } from "./sharing.js";
import { linkAdditionalScreen, reviewCanvas, styleReviewDialog } from "./consistency.js";
import { createCollaboration } from "./collaboration.js";
import { applyPreferences, settingsDialog } from "./studio-settings.js";
import { shortcutsDialog, projectShortcut } from "./shortcuts.js";
import { connectPreview, syncPreviewToolbar, viewportMenu } from "./preview-controls.js";
import { previewDocument, usesRemoteAssets } from "./preview-policy.js";
import { icon, mountIcons } from "./icons.js";
import { blockTypes, buildDocument, deviceIcon, dimensions, escapeHTML as e, getFontName, portableDocument, previewScreen, screenLayers, sectionOrder, surfaceNames, surfaceOf, tokenDocument } from "./design.js";
import { fetchGeneration, finishGeneration, settleGeneration, startGeneration, stopGeneration, updateGeneration } from "./generation-run.js";
import { api } from "./studio-api.js";
import { aiStatus, hasAI, openModelSettings, setAIStatus, testSelectedModel } from "./openrouter-settings.js";
import { download, downloadFrontend, filename, pageRoutes } from "./project-export.js";
import { createCanvas } from "./canvas-layout.js";
import { briefIntent } from "./brief-intent.js";
import { attachSelectionEditor, sourceLayers } from "./selection-editor.js";
import { createSidebar } from "./sidebar.js";
import { clearGenerationActivity, offerContinuation } from "./generation-run.js";

const $ = id => document.getElementById(id);
const canvas = $("canvas-space");
const dialog = $("dialog");
const prompt = $("prompt");
const references = briefImages($("composer"));
const pendingImageKey = id => "ide8flow-resume-images-" + id;
applyPreferences();
updateResearchLabels();
const sidebar = createSidebar(open => setPanel("screens", open));
let refineLayer;
const projects = new Map();
const projectRoles = new Map();
const undo = [];
const redo = [];
let project;
let screenId;
let activeLayer = "";
let accountEmail = "";
let pendingProjectName = "";
let inspectorTab = "design";
let dialogKind = "";
let previewId;
const boardView = createCanvas(canvas, {
  project: () => project, active: () => screenId, select: selectScreen, selectLayer, preview, canPreview: () => !dialog.open
});
const sizeBoards = boardView.size;
const changeZoom = boardView.zoom;
let dirty = false;
let saveTask;
let saveTimer;
let toastTimer;
let generating = false;
let generatingProject;
let resumeFlow;
const unfinishedFlows = new Map();
let saveConflict = false;
let proposal;
const projectSync = createProjectSync();
let refreshRunning = false;
let checkAgain = false;
let deferredRevision = 0;
let selectingProject = false;

const fontChoices = { serif: "Editorial serif", sans: "System sans", mono: "Monospace" };
const layoutChoices = {
  website: { blank: "Blank", landing: "Landing page", editorial: "Editorial", storefront: "Storefront", portfolio: "Portfolio" },
  app: { blank: "Blank", app: "Workspace", dashboard: "Dashboard", form: "Form" },
  component: { blank: "Blank", component: "Component", form: "Form" }
};
const colorNames = { accent: "Accent", paper: "Background", ink: "Text" };
const sizes = { desktop: [1440, 1024], mobile: [390, 844], tablet: [768, 1024] };
const blankDesign = {
  layout: "blank", image: "none", font: "sans", brand: "", label: "",
  title: "", description: "", action: "", heading: "", items: [],
  accent: "#5353C7", paper: "#F8F8FC", ink: "#232433"
};

const activeScreen = () => project?.screens.find(screen => screen.id === screenId);
const role = () => projectRoles.get(project?.id);
const canEdit = () => Boolean(project && project.id !== generatingProject && (role() === "owner" || role() === "edit"));
const canDesign = () => !project || canEdit();
const canRefineLayer = () => activeLayer && !activeScreen()?.design.sourceHTML && !hasAI && !["header", "footer"].includes(activeLayer);
const setText = (id, text) => { $(id).textContent = text; };
const option = (value, name, selected) => `<option value="${e(value)}"${value === selected ? " selected" : ""}>${e(name)}</option>`;
const options = (values, selected) => Object.entries(values).map(([value, label]) => option(value, label, selected)).join("");
const button = (action, name, symbol, classes = "") => `<button class="button ${classes}" type="button" data-action="${action}">${symbol ? icon(symbol) : ""}${name}</button>`;
const ui = { current: () => project, isOpen: kind => dialog.open && dialogKind === kind,
  activeScreen, button, flush, showDialog, notify, role, dialog, dialogActions };
const buildByHand = createManualEditor({...ui,closeDialog,canEdit,edit,select:()=>{activeLayer="";inspectorTab="design";}});
const shareDialog = createSharing(ui);
const { accessDialog, grantDialog, createEntry, activityDialog } = createCollaboration(ui);
const closeButton = `<button class="icon-button" type="button" data-action="close" aria-label="Close dialog" title="Close">${icon("close")}</button>`;


function notify(message) {
  clearTimeout(toastTimer);
  const notice = document.createElement("p");
  notice.textContent = message;
  $("toast").replaceChildren(notice);
  toastTimer = setTimeout(() => $("toast").replaceChildren(), 4200);
}

function setSaveStatus(text, state = "") {
  const indicator = $("save-state");
  indicator.dataset.state = state;
  indicator.lastChild.textContent = ` ${text}`;
}

function queueSave() {
  dirty = true;
  if (saveConflict) return;
  setSaveStatus("Saving…", "working");
  clearTimeout(saveTimer);
  saveTimer = setTimeout(() => { void flush(); }, 310);
}

async function flush() {
  clearTimeout(saveTimer);
  if (saveTask) return saveTask;
  if (!dirty || !project) return true;
  if (saveConflict) {
    conflictDialog();
    return false;
  }
  saveTask = (async () => {
    try {
      while (dirty) {
        dirty = false;
        const saved = await projectSync.save(project);
        project.revision = saved.revision;
        project.updated = saved.updated;
      }
      setSaveStatus("Saved");
      return true;
    } catch (error) {
      dirty = true;
      if (error.status === 409 || error.status === 403 || error.status === 404) {
        saveConflict = true;
        $("conflict-button").hidden = false;
      }
      setSaveStatus("Save failed", "error");
      notify(error.message);
      return false;
    } finally {
      saveTask = null;
      if (!dirty) refreshDeferred();
    }
  })();
  return saveTask;
}

function stateSnapshot() {
  return {
    content: { name: project.name, brief: project.brief, screens: project.screens.map(screen => {
      const { sourceHTML, ...design } = screen.design;
      const copy = structuredClone({ ...screen, design });
      if (sourceHTML !== undefined) copy.design.sourceHTML = sourceHTML;
      return copy;
    }) },
    screenId, activeLayer
  };
}

function edit(mutate, inspector = true) {
  if (!canEdit()) return;
  const before = stateSnapshot();
  mutate();
  undo.push(before);
  if (undo.length > 60) undo.shift();
  redo.length = 0;
  render({ inspector });
  queueSave();
}

function moveHistory(from, to) {
  if (!from.length || !canEdit()) return;
  to.push(stateSnapshot());
  const previous = from.pop();
  Object.assign(project, previous.content);
  screenId = previous.screenId;
  activeLayer = previous.activeLayer;
  render();
  queueSave();
}

async function fetchProject(id) {
  const latest = await api(`/projects/${id}`);
  projectRoles.set(id, latest.role);
  return latest.project;
}

async function fillWorkspace(data, restoreProject = true, requestedId = null) {
  const previousId = requestedId ?? project?.id ?? localStorage.getItem("spindle-project");
  projectSync.watch(null);
  projectSync.remember(null);
  projects.clear();
  projectRoles.clear();
  data.projects.forEach(entry => projects.set(entry.id, { ...entry, screenCount: data.counts?.[entry.id] ?? entry.screens?.length ?? 0 }));
  Object.entries(data.roles).forEach(([id, value]) => projectRoles.set(id, value));
  accountEmail = data.email;
  setAIStatus(data.aiStatus ?? { provider: data.ai ? "server" : "local" });
  const target = projects.get(previousId) ?? (requestedId ? undefined : data.projects[0]);
  if (target && restoreProject) openProject(await fetchProject(target.id));
  else {
    project = undefined;
    screenId = undefined;
    undo.length = redo.length = 0;
    render();
    setSaveStatus("Ready");
  }
}

function openProject(target) {
  if (project && target.id !== project.id) references.set();
  sidebar.reset();
  if (project && projects.get(project.id) === project) {
    projects.set(project.id, { ...project, screenCount: project.screens.length, screens: null });
  }
  project = target;
  projects.set(target.id, target);
  projectSync.remember(project);
  deferredRevision = 0;
  projectSync.watch(target.id, refreshProject);
  resumeFlow = null;
  refineLayer = undefined;
  if (!generating) clearGenerationActivity();
  screenId = project.screens[0]?.id;
  activeLayer = "";
  saveConflict = false;
  dirty = false;
  $("conflict-button").hidden = true;
  undo.length = redo.length = 0;
  boardView.open();
  localStorage.setItem("spindle-project", project.id);
  render();
  setSaveStatus("Saved");
  void restorePendingFlow(target.id);
}

async function restorePendingFlow(id) {
  const pending = await api(`/projects/${id}/generation`).catch(() => null);
  if (project?.id !== id || generatingProject === id) return;
  resumeFlow = pending;
  if (pending?.withImages && !references.files.length && !references.pending && (!prompt.value.trim() || prompt.value.trim() === pending.prompt)) references.restore(pendingImageKey(id));
  offerContinuation(pending);
  if (pending && !prompt.value.trim()) prompt.value = pending.prompt;
  syncBrief();
}

function screenElement(screen) {
  const board = document.createElement("button");
  board.type = "button";
  board.className = "board";
  board.dataset.action = "select-screen";
  board.dataset.id = screen.id;
  board.setAttribute("aria-label", `Select ${screen.name}, ${dimensions(screen)}`);
  board.innerHTML = `<span class="board-label">${icon(deviceIcon(screen))}<strong>${e(screen.name)}</strong><small>${dimensions(screen)}</small></span><span class="board-surface"></span>`;
  const frame = document.createElement("iframe");
  frame.setAttribute("sandbox", "allow-same-origin");
  frame.setAttribute("aria-hidden", "true");
  frame.title = `${screen.name} canvas rendering`;
  frame.tabIndex = -1;
  if (screen.id !== screenId) frame.loading = "lazy";
  frame.addEventListener("load", () => {
    const page = frame.contentDocument;
    if (!page) return;
    page.documentElement.style.scrollbarWidth = "none";
    if (screen.id === screenId) markLayer(frame, true);
  });
  frame.srcdoc = previewDocument(buildDocument(screen, undefined, false, undefined, project.screens));
  board.querySelector(".board-surface").append(frame);
  board.title = "Drag to move · Double-click or press Enter to preview";
  return board;
}

function renderBoards() {
  const artboards = $("artboards");
  if (!project?.screens.length) {
    artboards.innerHTML = `<div class="empty-canvas">${icon("grid")}<h2>${project ? "Start this project" : "What are you designing?"}</h2>
      <p>Describe your frontend below, or start with a blank canvas.</p>
      <div class="manual-start">${canEdit() ? button("new-manual", "Build by hand","edit","primary") : ""}
      ${canDesign() ? button(project ? "add-screen" : "new-project", project ? "Blank frame" : "Blank project", "plus") : ""}</div></div>`;
    return;
  }
  renderRow(artboards, project, screenElement);
  sizeBoards();
}


function renderList() {
  const list = $("screen-list");
  list.innerHTML = project?.screens.length ? project.screens.map(screen => `
    <button class="screen-row" type="button" data-action="select-screen" data-id="${e(screen.id)}" title="${e(screen.name)} · ${dimensions(screen)}">
      ${icon(deviceIcon(screen))}<span>${e(screen.name)}</span>
    </button>`).join("") : '<p class="panel-empty">No screens yet</p>';
}

function highlightSelection() {
  document.querySelectorAll('[data-action="select-screen"]').forEach(control => {
    const selected = control.dataset.id === screenId;
    control.classList.toggle("active", selected);
    control.setAttribute("aria-pressed", String(selected));
  });
}

function renderSystem() {
  const screen = activeScreen();
  const system = $("system-content");
  if (!screen) {
    system.innerHTML = '<p class="panel-empty">Select a screen to see its styles.</p>';
    return;
  }
  const colors = Object.entries(colorNames).map(([key, label]) => {
    const value = /^#[a-f0-9]{6}$/i.test(screen.design[key]) ? screen.design[key] : "#cccccc";
    return `<button type="button" class="swatch" style="--swatch:${value}" data-action="design-system" data-field="${key}" title="${label} ${value}" aria-label="Edit ${label.toLowerCase()} ${value}"></button>`;
  }).join("");
  system.innerHTML = `<div class="palette-swatches">${colors}</div>
    <button type="button" class="type-row" data-action="design-system" data-field="font" title="Edit display type">${getFontName(screen.design.font)}</button>
    ${project.screens.length > 1 ? `<button class="action-text" type="button" data-action="check-styles">${icon("check")}Check rendered styles</button>` : ""}`;
}

function field(name, label, content, type = "text") {
  const attributes = `data-field="${name}" id="field-${name}"`;
  const control = type === "select" ? `<select ${attributes}>${content}</select>` : type === "textarea" ?
    `<textarea ${attributes}>${e(content)}</textarea>` :
    `<input type="${type}" value="${e(content)}" ${attributes}>`;
  return `<label class="field"><span>${label}</span>${control}</label>`;
}

function renderInspector() {
  const body = $("inspector-body");
  const current = activeScreen();
  for (const tab of ["design", "code"]) {
    $(`${tab}-tab`).setAttribute("aria-selected", String(tab === inspectorTab));
    $(`${tab}-tab`).tabIndex = tab === inspectorTab ? 0 : -1;
  }
  body.setAttribute("aria-labelledby", `${inspectorTab}-tab`);
  if (!current) {
    body.innerHTML = '<div class="side-section"><p class="panel-empty">Select a screen to inspect it.</p></div>';
    return;
  }
  if (inspectorTab === "code") {
    const source = current.design.sourceHTML ?? buildDocument(current, undefined, false, pageRoutes(project), project.screens);
    body.innerHTML = `<section class="side-section"><h2>HTML &amp; CSS</h2><pre class="code-view" tabindex="0">${e(source)}</pre>
      ${current.design.sourceHTML && canEdit() ? `<button class="action-text" type="button" data-action="edit-page-source">${icon("edit")}Edit page source</button>` : ""}
      <button class="action-text" type="button" data-action="copy-code">${icon("copy")}Copy HTML</button><button class="action-text" type="button" data-action="download-html">${icon("export")}Download HTML</button></section>`;
    return;
  }
  if (activeLayer) {
    body.innerHTML = layerProperties(current);
    if (!canEdit()) lockInspector(body);
    return;
  }
  const d = current.design;
  const linked = project.screens.filter(screen => screen.id !== current.id);
  const colorFields = Object.entries(colorNames).map(([key, label]) => `<label class="color-field"><input type="color" value="${e(d[key])}" id="field-${key}" data-field="${key}" aria-label="${label} color"><span>${label}</span><code>${e(d[key].toUpperCase())}</code></label>`).join("");
  const sizeField = (key, label, min, max) => `<label>${label}<input type="number" aria-label="${key}" min="${min}" max="${max}" value="${current[key]}" data-field="${key}"><span class="dimension-unit">px</span></label>`;
  const frameSettings = `<section class="side-section">
    <div class="selection-head">${icon(deviceIcon(current))}<span><b>${e(current.name)}</b><small>${surfaceNames[surfaceOf(current)]} · ${frameType(current)}</small></span></div>
    <div class="dimensions">${sizeField("width", "W", 240, 2560)}${sizeField("height", "H", 280, 2400)}</div>
    ${canEdit() ? button("build-by-hand","Build by hand","edit","build-link") : ""}
  </section>`;
  const prototypeSettings = `<section class="side-section"><h2>Prototype</h2>
    ${field("link", "Primary action opens", option("", "Page section", current.link ?? "") + linked.map(screen => option(screen.id, screen.name, current.link)).join(""), "select")}
  </section>`;
  if (d.sourceHTML) {
    body.innerHTML = frameSettings + `<section class="side-section"><div class="fields">
      ${field("name", "Page name", current.name)}
      <button class="action-text" type="button" data-action="edit-visually">${icon("cursor")}Edit visually</button>
      <button class="action-text" type="button" data-action="edit-page-source">${icon("code")}Edit page source</button>
      ${current.surface === "website" && d.sourceRoutes?.length > 1 ? `<button class="action-text" type="button" data-action="sync-site" title="Use the first page’s header and footer across this website. Undo with Ctrl or ⌘ + Z.">${icon("layers")}Sync header &amp; footer</button>` : ""}
      </div></section>` + prototypeSettings;
    if (!canEdit()) lockInspector(body);
    return;
  }
  body.innerHTML = frameSettings + `<section class="side-section" id="appearance"><h2>Appearance</h2><div class="fields">
    ${field("layout", "Layout", options({ ...layoutChoices[surfaceOf(current)], ...(!Object.hasOwn(layoutChoices[surfaceOf(current)], d.layout) ? { [d.layout]: d.layout } : {}) }, d.layout), "select")}
    ${field("font", "Typeface", options(fontChoices, d.font), "select")}
    <div>${colorFields}</div>
  </div></section>
  <section class="side-section"><h2>Content</h2><div class="fields">
    ${field("title", "Headline", d.title, "textarea")}
    ${field("action", "Primary action", d.action)}
    <button class="action-text" type="button" data-action="edit-content">${icon("edit")}Edit screen content</button>
  </div></section>` + prototypeSettings;
  if (!canEdit()) lockInspector(body);
}

function lockInspector(body) {
  body.querySelectorAll("input, textarea, select, button").forEach(control => { control.disabled = true; });
}

function render({ inspector = true, boards = true } = {}) {
  renderList();
  if (boards) renderBoards();
  highlightSelection();
  renderLayers();
  renderSystem();
  if (inspector) renderInspector();
  const count = project?.screens.length ?? 0;
  setText("project-name", project?.name ?? "Projects");
  sidebar.account(accountEmail, role());
  setText("screen-count", `${count} ${count === 1 ? "screen" : "screens"}`);
  syncBrief();
  document.querySelectorAll('[data-action="undo"]').forEach(node => { node.disabled = !undo.length || !canEdit(); });
  document.querySelectorAll('[data-action="redo"]').forEach(node => { node.disabled = !redo.length || !canEdit(); });
  for (const action of ["preview", "export", "design-system"]) {
    document.querySelectorAll(`button[data-action="${action}"]`).forEach(node => { node.disabled = !count; });
  }
  document.querySelector('[data-action="add-screen"]').disabled = !canEdit();
  document.querySelector('[data-action="add-block"]').disabled = !count || !canEdit();
  document.querySelector('[data-action="duplicate"]').disabled = !count || !canEdit();
  document.querySelector('[data-action="access"]').disabled = role() !== "owner";
  document.querySelector('[data-action="share"]').disabled = !count || role() !== "owner";
  document.querySelector('[data-action="activity"]').disabled = !project;
  $("generate-button").disabled = !canDesign() || generating;
}

function selectScreen(id, fromBoard) {
  const selected = project?.screens.find(screen => screen.id === id);
  if (!selected) return;
  if (screenId === id) {
    if (!fromBoard) boardView.reveal(id);
    if (!fromBoard && matchMedia("(max-width: 940px)").matches) setPanel("screens", false);
    return;
  }
  screenId = id;
  activeLayer = "";
  sizeBoards();
  highlightSelection();
  renderSystem();
  renderLayers();
  sidebar.reveal("screen-list");
  renderInspector();
  syncBrief();
  markAllLayers();
  if (!fromBoard) {
    boardView.reveal(id);
    if (window.matchMedia("(max-width: 940px)").matches) setPanel("screens", false);
  }
}

function setPanel(which, open) {
  const id = which === "screens" ? "left-panel" : "inspector";
  const target = $(`toggle-${which}`);
  $(id).classList.toggle("open", open);
  target.setAttribute("aria-expanded", String(open));
  if (open) {
    const other = which === "screens" ? "inspector" : "screens";
    setPanel(other, false);
  }
}
function showDialog(kind, title, content, classes = "") {
  dialogKind = kind;
  dialog.className = `dialog ${classes}`.trim();
  dialog.innerHTML = `<header class="dialog-head"><h2 id="dialog-title">${e(title)}</h2>${kind === "required-project" ? "" : closeButton}</header><div class="dialog-body">${content}</div>`;
  if (!dialog.open) dialog.showModal();
}

function closeDialog() {
  dialogKind = "";
  dialog.close();
}

function dialogActions(name, action = "", symbol = "") {
  return `<div class="dialog-actions">${action ? button(action, "Cancel") : button("close", "Cancel")}
    <button class="button primary" type="submit">${symbol ? icon(symbol) : ""}${name}</button></div>`;
}

function projectDialog() {
  const list = Array.from(projects.values()).sort((a, b) => b.updated.localeCompare(a.updated)).map(item => `
    <button type="button" class="dialog-option" data-action="open-project" data-id="${e(item.id)}">
      ${icon("folder")}<span>${e(item.name)}<small>${(item.screens?.length ?? item.screenCount)} ${(item.screens?.length ?? item.screenCount) === 1 ? "screen" : "screens"}</small></span>
      ${item.id === project?.id ? `<span class="active-project" aria-label="Current project">${icon("check")}</span>` : ""}
    </button>`).join("");
  showDialog("projects", "Projects", `<div class="dialog-options">${list || "<p>No projects yet.</p>"}</div>
    <div class="dialog-actions">${canEdit() ? button("rename-project", "Rename current", "edit") : ""}${button("new-project", "New project", "plus", "primary")}</div>`);
}

function requireProjectDialog() {
  const action = prompt.value.trim() ? "Create and design" : "Create project";
  showDialog("required-project", "Create a project", `
    <p>Enter a name to start designing in Studio.</p>
    ${aiStatus.provider==="openrouter" && !aiStatus.reconnect && researchMode()!=="off" && prompt.value.trim() ? `<p class="research-privacy">Web research is set to ${researchMode()==="deep"?"Deep":"Auto"} and may use additional OpenRouter credits.</p>` : ""}
    <form data-form="new-project" class="required-project-form">
      <label class="field">Project name<input name="name" maxlength="80" required autofocus value="${e(pendingProjectName)}"></label>
      <p class="form-error" role="alert"></p>
      <div class="dialog-actions">
        ${button("model-settings", "Configure AI", "sliders")}
        <button class="button primary" type="submit">${action}</button>
      </div>
    </form>
    <a class="studio-home-link" href="/">Back to homepage</a>`);
  dialog.querySelector('input[name="name"]').focus();
}

function finishProjectChoice(target, forDesign) {
  const url = new URL(location.href);
  if (["design", "blank"].includes(url.searchParams.get("start"))) {
    if (url.searchParams.get("start") === "design") sessionStorage.removeItem("spindle-home-draft");
    for (const key of ["start", "surface", "device"]) url.searchParams.delete(key);
    history.replaceState(history.state, "", url);
  }
  sessionStorage.removeItem("spindle-first-brief");
  pendingProjectName = "";
  openProject(target);
  closeDialog();
  if (forDesign) {
    if (prompt.value.trim()) $("composer").requestSubmit();
    else prompt.focus();
  }
}

function projectNameDialog(creating) {
  showDialog(creating ? "new-project" : "rename-project", creating ? "New project" : "Rename project",
    `<form data-form="${creating ? "new-project" : "rename-project"}"><div class="fields">
      <label class="field">Name<input name="name" maxlength="80" required autofocus value="${creating ? "" : e(project.name)}" placeholder="Untitled project"></label>
    </div><p class="form-error" role="alert"></p>${dialogActions(creating ? "Create project" : "Save", "projects")}</form>`);
  dialog.querySelector("input").focus();
}

function newScreenID() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, "0")).join("");
}

function frameType(screen) {
  return screen.width <= 480 ? "mobile" : screen.width < 960 ? "tablet" : "desktop";
}

function newScreen(name, type, design, output = activeScreen() ? surfaceOf(activeScreen()) : "website") {
  const [width, height] = output === "component" && type === "desktop" ? [640, 400] : sizes[type];
  return { id: newScreenID(),
    name, width, height, surface: output, design: structuredClone(design) };
}

function addScreen(screen) {
  edit(() => {
    project.screens.push(screen);
    screenId = screen.id;
    activeLayer = "";
  });
  requestAnimationFrame(() => boardView.reveal());
}

function addScreenDialog(manual = false) {
  if (!project) return;
  showDialog("add-screen", manual ? "Build by hand" : "Add screen", `<form data-form="add-screen"><div class="fields">
    <label class="field">Name<input required name="name" placeholder="Screen name" value="New screen"></label>
    <label class="field">Output type<select name="surface">${options(surfaceNames, activeScreen() ? surfaceOf(activeScreen()) : "website")}</select></label>
    <label class="field">Frame size<select name="type">${options({ desktop: "Desktop", tablet: "Tablet", mobile: "Mobile" }, activeScreen() ? frameType(activeScreen()) : "desktop")}</select></label>
    <label class="field">Start from<select name="source"><option value="builder"${manual ? " selected" : ""}>Build by hand · HTML & CSS</option><option value="blank"${manual ? "" : " selected"}>Blank frame</option>${activeScreen() ? '<option value="selected">Selected screen</option>' : ""}</select></label>
    </div><p class="form-error" role="alert"></p>${dialogActions(manual ? "Start building" : "Add screen")}</form>`);
}

function contentDialog() {
  const screen = activeScreen();
  if (!screen) return;
  const d = screen.design;
  const named = (name, label, value) => `<label class="field">${label}<input${name === "name" ? " required" : ""} name="${name}" value="${e(value)}"></label>`;
  showDialog("content", "Edit screen content", `<form data-form="content"><div class="fields">
    ${named("name", "Screen name", screen.name)}
    ${named("brand", "Brand", d.brand)}
    <label class="field">Eyebrow<input name="label" value="${e(d.label)}"></label>
    <label class="field">Description<textarea name="description">${e(d.description)}</textarea></label>
    ${named("heading", "Section heading", d.heading)}
    <label class="field">Section items, one per line<textarea name="items" rows="3">${e(d.items.join("\n"))}</textarea></label>
    ${d.image !== "none" ? '<label class="field">Existing image<select name="image">' + option(d.image, "Keep existing", d.image) + option("none", "Remove image", d.image) + '</select></label>' : ""}
    </div><p class="form-error" role="alert"></p><div class="dialog-actions">
      ${button("remove-screen", "Remove", "trash", "danger")}${button("close", "Cancel")}<button class="button primary" type="submit">Save content</button>
    </div></form>`);
}

function preview(id, path, section, visualMode = false) {
  const first = project?.screens.find(screen => screen.id === id)?.id ?? activeScreen()?.id ?? project?.screens[0]?.id;
  if (!first) return;
  if (dialogKind !== "preview") {
    showDialog("preview", "Prototype preview", `<div class="preview-toolbar"><span>${e(project.name)}</span>
      <button id="pick-element" class="button" type="button" aria-pressed="false" title="Pick an element, or highlight text in the preview">${icon("cursor")}Select element</button>
      ${viewportMenu}
      <label>Screen <select id="preview-screen">${project.screens.map(screen => option(screen.id, screen.name, first)).join("")}</select></label></div>
      <div class="asset-notice" id="asset-notice" hidden>External assets are blocked. <button type="button" data-action="settings">Review settings</button></div>
      <div id="preview-area" class="preview-area"></div>
      <div class="selection-outline" hidden></div>
      <form class="selection-edit" id="selection-edit" hidden>
        <div><strong></strong><button type="button" data-pick="parent">Select parent</button>
        <button type="button" class="button" data-pick="design">${icon("sliders")}Design</button>
        <button type="button" class="icon-button" data-pick="clear" aria-label="Clear selection">${icon("close")}</button></div>
        <div data-selection-images></div>
        <div data-ai-edit><button type="button" data-selection-attach class="icon-button" aria-label="Attach a selection reference" title="Attach reference images">${icon("attach")}</button><input aria-label="Edit selection with AI" placeholder="Describe a change to this selection…" required autocomplete="off">
        <button class="button primary" type="submit">${icon("edit")}Edit with AI</button></div>
        <fieldset data-visual-edit hidden disabled></fieldset>
        <p role="status"></p>
      </form>`, "preview-dialog");
    connectPreview(dialog, preview);
  }
  previewId = first;
  $("preview-screen").value = previewId;
  const current = project.screens.find(screen => screen.id === previewId);
  previewScreen($("preview-area"), current, (id, anchor) => preview(id, undefined, anchor), project.screens, undefined, section);
  syncPreviewToolbar($("preview-area"));
  $("asset-notice").hidden = !usesRemoteAssets(current.design.sourceHTML) || localStorage.getItem("ide8flow-remote-assets") === "true";
  $("selection-edit").hidden = dialog.querySelector(".selection-outline").hidden = true;
  $("pick-element").hidden = !canEdit() || !current.design.sourceHTML;
  if (!$("pick-element").hidden) attachSelectionEditor(dialog, $("preview-area").querySelector("iframe"), current, editSelection, path, saveVisualEdit, visualMode);
}

async function saveVisualEdit(screen, sourceHTML, frame) {
  const id = project?.id;
  const original = screen.design.sourceHTML;
  if (!canEdit()) throw new Error("You need edit access to change this page.");
  const scroll = frame.contentWindow.scrollY;
  await api("/validate-page", "POST", { html: sourceHTML });
  const current = project?.screens.find(item => item.id === screen.id);
  if (!canEdit() || !dialog.open || !frame.isConnected || project?.id !== id || current?.design.sourceHTML !== original) {
    throw new Error("The page changed. Reopen it and try again.");
  }
  edit(() => {
    current.design.sourceHTML = sourceHTML;
    screenId = current.id;
    activeLayer = "";
  });
  preview(screen.id);
  $("preview-area").querySelector("iframe").addEventListener("load", event => event.target.contentWindow.scrollTo(0,scroll), { once:true });
  if (await flush()) notify("Changes saved. Undo is available on the canvas.");
}

async function editSelection(screen, part, request, images) {
  if (generating) throw new Error("Wait for this generation to finish, then submit the edit.");
  if (!hasAI) throw new Error("Connect an AI model in Settings to edit this selection.");
  if (!canEdit()) throw new Error("You need edit access to this project.");
  const id = project.id, before = screen.design.sourceHTML;
  const frame = $("preview-area").querySelector("iframe");
  const scroll = frame.contentWindow.scrollY;
  const run = startGeneration("Edit selection", screen.name);
  generating = true;
  $("generate-button").disabled = true;
  try {
    const result = await fetchGeneration("/generate", {projectId:id, prompt:request, images, surface:surfaceOf(screen),
      device:frameType(screen), research:researchRequest(id,true), selection:part.selection}, run);
    run.controller.signal.throwIfAborted();
    const sourceHTML = part.apply(result.replacement);
    await api("/validate-page","POST",{html:sourceHTML});
    const current = project?.screens.find(item => item.id === screen.id);
    if (!dialog.open || !frame.isConnected || project?.id !== id || current?.design.sourceHTML !== before) {
      throw new Error("The page changed. Select the area again to retry.");
    }
    edit(() => { current.design.sourceHTML = sourceHTML; screenId = current.id; });
    preview(screen.id);
    $("preview-area").querySelector("iframe").addEventListener("load", event => event.target.contentWindow.scrollTo(0, scroll), {once:true});
    await saveGeneratedDesign(run, "Selection updated. Undo is available.");
  } catch (error) {
    finishGeneration(run,"error","Failed","Selection unchanged",error.message);
    throw error;
  } finally {
    generating = false;
    $("generate-button").disabled = !canDesign();
    syncBrief();
    if (resumeFlow) offerContinuation(resumeFlow);
  }
}

function exportDialog() {
  const current = activeScreen();
  if (!current) return;
  showDialog("export", "Export frontend", `<div class="dialog-options">
    <button class="dialog-option" type="button" data-action="download-frontend">${icon("export")}<span>Frontend project (.zip)<small>Linked HTML pages and project agent instructions</small></span></button>
    <button class="dialog-option" type="button" data-action="download-html">${icon("code")}<span>HTML &amp; CSS<small>Current page with its CSS. External assets may require a connection.</small></span></button>
    <button class="dialog-option" type="button" data-action="download-tokens">${icon("layers")}<span>Design tokens<small>Colors, type, and dimensions in a Markdown file</small></span></button>
  </div>`);
}


function accountDialog(action = "signup") {
  if (accountEmail) {
    showDialog("account", "Account", `<p>Signed in as ${e(accountEmail)}</p><div class="dialog-actions">${button("logout", "Sign out")}</div>`);
    return;
  }
  const signup = action === "signup";
  showDialog("account", signup ? "Create your account" : "Sign in", `<p>${signup ?
    "Save this workspace to an account so you can open it in another browser." :
    "Open the workspace saved to your account."}</p><form data-form="${action}"><div class="fields">
      <label class="field">Email<input type="email" name="email" autocomplete="email" required maxlength="254"></label>
      <label class="field">Password<input type="password" name="password" autocomplete="${signup ? "new-password" : "current-password"}" required minlength="8" maxlength="128"></label>
    </div><p class="form-error" role="alert"></p><div class="dialog-actions">
      ${button(signup ? "show-login" : "show-signup", signup ? "Sign in instead" : "Create an account")}
      <button class="button primary" type="submit">${signup ? "Create account" : "Sign in"}</button>
    </div></form>`);
}

function setTool(value) {
  canvas.classList.toggle("panning", value === "pan");
  for (const name of ["select", "pan"]) {
    const control = document.querySelector(`[data-action="${name}-tool"]`);
    control.classList.toggle("active", name === value);
    control.setAttribute("aria-pressed", String(name === value));
  }
}


async function copy(value) {
  if (navigator.clipboard && window.isSecureContext) {
    await navigator.clipboard.writeText(value);
  } else {
    const temp = document.createElement("textarea");
    temp.value = value;
    temp.style.position = "fixed";
    temp.style.opacity = "0.01";
    (dialog.open ? dialog : document.body).append(temp);
    temp.select();
    const copied = document.execCommand("copy");
    temp.remove();
    if (!copied) throw new Error("Clipboard unavailable in this browser.");
  }
}


async function showSavedPage(id, checkpoint, brief, select) {
  if (project?.id !== id || checkpoint.revision <= project.revision) return;
  if (checkpoint.revision > project.revision + 1) {
    if (dirty || saveTask) return;
    const latest = await api(`/projects/${id}`);
    if (project?.id !== id || dirty || saveTask || project.revision >= latest.project.revision) return;
    project = latest.project;
    projects.set(id, project);
    projectSync.remember(project);
    if (select || !activeScreen()) screenId = project.screens.find(page => page.id === checkpoint.page.id)?.id ?? project.screens[0]?.id;
    render();
    return;
  }
  project.brief = brief;
  project.revision = checkpoint.revision;
  project.updated = checkpoint.updated;
  const linked = new Map((checkpoint.linkedPages ?? []).map(page => [page.id, page]));
  project.screens = project.screens.map(page => linked.get(page.id) ?? page);
  project.screens.push(checkpoint.page);
  projectSync.remember(project);
  if (select || !screenId) {
    screenId = checkpoint.page.id;
    activeLayer = "";
  }
  render();
  if (dialogKind === "preview" && dialog.open) {
    $("preview-screen").add(new Option(checkpoint.page.name, checkpoint.page.id));
    syncPreviewToolbar($("preview-area"));
    const page = $("preview-area").querySelector("iframe")?.contentDocument;
    const current = project.screens.find(item => item.id === previewId);
    const position = current?.design.sourceRoutes?.indexOf(checkpoint.page.id);
    if (page && position >= 0) {
      const path = "#page-" + (position + 1);
      for (const link of page.querySelectorAll(`a[href="${path}"], area[href="${path}"], form[action="${path}"], [formaction="${path}"], a[href^="${path}#"], area[href^="${path}#"], form[action^="${path}#"], [formaction^="${path}#"]`)) {
        link.dataset.target = checkpoint.page.id;
      }
    }
  }
  if (select && !dialog.open) requestAnimationFrame(() => boardView.reveal());
}

async function submitBrief(event) {
  event.preventDefault();
  if (generating || !canDesign()) return;
  if (references.pending) return notify("Wait for the images to finish preparing.");
  const images = references.files;
  if (images.length && !prompt.value.trim()) prompt.value = imageOnlyBrief;
  if (images.length && !hasAI) {
    notify("Choose an AI model with image input for this reference.");
    await modelSettings();
    return;
  }
  const intent = briefIntent(prompt.value, activeScreen(), resumeFlow);
  const value = intent.prompt;
  if (!value) {
    prompt.focus();
    notify("Enter a design brief to get started.");
    return;
  }
  if (!project) {
    requireProjectDialog();
    return;
  }
  if (resumeFlow?.withImages && resumeFlow.prompt === value && !images.length) {
    notify("Reattach the original references to resume this flow, or change the brief to start a new one.");
    return;
  }
  const section = refineLayer && refineLayer.id === screenId && refineLayer.layer === activeLayer ? activeLayer : "";
  const flow = !section && intent.mode === "flow";
  const current = section || intent.mode === "refine" ? activeScreen() : null;
  const currentDesign = current ? JSON.stringify(current.design) : "";
  const target = project.id;
  const type = current ? frameType(current) : intent.device;
  const output = current ? surfaceOf(current) : intent.surface;
  refineLayer = undefined;
  if (intent.prompt !== prompt.value.trim()) prompt.value = intent.prompt;
  generating = true;
  function clearReferences() {
    if (project?.id === target && references.files === images) references.set();
    if (flow) sessionStorage.removeItem(pendingImageKey(target));
  }
  const heading = flow ? "Design a flow" : current ? (section ? "Refine a section" : "Refine a screen") : "Design a screen";
  const run = startGeneration(heading, `${project.name} · ${surfaceNames[output]} · ${type[0].toUpperCase() + type.slice(1)}`);
  $("generate-button").disabled = true;
  $("generate-button").querySelector("span").textContent = "Generating…";
  $("composer").setAttribute("aria-busy", "true");
  try {
    if (flow) {
      if (!await flush() || project?.id !== target) throw new Error("Save the open project before generating pages.");
      generatingProject = target;
      render();
      let created = 0;
      const startingScreen = screenId;
      const resuming = resumeFlow?.prompt === value;
      const pending = unfinishedFlows.get(target);
      const continuing = pending?.brief === value && pending.device === type && pending.surface === output && project.screens.some(page => page.id === pending.lastId);
      try { references.store(pendingImageKey(target)); } catch { notify("Keep this tab open to retain your image references."); }
      const drafted = await fetchGeneration("/generate/flow", { images, projectId: target, prompt: value, device: type, surface: output, research: researchRequest(target), progressive: true,
        ...(continuing ? { pageNames: pending.names } : {}) }, run, async checkpoint => {
        const follow = !screenId || (!resuming && screenId === startingScreen && !dialog.open);
        await showSavedPage(target, checkpoint, value, created === 0 && follow);
        created++;
        updateGeneration(run, `saved-${created}`, `${checkpoint.page.name} saved`, "Rendering on the canvas. The next page can now be designed.");
      });
      run.controller.signal.throwIfAborted();
      settleGeneration(run);
      generatingProject = undefined;
      if (drafted.checkpointed && project?.id === target && drafted.reviewIds) {
        reviewCanvas(drafted.reviewIds, project.screens, (detail, differences) => {
          if (project?.id !== target) return;
          const issues = differences.map(({ page, changes }) => page.name + " · " + changes.join(" · "));
          updateGeneration(run, "rendered", "Rendered styles", [detail, ...issues].join("\n"));
        });
      }
      if (drafted.checkpointed) {
        const screenCount = `${created} ${created === 1 ? "screen" : "screens"}`;
        if (drafted.remaining?.length) {
          finishGeneration(run, "error", "Partial", `${screenCount} saved this run`, `${drafted.warning} ${drafted.remaining.length} pages remaining. Use Resume flow to continue.`);
        } else {
          clearReferences();
          if (project?.id === target && prompt.value.trim() === value) prompt.value = "";
          finishGeneration(run, "done", "Complete", "Saved to the project", `${screenCount} created.`);
          notify(`${screenCount} created.`);
        }
        return;
      }
      if (project?.id !== target || !canEdit()) throw new Error("Reopen the editable project and run the brief again.");
      const screenCount = `${drafted.screens.length} ${drafted.screens.length === 1 ? "screen" : "screens"}`;
      updateGeneration(run, "canvas", `Adding ${screenCount} to the canvas`, drafted.screens.map(screen => screen.name).join(", "));
      edit(() => {
        project.brief = value;
        if (continuing) {
          const prior = project.screens.find(page => page.id === pending.lastId);
          if (prior && !prior.link) {
            prior.link = drafted.screens[0].id;
            prior.design.action ||= drafted.screens[0].name;
          }
        }
        project.screens = project.screens.concat(drafted.screens);
        screenId = drafted.screens[0].id;
        activeLayer = "";
      });
      requestAnimationFrame(() => boardView.reveal());
      if (drafted.remaining?.length) {
        unfinishedFlows.set(target, { brief: value, device: type, surface: output, names: drafted.remaining, lastId: drafted.screens.at(-1).id });
        const saved = await flush();
        const detail = `${drafted.warning} ${drafted.remaining.length} remaining. Use the same brief to continue in this tab.`;
        finishGeneration(run, "error", "Partial", saved ? `${screenCount} saved` : `${screenCount} on the canvas · save failed`, detail);
        return;
      }
      unfinishedFlows.delete(target);
      clearReferences();
      if (prompt.value.trim() === value) prompt.value = "";
      await saveGeneratedDesign(run, `${screenCount} created.`);
      return;
    }
    const reference = !current && activeScreen() && surfaceOf(activeScreen()) === output ? activeScreen() : null;
    if (reference && (!await flush() || project?.id !== target)) throw new Error("Save the reference screen before adding a related page.");
    const design = await fetchGeneration("/generate", {
      images, research: researchRequest(target),
      ...(reference ? { referenceId: reference.id } : {}),
      projectId: target,
      prompt: value,
      device: type,
      surface: output,
      ...(section ? { section } : {}),
      ...(current ? { current: current.design } : {})
    }, run);
    run.controller.signal.throwIfAborted();
    settleGeneration(run);
    if (project?.id !== target || !canEdit()) throw new Error("Reopen the editable project and run the brief again.");
    if (current) {
      const updated = project.screens.find(screen => screen.id === current.id);
      if (!updated || JSON.stringify(updated.design) !== currentDesign) {
        throw new Error("This screen changed during generation. Run the brief again to apply it to the current design.");
      }
      clearReferences();
      const reviewing = reviewProposal({ id: current.id, project: target, before: updated.design, design, brief: value, section, run });
      if (reviewing) finishGeneration(run, "review", "Ready for review", "Suggested changes prepared", "Review the proposal to apply the suggested changes.");
      else finishGeneration(run, "done", "Complete", "No changes suggested", "The proposal matches the selected design.");
    } else {
      const title = design.title?.replace(/\s+/g, " ").trim() || surfaceNames[output];
      const screen = newScreen(title, type, design, output);
      updateGeneration(run, "canvas", "Adding the screen to the canvas", screen.name);
      edit(() => {
        project.brief = value;
        if (reference && design.sourceHTML) linkAdditionalScreen(project.screens, reference.id, screen);
        project.screens.push(screen);
        screenId = screen.id;
        activeLayer = "";
      });
      requestAnimationFrame(() => boardView.reveal());
      if (prompt.value.trim() === value) prompt.value = "";
      clearReferences();
      await saveGeneratedDesign(run, "Screen added to the canvas.");
    }
  } catch (error) {
    if (run.controller.signal.aborted) finishGeneration(run, "stopped", "Stopped", "Generation stopped", "The brief is still available in the composer.");
    else {
      finishGeneration(run, "error", "Failed", "Generation could not finish", error.message);
      notify(error.message);
    }
  } finally {
    generating = false;
    if (flow) {
      generatingProject = undefined;
      if (project?.id === target) {
        render({boards: !project.screens.length});
        void restorePendingFlow(target);
        refreshDeferred();
      }
    } else if (resumeFlow) offerContinuation(resumeFlow);
    $("generate-button").disabled = !canDesign();
    syncBrief();
    $("composer").removeAttribute("aria-busy");
  }
}

async function saveGeneratedDesign(run, message) {
  updateGeneration(run, "save", "Saving the project", "Writing the updated design to the project.");
  if (await flush()) {
    finishGeneration(run, "done", "Complete", "Saved to the project", message);
    notify(message);
  } else {
    finishGeneration(run, "error", "Save failed", "The design is on the canvas", "The project didn’t save. Your changes are still open in this tab.");
  }
}

async function submitDialog(event) {
  const form = event.target.closest("form[data-form]");
  if (!form) return;
  event.preventDefault();
  const creatingProject = form.dataset.form === "new-project";
  if (creatingProject && selectingProject) return;
  const values = Object.fromEntries(new FormData(form));
  const error = form.querySelector(".form-error");
  error.textContent = "";
  const submit = form.querySelector('button[type="submit"]');
  submit.disabled = true;
  if (creatingProject) selectingProject = true;
  try {
    switch (form.dataset.form) {
      case "new-project": {
        const forDesign = dialogKind === "required-project";
        if (!await flush()) return;
        const name = String(values.name).trim();
        if (!name) throw new Error("Enter a project name.");
        const created = await api("/projects", "POST", { name });
        projects.set(created.id, created);
        projectRoles.set(created.id, "owner");
        if (dialog.open && dialog.contains(form)) finishProjectChoice(created, forDesign);
        return;
      }
      case "openrouter-settings": {
        values.imageLimit = Number(values.imageLimit || 0);
        setAIStatus(await api("/ai/openrouter", "PUT", values));
        if (dialog.open && dialog.contains(form)) finishModelSettings();
        notify("OpenRouter settings saved.");
        return;
      }
      case "rename-project": {
        const name = String(values.name).trim();
        if (!name) throw new Error("Enter a project name.");
        edit(() => { project.name = name; });
        break;
      }
      case "add-screen": {
        const name = String(values.name).trim();
        if (!name) throw new Error("Enter a screen name.");
        const source = values.source === "selected" ? activeScreen() : null;
        addScreen(newScreen(name, values.type, source?.design ?? blankDesign, source ? surfaceOf(source) : values.surface));
        if (values.source === "builder") { buildByHand(); return; }
        break;
      }
      case "content": {
        const screen = activeScreen();
        if (!values.name.trim()) throw new Error("Enter a screen name.");
        const items = values.items.split(/\r?\n/).map(item => item.trim()).filter(Boolean);
        edit(() => {
          screen.name = values.name.trim();
          Object.assign(screen.design, { brand: values.brand.trim(), heading: values.heading.trim(), description: values.description.trim(),
            label: values.label.trim(), image: values.image ?? screen.design.image, items });
        });
        break;
      }
      case "add-block":
        addBlock(values.kind);
        break;
      case "module-code": {
        const block = activeScreen()?.design.blocks?.find(item => item.id === activeLayer && item.kind === "html");
        if (!block || !canEdit()) throw new Error("Select an editable HTML and CSS section.");
        await api("/validate-module", "POST", { html: values.html, css: values.css });
        edit(() => Object.assign(block, { html: values.html, css: values.css }));
        break;
      }
      case "page-code": {
        const page = activeScreen();
        if (!page?.design.sourceHTML || !canEdit()) throw new Error("Select an editable page.");
        const sourceHTML = values.html.trim();
        await api("/validate-page", "POST", { html: sourceHTML });
        if (page !== activeScreen() || !canEdit()) throw new Error("The selected page changed. Reopen its source to edit it.");
        edit(() => Object.assign(page.design, { sourceHTML }));
        break;
      }
      case "grant": {
        await createEntry(values);
        return;
      }
      case "signup":
      case "login": {
        if (!await flush()) return;
        await fillWorkspace(await api(`/auth/${form.dataset.form}?summary=1`, "POST", values));
        notify(form.dataset.form === "signup" ? "Your account was created." : "Signed in.");
        if (inviteSecret()) {
          await joinInvite();
          return;
        }
        break;
      }
    }
    closeDialog();
  } catch (problem) {
    error.textContent = problem.message;
  } finally {
    if (creatingProject) selectingProject = false;
    submit.disabled = false;
  }
}

function editInspector(event) {
  const fieldNode = event.target.closest("[data-field]");
  const current = activeScreen();
  if (!fieldNode || !current || !canEdit()) return;
  const key = fieldNode.dataset.field;
  const name = key.replace(/^block-/, "");
  const target = key.startsWith("block-") ? current.design.blocks?.find(block => block.id === activeLayer) :
    ["width", "height", "link", "name"].includes(key) ? current : current.design;
  if (!target) return;
  let value = fieldNode.value;
  if (key === "name") {
    value = value.trim();
    if (!value) {
      fieldNode.value = current.name;
      return;
    }
  }
  if (name === "items") {
    value = value.split(/\r?\n/).map(item => item.trim()).filter(Boolean);
  }
  if (fieldNode.type === "number") {
    value = Math.round(Number(value));
    if (!fieldNode.value || !Number.isFinite(value) || value < Number(fieldNode.min) || value > Number(fieldNode.max)) {
      fieldNode.value = target[key];
      notify(`Enter a size between ${fieldNode.min} and ${fieldNode.max} pixels.`);
      return;
    }
  }
  if (key.startsWith("block-") && name === "title" && !value.trim()) {
    fieldNode.value = target[name];
    return;
  }
  if (target[name] === value) return;
  edit(() => {
    target[name] = value;
    if (name === "kind" && value !== "html") {
      delete target.html;
      delete target.css;
    }
  }, name === "kind");
  if (Object.hasOwn(colorNames, key)) fieldNode.parentElement.querySelector("code").textContent = value.toUpperCase();
  if (key === "width") {
    const heading = $("inspector-body").querySelector(".selection-head");
    heading.firstElementChild.outerHTML = icon(deviceIcon(current));
    heading.querySelector("small").textContent = `${surfaceNames[surfaceOf(current)]} · ${frameType(current)}`;
  }
}
async function handleAction(event) {
  const control = event.target.closest("button[data-action]");
  if (!control || control.disabled) return;
  const { action, id, field: targetField } = control.dataset;
  const screen = activeScreen();
  try {
    switch (action) {
      case "close":
        if (dialogKind === "model-settings") finishModelSettings();
        else closeDialog();
        break;
      case "projects": projectDialog(); break;
      case "access": await accessDialog(); break;
      case "activity": await activityDialog(); break;
      case "open-generation": sidebar.open("generation"); break;
      case "close-generation": sidebar.close(); break;
      case "continue-generation":
        if (resumeFlow && !generating && canEdit()) {
          prompt.value = resumeFlow.prompt;
          $("composer").requestSubmit();
        }
        break;
      case "stop-generation": stopGeneration(); break;
      case "review-generation":
        if (proposal) reviewProposal(proposal);
        break;
      case "discard-proposal":
        if (proposal) finishGeneration(proposal.run, "done", "Complete", "Original design kept", "The suggested changes were dismissed.");
        proposal = undefined;
        closeDialog();
        break;
      case "settings": settingsDialog(showDialog, renderBoards); break;
      case "research": await researchDialog(showDialog, project, aiStatus.provider==="openrouter" && !aiStatus.reconnect, canEdit()); break;
      case "model-settings": await modelSettings(); break;
      case "test-model": await testSelectedModel(); break;
      case "disconnect-model":
        setAIStatus(await api("/ai/openrouter", "DELETE"));
        await modelSettings();
        notify("OpenRouter disconnected.");
        break;
      case "invite-person": grantDialog("human"); break;
      case "grant-agent": grantDialog("agent"); break;
      case "copy-entry":
        await copy($("access-secret").value);
        notify("Copied to clipboard.");
        break;
      case "revoke-entry":
        await api(`/projects/${project.id}/access/${id}`, "DELETE", {});
        await accessDialog();
        notify("Access revoked.");
        break;
      case "accept-invite": await redeemInvite(); break;
      case "conflict": conflictDialog(); break;
      case "download-draft": download(JSON.stringify(project, null, 2), `${filename(project.name)}-draft.json`, "application/json"); break;
      case "load-latest": await loadLatest(); break;
      case "apply-proposal": await applyProposal(); break;
      case "new-project": projectNameDialog(true); break;
      case "rename-project": projectNameDialog(false); break;
      case "open-project": {
        if (selectingProject || !projects.has(id)) break;
        selectingProject = true;
        try {
          if (await flush() && dialog.open && dialog.contains(control)) {
            const opened = await fetchProject(id);
            if (dialog.open && dialog.contains(control)) finishProjectChoice(opened, false);
          }
        } finally {
          selectingProject = false;
        }
        break;
      }
      case "account": accountDialog(); break;
      case "show-login": accountDialog("login"); break;
      case "show-signup": accountDialog(); break;
      case "logout":
        if (!await flush()) break;
        await api("/auth/logout", "POST");
        sessionStorage.removeItem("spindle-home-draft");
        sessionStorage.removeItem("spindle-first-brief");
        prompt.value = "";
        clearGenerationActivity();
        await fillWorkspace(await api("/workspace?summary=1"));
        closeDialog();
        if (!project) requireProjectDialog();
        notify("Signed out.");
        break;
      case "new-manual": if (canEdit()) addScreenDialog(true); break;
      case "build-by-hand": buildByHand(); break;
      case "add-screen": addScreenDialog(); break;
      case "add-block": if (screen?.design.sourceHTML) buildByHand(); else addBlockDialog(); break;
      case "edit-module": moduleDialog(); break;
      case "edit-visually": if (screen?.design.sourceHTML && canEdit()) preview(screen.id, undefined, undefined, true); break;
      case "edit-page-source": pageSourceDialog(); break;
      case "sync-site": {
        if (!screen || !canEdit() || !await flush()) break;
        const target = project.id, revision = project.revision;
        const patch = await api(`/projects/${target}/website-layout`, "POST", { revision, screen: screen.id });
        if (project?.id !== target || revision !== project.revision || dirty || !canEdit()) break;
        const changes = Object.keys(patch).length;
        if (!changes) { notify("No header or footer changes to apply."); break; }
        edit(() => {
          for (const page of project.screens) if (patch[page.id]) page.design = patch[page.id];
        });
        notify(`Synced the first page’s layout to ${changes} ${changes === 1 ? "page" : "pages"}. Undo is available.`);
        break;
      }
      case "select-layer": selectLayer(id, true); break;
      case "select-source-layer": preview(screen.id, control.dataset.path); break;
      case "move-layer-up": moveLayer(-1); break;
      case "move-layer-down": moveLayer(1); break;
      case "remove-layer": removeLayer(); break;
      case "refine-layer":
        refineLayer = { id: screenId, layer: activeLayer };
        syncBrief();
        if (window.matchMedia("(max-width: 940px)").matches) setPanel("inspector", false);
        prompt.focus();
        break;
      case "select-screen": selectScreen(id, control.classList.contains("board")); break;
      case "previous-board":
      case "next-board": {
        const currentIndex = project.screens.findIndex(item => item.id === screenId);
        const target = project.screens[currentIndex + (action === "previous-board" ? -1 : 1)];
        if (target) selectScreen(target.id, false);
        break;
      }
      case "duplicate": {
        if (!screen) break;
        const copyName = `${screen.name} copy`;
        const next = newScreen(copyName, frameType(screen), screen.design, surfaceOf(screen));
        Object.assign(next, { width: screen.width, height: screen.height, link: screen.link ?? "" });
        addScreen(next);
        break;
      }
      case "edit-content": contentDialog(); break;
      case "remove-screen":
        if (screen) showDialog("remove-screen", "Remove screen?", `<p>${e(screen.name)} will be removed from this project. You can undo this while the project is open.</p><div class="dialog-actions">${button("edit-content", "Cancel")}${button("confirm-remove", "Remove screen", "trash", "primary")}</div>`);
        break;
      case "confirm-remove":
        if (!screen) break;
        edit(() => {
          project.screens = project.screens.filter(item => item.id !== screen.id)
            .map(item => item.link === screen.id ? { ...item, link: "" } : item);
          screenId = project.screens[0]?.id;
          activeLayer = "";
        });
        closeDialog();
        break;
      case "preview": preview(); break;
      case "share": await shareDialog(); break;
      case "enable-share": await shareDialog("enable"); break;
      case "rotate-share": await shareDialog("rotate"); break;
      case "disable-share": await shareDialog("disable"); break;
      case "copy-share":
        await copy($("share-url").value);
        notify("Preview link copied.");
        break;
      case "export": exportDialog(); break;
      case "download-frontend":
        control.disabled = true;
        try {
          if (!await flush()) break;
          await downloadFrontend(project);
          notify("Frontend project exported.");
        }
        finally { control.disabled = false; }
        break;
      case "copy-code":
        if (screen && await flush()) {
          await copy(await portableDocument(screen, pageRoutes(project), project.screens));
          notify("HTML copied.");
        }
        break;
      case "download-html":
        if (screen && await flush()) {
          download(await portableDocument(screen), `${filename(screen.name)}.html`, "text/html;charset=utf-8");
          notify("HTML exported.");
        }
        break;
      case "download-tokens":
        if (screen && await flush()) {
          download(tokenDocument(screen), "DESIGN.md", "text/markdown;charset=utf-8");
          notify("Design tokens exported.");
        }
        break;
      case "design-tab":
      case "code-tab":
        inspectorTab = action.split("-")[0];
        renderInspector();
        break;
      case "check-styles":
        if (screen) styleReviewDialog(project, screen, showDialog, id => {
          closeDialog();
          selectScreen(id, false);
        });
        break;
      case "design-system":
        if (screen?.design.sourceHTML) {
          pageSourceDialog();
          break;
        }
        inspectorTab = "design";
        setPanel("inspector", true);
        selectLayer("");
        (targetField ? $(`field-${targetField}`) : $("field-layout"))?.focus();
        break;
      case "undo": moveHistory(undo, redo); break;
      case "redo": moveHistory(redo, undo); break;
      case "shortcuts": shortcutsDialog(showDialog); break;
      case "select-tool": setTool("select"); break;
      case "pan-tool": setTool("pan"); break;
      case "zoom-out": changeZoom(1 / 1.18); break;
      case "zoom-in": changeZoom(1.18); break;
      case "fit": changeZoom(1); break;
      case "toggle-screens":
      case "toggle-inspector": setPanel(action.slice(7), control.getAttribute("aria-expanded") !== "true"); break;
      case "brief-help": {
        showDialog("brief-help", "Write a design brief", `<p>Describe who will use the frontend, what they need to do, and what each screen should show. Mention the visual style and any fields or interactions that matter.</p>
          <div class="fields"><p>List destinations after <b>Pages:</b> to set the page names and order. Use <b>Fields:</b> for form inputs or <b>Metrics:</b> for dashboard labels.</p>
          ${!hasAI ? "<p>The local layout builder uses these instructions. Connect a model provider for model-authored screens and HTML/CSS sections.</p>" : ""}</div>`);
        break;
      }
    }
  } catch (error) {
    if (dialogKind === "share" && action === "share") closeDialog();
    notify(error.message);
  }
}

function handleShortcut(event) {
  if (event.defaultPrevented || event.isComposing || dialog.open) return;
  if (projectShortcut(event, async () => {
    if (!canEdit()) return notify("Editing is unavailable for this project.");
    if (event.target.closest("#inspector-body")) event.target.blur();
    if (await flush()) notify("Project saved.");
  })) return;
  const typing = event.target.matches("input, textarea, select, [contenteditable]");
  if (typing) return;
  const key = event.key.toLowerCase();
  if (event.ctrlKey || event.metaKey) {
    if (key === "z" && project) {
      event.preventDefault();
      if (event.shiftKey) moveHistory(redo, undo);
      else moveHistory(undo, redo);
    }
    return;
  }
  const handlers = {
    "/": () => prompt.focus(),
    "?": () => shortcutsDialog(showDialog),
    v: () => setTool("select"),
    h: () => setTool("pan"),
    "0": () => changeZoom(1),
    "+": () => changeZoom(1.18),
    "=": () => changeZoom(1.18),
    "-": () => changeZoom(1 / 1.18)
  };
  if (Object.hasOwn(handlers, key)) {
    event.preventDefault();
    handlers[key]();
  }
}

document.querySelector(".inspector-tabs").addEventListener("keydown", event => {
  if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
  event.preventDefault();
  inspectorTab = event.key === "Home" ? "design" : event.key === "End" ? "code" : inspectorTab === "design" ? "code" : "design";
  renderInspector();
  $(`${inspectorTab}-tab`).focus();
});
dialog.addEventListener("submit", submitDialog);
dialog.addEventListener("cancel", event => {
  if (dialogKind === "required-project" || (dialogKind === "model-settings" && !project)) {
    event.preventDefault();
    if (dialogKind === "model-settings") requireProjectDialog();
  }
});
dialog.addEventListener("close", () => {
  if (dialog.open) return;
  dialogKind = "";
  dialog.replaceChildren();
  refreshDeferred();
});
document.addEventListener("click", handleAction);
document.addEventListener("keydown", handleShortcut);
$("inspector-body").addEventListener("change", editInspector);
$("composer").addEventListener("submit", submitBrief);
prompt.addEventListener("keydown", event => {
  if (event.key === "Enter" && !event.shiftKey && !event.isComposing) {
    event.preventDefault();
    $("composer").requestSubmit();
  }
});
prompt.addEventListener("input", syncBrief);
window.addEventListener("beforeunload", event => {
  if (!dirty && !saveTask) return;
  event.preventDefault();
  event.returnValue = "";
});
new ResizeObserver(sizeBoards).observe(canvas);
mountIcons();
try {
  const params = new URLSearchParams(location.search);
  const invite = inviteSecret();
  const startDesign = !invite && ["design", "blank"].includes(params.get("start"));
  const initialBrief = startDesign && params.get("start") === "design" ? sessionStorage.getItem("spindle-first-brief") : null;
  const requestedId = params.get("project");
  await fillWorkspace(await api("/workspace?summary=1"), !startDesign, requestedId);
  if (requestedId) {
    history.replaceState(history.state, "", "/studio");
    if (!project) notify("That project is no longer available.");
  }
  if (invite) await joinInvite();
  else {
    if (initialBrief !== null) { prompt.value = initialBrief; references.restore(homeImageKey); }
    if (startDesign || !project) requireProjectDialog();
  }
} catch (error) {
  render();
  setSaveStatus("Unavailable", "error");
  notify(error.message);
}
window.addEventListener("focus", () => { void refreshProject().catch(() => {}); });
function syncBrief() {
  const enabled = canDesign() || project?.id === generatingProject;
  prompt.disabled = !enabled;
  $("attach-image").disabled = !enabled;
  const section = refineLayer?.id === screenId && refineLayer?.layer === activeLayer && activeLayer;
  prompt.placeholder = !enabled ? "This project is view only." : section ? "Describe changes to this section…" :
    activeScreen() ? "Describe a new design or a change to this screen…" : "Describe a website, app or component…";
  const intent = briefIntent(prompt.value, activeScreen(), resumeFlow);
  if (!generating) $("generate-button").querySelector("span").textContent =
    resumeFlow && intent.prompt === resumeFlow.prompt ? "Resume flow" : section || intent.mode === "refine" ? "Refine" : "Design";
}

function renderLayers() {
  const screen = activeScreen();
  if (!screen) {
    $("layer-list").innerHTML = '<p class="panel-empty">Select a screen to see its layers.</p>';
    sidebar.refresh();
    return;
  }
  const layers = [{ id: "", label: "Screen settings" }, ...screenLayers(screen)];
  $("layer-list").innerHTML = layers.map(({ id, label }) =>
    `<button class="layer-row${activeLayer === id ? " active" : ""}${id ? " indent" : ""}" type="button" data-action="select-layer" data-id="${e(id)}" aria-pressed="${activeLayer === id}">${icon(id ? "layers" : "sliders")}<span>${e(label)}</span></button>`
  ).join("");
  if (screen.design.sourceHTML) {
    const nodes = sourceLayers(screen);
    $("layer-list").insertAdjacentHTML("beforeend", nodes.map(item =>
      `<button class="layer-row indent" type="button" data-action="select-source-layer" data-path="${e(item.path)}" title="Select in preview">${icon("layers")}<span>${e(item.label)}</span></button>`
    ).join(""));
  }
  sidebar.refresh();
}

function markLayer(frame, scroll = false) {
  const page = frame.contentDocument;
  if (!page?.body) return;
  const active = frame.closest(".board").dataset.id === screenId ? activeLayer : "";
  for (const node of page.querySelectorAll("[data-ide8flow-layer]")) {
    const selected = node.dataset.ide8flowLayer === active;
    node.style.outline = selected ? "3px solid #a084e9" : "";
    node.style.outlineOffset = selected ? "-3px" : "";
    if (selected && scroll) {
      const bounds = node.getBoundingClientRect();
      if (bounds.top >= frame.clientHeight || bounds.bottom <= 0) {
        frame.contentWindow.scrollTo({ top: frame.contentWindow.scrollY + bounds.top - 6, behavior: "instant" });
      }
    }
  }
}

function markAllLayers(scroll = false) {
  $("artboards").querySelectorAll("iframe").forEach(frame => markLayer(frame, scroll));
}

function selectLayer(id, scroll = false) {
  const screen = activeScreen();
  if (id && (!screen || !screenLayers(screen).some(layer => layer.id === id))) return;
  activeLayer = id;
  if (id) inspectorTab = "design";
  renderLayers();
  sidebar.reveal("layer-list");
  renderInspector();
  syncBrief();
  markAllLayers(scroll);
  if (scroll && window.matchMedia("(max-width: 940px)").matches) setPanel("inspector", true);
}

function layerProperties(screen) {
  const d = screen.design;
  const order = sectionOrder(d);
  const index = order.indexOf(activeLayer);
  const layer = screenLayers(screen).find(item => item.id === activeLayer);
  const picker = (name, title, list) => field(name, title, list.join("\n"), "textarea");
  let values;
  switch (activeLayer) {
    case "header":
    case "footer":
      values = field("brand", "Shared brand name", d.brand);
      break;
    case "intro":
      values = [
        field("title", "Headline", d.title, "textarea"),
        field("label", "Eyebrow", d.label, "text"),
        field("description", "Description", d.description, "textarea"),
        field("action", "Primary action", d.action),
        d.layout === "dashboard" ? picker("items", "Metrics, one per line", d.items) : d.layout === "form" ?
          picker("items", "Fields, one per line", d.items) : d.image !== "none" ?
            field("image", "Existing image", option(d.image, "Keep existing", d.image) + option("none", "Remove image", d.image), "select") : ""
      ].join("");
      break;
    case "content":
      values = field("heading", "Section heading", d.heading, "text");
      if (d.layout !== "dashboard") values += picker("items", "Items, one per line", d.items);
      break;
    default: {
      const block = d.blocks?.find(item => item.id === activeLayer);
      if (!block) return "";
      values = field("block-kind", "Section type", options(blockTypes, block.kind), "select");
      values += field("block-title", "Heading", block.title, "text");
      if (block.kind === "html") values += `<button class="action-text" type="button" data-action="edit-module">${icon("code")}Edit HTML and CSS</button>`;
      else values += field("block-text", "Text", block.text, "textarea");
      const listLabels = { features: "Features", form: "Field labels", table: "Column names" };
      if (listLabels[block.kind]) values += picker("block-items", `${listLabels[block.kind]}, one per line`, block.items ?? []);
    }
  }
  const controls = canEdit() && index >= 0 ? `<div class="layer-controls">
    <button type="button" class="icon-button layer-up" data-action="move-layer-up"${index < 1 ? " disabled" : ""} aria-label="Move section up" title="Move section up">${icon("down")}</button>
    <button type="button" class="icon-button" data-action="move-layer-down"${index + 1 >= order.length ? " disabled" : ""} aria-label="Move section down" title="Move section down">${icon("down")}</button>
    <button type="button" class="icon-button" data-action="remove-layer" aria-label="Remove section" title="Remove section">${icon("trash")}</button>
  </div>` : "";
  return `<section class="side-section layer-details">
    <div class="selection-head">${icon("layers")}<span><b>${e(layer?.label ?? "Section")}</b><small>${e(screen.name)}</small></span>${controls}</div>
    <div class="fields">${values}</div>
    ${canEdit() && index >= 0 ? `<button class="action-text" type="button" data-action="refine-layer">${icon("edit")}Refine this section</button>` : ""}
  </section>`;
}

function addBlockDialog() {
  const screen = activeScreen();
  if (!screen || !canEdit() || screen.design.sourceHTML) return;
  const order = sectionOrder(screen.design);
  const available = { ...blockTypes };
  if (!order.includes("intro")) available.intro = "Restore hero or overview";
  if (!order.includes("content")) available.content = "Restore collection or activity";
  showDialog("add-block", "Add a section", `<form data-form="add-block"><div class="fields">
    <label class="field">Section type<select name="kind">${options(available, "text")}</select></label></div>
    <p class="form-error" role="alert"></p>${dialogActions("Add section")}</form>`);
}

function moduleDialog() {
  if (!canEdit()) return;
  const block = activeScreen()?.design.blocks?.find(item => item.id === activeLayer && item.kind === "html");
  if (!block) return;
  showDialog("module-code", "Edit HTML and CSS", `<p>Use a fragment of HTML with closed tags. CSS selectors apply within this section.</p>
    <form data-form="module-code"><div class="fields">
    <label class="field">HTML<textarea class="module-source" name="html" rows="7" spellcheck="false">${e(block.html)}</textarea></label>
    <label class="field">CSS<textarea class="module-source" name="css" rows="6" spellcheck="false">${e(block.css)}</textarea></label>
    </div><p class="form-error" role="alert"></p>${dialogActions("Save HTML and CSS")}</form>`, "module-dialog");
}

function pageSourceDialog() {
  const source = activeScreen()?.design.sourceHTML;
  if (!source || !canEdit()) return;
  showDialog("page-code", "Edit page source", `<form data-form="page-code"><div class="fields">
    <label class="field">HTML and CSS<textarea class="module-source" name="html" rows="20" spellcheck="false" required>${e(source)}</textarea></label>
    </div><p class="form-error" role="alert"></p>${dialogActions("Save page source")}</form>`, "module-dialog");
}

function addBlock(kind) {
  const d = activeScreen().design;
  const builtIn = kind === "intro" || kind === "content";
  const id = builtIn ? kind : newScreenID();
  edit(() => {
    d.order = [...sectionOrder(d), id];
    if (!builtIn) d.blocks = [...(d.blocks ?? []), { id, kind, title: blockTypes[kind], text: "", items: [] }];
    activeLayer = id;
  });
}

function moveLayer(delta) {
  const d = activeScreen().design;
  const order = [...sectionOrder(d)];
  const index = order.indexOf(activeLayer);
  const position = index + delta;
  if (index < 0 || position < 0 || position >= order.length) return;
  [order[index], order[position]] = [order[position], order[index]];
  edit(() => { d.order = order; });
}

function removeLayer() {
  const d = activeScreen().design;
  const order = sectionOrder(d);
  if (!order.includes(activeLayer)) return;
  edit(() => {
    d.order = order.filter(id => id !== activeLayer);
    d.blocks = d.blocks?.filter(item => item.id !== activeLayer) ?? [];
    if (d.order.length === 0) {
      d.layout = "blank";
      delete d.order;
    }
    activeLayer = "";
  });
}
function inviteSecret() {
  return new URLSearchParams(location.hash.slice(1)).get("invite");
}

async function joinInvite() {
  if (!inviteSecret()) return;
  if (!accountEmail) {
    showDialog("invite", "Join a project", `<p>Sign in or create an account to accept your invitation.</p>
      <div class="dialog-actions">${button("show-signup", "Create account")}${button("show-login", "Sign in", "", "primary")}</div>`);
    return;
  }
  showDialog("invite", "Join a project", `<p>Accept this invitation using ${e(accountEmail)}.</p>
    <div class="dialog-actions">${button("close", "Cancel")}${button("accept-invite", "Join project", "users", "primary")}</div>`);
}

async function redeemInvite() {
  if (!await flush()) return;
  const joined = await api("/invitations/accept", "POST", { secret: inviteSecret() });
  history.replaceState(null, "", location.pathname + location.search);
  await fillWorkspace(await api("/workspace?summary=1"), true, joined.id);
  closeDialog();
  notify("You joined the project.");
}

function conflictDialog() {
  if (!project || dialogKind === "conflict") return;
  showDialog("conflict", "Review unsaved changes", `<p>The server has a newer revision or your access changed. Your edits are still in this browser. Download them before opening the latest workspace.</p>
    <div class="dialog-actions">${button("download-draft", "Download draft", "export")}
    ${button("load-latest", "Open latest", "", "primary")}</div>`);
}

function refreshDeferred() {
  if (project && deferredRevision > project.revision) void refreshProject().catch(() => {});
}

async function refreshProject(signal) {
  if (!project || document.hidden) return;
  if (refreshRunning) { checkAgain = true; return; }
  const { id, revision } = project;
  refreshRunning = true;
  try {
    const status = signal ?? await projectStatus(id);
    if (project?.id !== id) return;
    if (status.role !== role()) {
      projectRoles.set(id, status.role);
      if (status.role === "view") {
        if (project.id === generatingProject) stopGeneration();
        closeDialog();
        if (dirty) { saveConflict = true; conflictDialog(); }
      }
      render();
      notify(status.role === "view" ? "Your access changed to view only." : "Your project access changed.");
    }
    if (status.revision <= project.revision) return;
    deferredRevision = Math.max(deferredRevision, status.revision);
    if (dirty || saveTask || dialog.open || id === generatingProject) return;
    const latest = await api(`/projects/${id}`);
    if (project?.id !== id || dirty || saveTask || dialog.open || id === generatingProject || project.revision !== revision) return;
    projectRoles.set(id, latest.role);
    if (latest.project.revision > revision) {
      projects.set(id, latest.project);
      project = latest.project;
      projectSync.remember(project);
      if (!activeScreen()) screenId = project.screens[0]?.id;
      if (!activeScreen() || !screenLayers(activeScreen()).some(layer => layer.id === activeLayer)) activeLayer = "";
      undo.length = redo.length = 0;
      render();
      notify("Project updated by a collaborator.");
    }
  } catch (error) {
    if ([401, 404].includes(error.status) && project?.id === id) {
      if (project.id === generatingProject) stopGeneration();
      closeDialog();
      clearGenerationActivity();
      if (dirty || saveTask) {
        projectRoles.set(id, "view");
        saveConflict = true;
        conflictDialog();
      } else {
        prompt.value = "";
        await fillWorkspace(await api("/workspace?summary=1"));
        if (!project) requireProjectDialog();
      }
      notify("Your access to this project ended.");
    }
  } finally {
    refreshRunning = false;
    if (checkAgain) {
      checkAgain = false;
      void refreshProject().catch(() => {});
    }
  }
}

async function loadLatest() {
  const data = await api("/workspace?summary=1");
  dirty = false;
  saveConflict = false;
  $("conflict-button").hidden = true;
  await fillWorkspace(data);
  closeDialog();
  notify("Latest workspace loaded.");
}

function promptDiff(before, after) {
  if (after.sourceHTML) {
    return before.sourceHTML === after.sourceHTML ? [] : [{ label: "Page source", previous: "Current page", next: "Updated HTML and CSS" }];
  }
  const labels = {
    layout: "Layout", image: "Image", font: "Typeface", brand: "Brand",
    label: "Eyebrow", title: "Headline", description: "Description", action: "Primary action",
    heading: "Section heading", items: "Items", accent: "Accent", paper: "Background", ink: "Text color"
  };
  const show = value => Array.isArray(value) ? value.join(", ") : value || "(empty)";
  const rows = [];
  for (const [key, label] of Object.entries(labels)) {
    if (JSON.stringify(before[key]) !== JSON.stringify(after[key])) rows.push({ label, previous: show(before[key]), next: show(after[key]) });
  }
  for (const next of after.blocks ?? []) {
    const previous = before.blocks?.find(block => block.id === next.id);
    if (!previous) continue;
    for (const [key, label] of [["title", "Heading"], ["text", "Text"], ["items", "Items"], ["html", "HTML"], ["css", "CSS"]]) {
      if (JSON.stringify(previous[key] ?? "") !== JSON.stringify(next[key] ?? "")) rows.push({
        label: `${previous.title} · ${label}`, previous: show(previous[key]), next: show(next[key])
      });
    }
  }
  return rows;
}

function reviewProposal(change) {
  const rows = promptDiff(change.before, change.design);
  if (!rows.length) {
    notify("The brief produced no changes for this selection.");
    return false;
  }
  proposal = { ...change, before: structuredClone(change.before) };
  const summary = change.design.sourceHTML
    ? '<iframe class="proposal-preview" title="Proposed page" sandbox=""></iframe>'
    : `<dl class="proposal-list">${rows.map(row => `<div><dt>${e(row.label)}</dt><dd class="proposal-before">${e(row.previous)}</dd><dd class="proposal-after">${e(row.next)}</dd></div>`).join("")}</dl>`;
  showDialog("proposal", "Review suggested changes", `<p>${e(change.section ? "Only the selected section will change." : "Review the changes before applying them to the screen.")}</p>
    ${summary}
    <div class="dialog-actions">${button("discard-proposal", "Keep current")}${button("apply-proposal", "Apply changes", "check", "primary")}</div>`);
  if (change.design.sourceHTML) dialog.querySelector(".proposal-preview").srcdoc = previewDocument(change.design.sourceHTML);
  return true;
}

async function applyProposal() {
  if (!proposal || !canEdit()) return;
  const change = proposal;
  const target = project?.id === change.project ? project.screens.find(item => item.id === change.id) : null;
  if (!target || JSON.stringify(target.design) !== JSON.stringify(change.before)) {
    throw new Error("The screen changed. Run the brief again against the latest version.");
  }
  edit(() => {
    target.design = change.design;
    project.brief = change.brief;
  });
  if (prompt.value.trim() === change.brief) prompt.value = "";
  proposal = undefined;
  closeDialog();
  await saveGeneratedDesign(change.run, "Changes applied.");
}
function finishModelSettings() {
  if (!project) requireProjectDialog();
  else closeDialog();
}


async function modelSettings() {
  if (dialogKind === "required-project") {
    pendingProjectName = dialog.querySelector('input[name="name"]').value;
  }
  await openModelSettings(showDialog, button);
}
