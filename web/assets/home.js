import { briefImages, homeImageKey, imageOnlyBrief } from "./image-input.js";
import { setResearchMode, updateResearchLabels } from "./research.js";
import { icon, mountIcons } from "./icons.js";
import { api } from "./studio-api.js";

mountIcons();
const $ = id => document.getElementById(id);
updateResearchLabels();
$("home-research").onchange = event => setResearchMode(event.target.value);
const brief = $("home-brief");
const pages = $("page-names");
const status = $("brief-status");
const draftKey = "spindle-home-draft";
const handoffKey = "spindle-first-brief";

function showPages(visible) {
  $("page-options").hidden = !visible;
  $("add-pages").setAttribute("aria-expanded", String(visible));
}

function saveDraft() {
  const draft = { brief: brief.value, pages: pages.value };
  try {
    if (draft.brief || draft.pages) sessionStorage.setItem(draftKey, JSON.stringify(draft));
    else sessionStorage.removeItem(draftKey);
    status.textContent = draft.brief || draft.pages ? "Draft saved in this tab" : "";
  } catch {
    status.textContent = "Draft could not be saved in this tab.";
  }
}

function restoreDraft() {
  try {
    const draft = JSON.parse(sessionStorage.getItem(draftKey) || "{}");
    brief.value = draft.brief || "";
    pages.value = draft.pages || "";
    showPages(!!pages.value);
    status.textContent = brief.value || pages.value ? "Draft saved in this tab" : "";
  } catch {
    status.textContent = "Draft storage unavailable.";
  }
}

$("add-pages").addEventListener("click", () => {
  showPages(true);
  pages.focus();
});
$("remove-pages").addEventListener("click", () => {
  pages.value = "";
  showPages(false);
  saveDraft();
  brief.focus();
});
$("import-brief").addEventListener("click", () => $("import-file").click());
$("import-file").addEventListener("change", async event => {
  const file = event.target.files[0];
  if (!file) return;
  event.target.value = "";
  if (!/\.(md|markdown|txt)$/i.test(file.name)) {
    status.textContent = "Choose a text or Markdown file.";
    return;
  }
  try {
    const text = (await file.text()).trim();
    if (!text) {
      status.textContent = "The selected file is empty.";
      return;
    }
    brief.value = [brief.value.trimEnd(), text].filter(Boolean).join("\n\n");
    saveDraft();
    brief.focus();
    brief.scrollTop = brief.scrollHeight;
  } catch {
    status.textContent = "Could not read this file. Paste the brief instead.";
  }
});

const form = $("first-brief");
const images = briefImages(form);
form.addEventListener("input", saveDraft);
form.addEventListener("keydown", event => {
  if ((event.ctrlKey || event.metaKey) && event.key === "Enter" && !event.isComposing) {
    event.preventDefault();
    form.requestSubmit();
  }
});
form.addEventListener("submit", event => {
  if (images.pending) { event.preventDefault(); status.textContent = "Wait for the images to finish preparing."; return; }
  const names = pages.value.split(",").map(name => name.trim()).filter(Boolean);
  const text = [brief.value.trim() || (images.files.length ? imageOnlyBrief : ""), names.length ? "Pages: " + names.join(", ") : ""].filter(Boolean).join("\n");
  try {
    images.store(homeImageKey);
    sessionStorage.setItem(handoffKey, text);
  } catch {
    event.preventDefault();
    status.textContent = "Could not transfer the brief. Copy it into Studio.";
  }
});

let projects = [];
let expanded = false;
const find = $("find-project");
const show = $("show-projects");
function renderProjects() {
  const query = find.value.trim().toLowerCase();
  const matches = projects.filter(item => item.name.toLowerCase().includes(query));
  const list = $("project-list");
  list.replaceChildren();
  const visible = expanded || query ? matches : matches.slice(0, 4);
  for (const item of visible) {
    const link = document.createElement("a");
    link.href = "/studio?project=" + encodeURIComponent(item.id);
    link.innerHTML = icon("folder") + "<strong></strong><span></span><time></time>" + icon("arrowUpRight");
    link.querySelector("strong").textContent = item.name;
    link.querySelector("span").textContent = item.screens + (item.screens === 1 ? " screen" : " screens");
    const date = new Date(item.updated);
    const time = link.querySelector("time");
    time.dateTime = item.updated;
    time.title = date.toLocaleString();
    time.textContent = date.toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" });
    list.append(link);
  }
  if (!matches.length) list.textContent = "No matching projects.";
  show.hidden = !!query || matches.length <= 4;
  show.textContent = expanded ? "Show fewer" : "View all projects (" + matches.length + ")";
}
find.addEventListener("input", renderProjects);
show.addEventListener("click", () => {
  expanded = !expanded;
  renderProjects();
});
window.addEventListener("pageshow", async () => {
  updateResearchLabels();
  restoreDraft();
  try {
    projects = await api("/projects");
    renderProjects();
    document.querySelector(".projects").hidden = !projects.length;
  } catch {
    document.querySelector(".projects").hidden = true;
    status.textContent = "Recent projects are unavailable.";
  }
});

const request = $("example-request");
request.textContent = "curl -H 'Authorization: Bearer YOUR_PROJECT_KEY' " + location.origin + "/api/agent/project";
$("copy-example").addEventListener("click", async () => {
  try {
    await navigator.clipboard.writeText(request.textContent);
    $("copy-status").textContent = "Request copied.";
  } catch {
    window.getSelection().selectAllChildren(request);
    $("copy-status").textContent = "Request selected.";
  }
});
