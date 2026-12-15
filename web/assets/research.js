import { api } from "./studio-api.js";
import { escapeHTML as escape } from "./design.js";
import { download } from "./project-export.js";

const preference = "ide8flow-research";
const names = { auto: "Auto", deep: "Deep", off: "Off" };
const descriptions = {
  auto: "Search when a new brief needs design references. Reuse recent findings for similar work.",
  deep: "Run two searches covering interaction patterns, then color, typography and accessibility. Reuse matching deep research.",
  off: "Work from your brief, existing screens and skills. Skip new searches and saved web findings."
};
let refreshFor;

export function researchMode() {
  const mode = localStorage.getItem(preference);
  return Object.hasOwn(names, mode) ? mode : "auto";
}

export function researchRequest(projectId, selection = false) {
  const mode = researchMode();
  const refresh = !selection && mode !== "off" && refreshFor === projectId;
  if (refresh) refreshFor = undefined;
  return { mode, refresh };
}

export function setResearchMode(mode) {
  if (!Object.hasOwn(names, mode)) return;
  localStorage.setItem(preference, mode);
  if (mode === "off") refreshFor = undefined;
  updateResearchLabels();
}

export function updateResearchLabels() {
  const mode = researchMode();
  document.querySelectorAll("[data-research-mode]").forEach(item => item.textContent = names[mode]);
  const home = document.getElementById("home-research");
  if (home) home.value = mode;
}

export function researchLink(url) {
  try {
    const target = new URL(url);
    if (target.protocol !== "https:" || target.username || target.password) return;
    const link = document.createElement("a");
    link.href = target.href;
    link.className = "research-source";
    link.textContent = target.hostname.replace(/^www\./, "") + " ↗";
    link.title = target.href;
    link.setAttribute("aria-label", "Open source at " + target.hostname + target.pathname);
    link.target = "_blank";
    link.rel = "noreferrer noopener";
    return link;
  } catch { return; }
}

function renderNotes(container, notes) {
  const research = notes.research;
  container.replaceChildren();
  if (research) {
    const title = document.createElement("h3");
    title.textContent = research.topic + " · " + new Date(research.updated).toLocaleDateString();
    container.append(title);
    let markdown = "# Design research\n\n" + title.textContent + "\n";
    for (const finding of research.findings) {
      const item = document.createElement("section");
      item.innerHTML = `<strong>${escape(finding.topic)}</strong><p>${escape(finding.advice)}</p>`;
      markdown += "\n## " + finding.topic + "\n\n" + finding.advice + "\n";
      for (const source of finding.sources) {
        const link = researchLink(source);
        if (link) item.append(link);
        markdown += "\n- <" + source + ">";
      }
      markdown += "\n";
      container.append(item);
    }
    addDownload(container, "RESEARCH.md", markdown);
  } else {
    const note = document.createElement("p");
    note.textContent = "No web findings saved for this project yet.";
    container.append(note);
  }
  if (notes.design) {
    const details = document.createElement("details");
    details.innerHTML = "<summary>Design direction</summary><p></p>";
    details.querySelector("p").textContent = notes.design.replace(/^#+ /gm, "");
    container.append(details);
    addDownload(container, "DESIGN.md", notes.design);
  }
}

function addDownload(container, name, text) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "action-text";
  button.textContent = "Download " + name;
  button.onclick = () => download(text, name, "text/markdown");
  container.append(button);
}

export async function researchDialog(showDialog, project, connected, editable) {
  showDialog("research", "Design research", `
    <div class="research-options" role="group" aria-label="Web research mode">
      ${Object.entries(names).map(([key, label]) => `<button type="button" data-mode="${key}" aria-pressed="${researchMode()===key}">${label}</button>`).join("")}
    </div>
    <p id="research-description" aria-live="polite"></p>
    <p class="research-privacy">Search uses a general design topic and costs OpenRouter credits. Project names, raw briefs and page code stay out of search queries. The selected model still receives the brief for generation.</p>
    ${connected ? "" : '<button type="button" class="action-text" data-action="model-settings">Connect OpenRouter to search</button>'}
    ${editable && connected && project ? '<label class="setting-row research-refresh"><input type="checkbox" id="refresh-search">Refresh findings on the next design request</label>' : ""}
    <div class="research-notes" aria-live="polite"><p>Loading project notes…</p></div>
    <div class="dialog-actions"><button type="button" class="button primary" data-action="close">Done</button></div>
  `);
  const group = document.querySelector(".research-options");
  const notes = document.querySelector(".research-notes");
  const refresh = document.getElementById("refresh-search");
  function sync() {
    const mode = researchMode();
    document.getElementById("research-description").textContent = descriptions[mode];
    for (const option of group.children) option.setAttribute("aria-pressed", String(option.dataset.mode === mode));
    if (refresh) {
      refresh.disabled = mode === "off";
      refresh.checked = refreshFor === project.id;
    }
  }
  group.onclick = event => {
    if (!event.target.dataset.mode) return;
    setResearchMode(event.target.dataset.mode);
    sync();
  };
  if (refresh) refresh.onchange = () => { refreshFor = refresh.checked ? project.id : undefined; };
  sync();
  if (!project) { notes.textContent = "Choose a project to see its findings."; return; }
  try {
    const result = await api("/projects/" + project.id + "/notes");
    if (notes.isConnected) renderNotes(notes, result);
  } catch (error) { notes.textContent = error.message; }
}
