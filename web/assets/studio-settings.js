import { api } from "./studio-api.js";
import { updateResearchLabels } from "./research.js";
import { icon } from "./icons.js";
import { escapeHTML as e } from "./design.js";

const gridKey = "ide8flow-grid";
const remoteKey = "ide8flow-remote-assets";
export function applyPreferences() {
  document.body.classList.toggle("hide-grid", localStorage.getItem(gridKey) === "off");
}

export function settingsDialog(showDialog, renderBoards) {
  const status = document.getElementById("generator-status").textContent.trim();
  showDialog("settings", "Settings", `
    <button type="button" data-action="model-settings" class="dialog-option">${icon("sliders")}
      <span>AI model · OpenRouter<small>${e(status)}</small></span>${icon("chevron")}</button>
    <button type="button" data-action="research" class="dialog-option">${icon("search")}
      <span>Design research · <span data-research-mode></span><small>Search preferences, cited findings and project notes</small></span>${icon("chevron")}</button>
    <div class="setting-row"><span>Content safety<small id="safety-status">Checking workspace policy…</small></span></div>
    <label class="setting-row"><input type="checkbox" id="pref-grid" ${localStorage.getItem(gridKey) !== "off" ? "checked" : ""}>
      <span>Show canvas grid</span></label>
    <label class="setting-row"><input type="checkbox" id="pref-assets" ${localStorage.getItem(remoteKey) === "true" ? "checked" : ""}>
      <span>Load external assets in Studio<small>Allow HTTPS images, fonts and styles from other hosts. These requests reveal your IP address to those hosts.</small></span></label>
    <div class="setting-row"><span>Sidebar widths</span><button type="button" class="button subtle" id="reset-sidebar">Reset to default</button></div>
    <button type="button" class="dialog-option" data-action="shortcuts">${icon("help")}Keyboard shortcuts</button>
    <p class="model-note">Display preferences are saved in this browser. <a href="/privacy" target="_blank" rel="noopener">Privacy</a> · <a href="/terms" target="_blank" rel="noopener">Terms</a></p>`);
  updateResearchLabels();
  const safety = document.getElementById("safety-status");
  api("/safety").then(status => {
    safety.textContent = (status.moderated ? "Local checks and OpenAI moderation." : "Local checks enabled.") +
      (status.strict ? " Strong language is filtered." : " Ordinary profanity is allowed.") + " Managed by the workspace operator.";
  }).catch(() => { safety.textContent = "Could not load the workspace policy."; });
  document.getElementById("pref-grid").onchange = event => {
    localStorage.setItem(gridKey, event.target.checked ? "on" : "off");
    applyPreferences();
  };
  document.getElementById("pref-assets").onchange = event => {
    localStorage.setItem(remoteKey, String(event.target.checked));
    renderBoards();
  };
  document.getElementById("reset-sidebar").onclick = event => {
    for (const id of ["sidebar-resize", "inspector-resize"]) document.getElementById(id).dispatchEvent(new Event("reset-width"));
    event.currentTarget.textContent = "Default restored";
  };
}
