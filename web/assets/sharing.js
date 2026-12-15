import { api } from "./studio-api.js";
import { escapeHTML as e } from "./design.js";

export function createSharing({ current, activeScreen, isOpen, showDialog, button, flush }) {
  return async function shareDialog(action = "status") {
    const project = current();
    if (!project?.screens.length || !await flush()) return;
    if (action === "status") showDialog("share", "Share prototype", '<p role="status">Loading link…</p>');
    const result = await api(`/projects/${project.id}/share`, "POST", { action });
    if (current()?.id !== project.id || !isOpen("share")) return;
    if (result.needsReview) {
      showDialog("share", "Preview paused", `<p>The workspace content policy changed. Check this project to reactivate its existing preview link or turn the link off.</p>
        <div class="dialog-actions">${button("disable-share","Turn off link","","danger")}${button("enable-share","Check and reactivate","link","primary")}</div>`);
      return;
    }
    if (!result.token) {
      showDialog("share", "Share prototype", `<p>Create a read-only link to all screens in this project. Anyone with the link can see the current version and future updates.</p>
        <div class="dialog-actions">${button("enable-share", "Create link", "link", "primary")}</div>`);
      return;
    }
    const url = new URL(`/p/${result.token}`, location.origin);
    const options = project.screens.map(screen => `<option value="${e(screen.id)}"${activeScreen()?.id === screen.id ? " selected" : ""}>${e(screen.name)}</option>`).join("");
    showDialog("share", "Share prototype", `<p>Anyone with this link can view all screens. Choose where the preview opens.</p>
      <div class="fields">
        <label class="field">Starting screen<select id="share-start">${options}</select></label>
        <label class="field">Preview link<input readonly id="share-url" spellcheck="false"></label>
      </div>
      <div class="dialog-actions"><a class="button" id="open-share" target="_blank" rel="noopener noreferrer">Open preview</a>
        ${button("copy-share", "Copy link", "copy", "primary")}</div>
      <details class="share-access"><summary>Manage link</summary>
        <p>Replacing or turning off this link stops future access through the old link. People may keep copies they already saved.</p>
        <div class="dialog-actions">${button("disable-share", "Turn off link", "", "danger")}${button("rotate-share", "Replace link")}</div>
      </details>`);
    const picker = document.getElementById("share-start");
    function updateLink() {
      url.hash = "page/" + encodeURIComponent(picker.value);
      document.getElementById("share-url").value = url.href;
      document.getElementById("open-share").href = url.href;
    }
    picker.addEventListener("change", updateLink);
    updateLink();
  };
}
