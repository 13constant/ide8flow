import { api } from "./studio-api.js";
import { icon } from "./icons.js";
import { escapeHTML as e } from "./design.js";

export function createCollaboration({ current, role, dialog, showDialog, isOpen, button, dialogActions, notify }) {
  async function accessDialog() {
    if (role() !== "owner") return;
    const id = current().id;
    showDialog("access", "Project access", '<p role="status">Loading access…</p>');
    const entries = await api(`/projects/${id}/access`);
    if (!isOpen("access") || current()?.id !== id) return;
    const list = entries.map(item => `<li class="access-row">
      ${icon(item.kind === "agent" ? "code" : "users")}<div><strong>${e(item.label)}</strong><small>${item.kind === "agent" ? "Agent" : "Human"} · ${e(item.status)}${item.status === "pending" || item.kind === "agent" ? " · " + new Date(item.expires).toLocaleDateString() : ""}</small></div>
      ${item.status === "expired" ? "" : `<select data-permission="${e(item.id)}" aria-label="Access for ${e(item.label)}"><option value="view"${item.permission === "view" ? " selected" : ""}>View</option><option value="edit"${item.permission === "edit" ? " selected" : ""}>Edit</option></select>`}
      <button type="button" class="button subtle" data-action="revoke-entry" data-id="${e(item.id)}" aria-label="Revoke access for ${e(item.label)}">Revoke</button></li>`).join("");
    showDialog("access", "Project access", `<p>Invite a teammate or give an agent access to ${e(current().name)}.</p>
      <ul class="access-list">${list || '<li class="access-empty">Only you have access.</li>'}</ul>
      <div class="dialog-actions access-actions"><a class="button" href="/api/projects/${e(id)}/agent-kit">${icon("export")}Download agent kit</a>
        ${button("activity", "Activity", "history")}
        ${button("invite-person", "Invite a teammate", "users")}
        ${button("grant-agent", "Create agent key", "code", "primary")}
      </div>`);
    for (const select of dialog.querySelectorAll("[data-permission]")) {
      select.addEventListener("change", async () => {
        select.disabled = true;
        try {
          await api(`/projects/${id}/access/${select.dataset.permission}`, "PATCH", { permission: select.value });
          if (isOpen("access") && current()?.id === id) await accessDialog();
          notify("Permission updated.");
        } catch (err) {
          select.value = entries.find(item => item.id === select.dataset.permission).permission;
          select.disabled = false;
          notify(err.message);
        }
      });
    }
  }

  function grantDialog(kind) {
    const agent = kind === "agent";
    showDialog("grant", agent ? "Create an agent key" : "Invite a teammate", `
      <p>${agent ? "The key works on this project for 30 days. You can revoke it at any time." : "The invitation works once and expires in seven days. The recipient signs in to accept it."}</p>
      <form data-form="grant">
        <input type="hidden" name="kind" value="${kind}">
        <div class="fields">
          <label class="field">${agent ? "Agent name" : "Invite label"}<input name="label" placeholder="${agent ? "e.g. Design assistant" : "e.g. Product designer"}" maxlength="64" required></label>
          <label class="field"><span id="grant-permission-label">Access</span><select name="permission" aria-labelledby="grant-permission-label"><option value="view">Can view</option><option value="edit">${agent ? "Can add and edit" : "Can edit"}</option></select></label>
        </div><p class="form-error" role="alert"></p>${dialogActions(agent ? "Create key" : "Create invitation", "access")}
      </form>`);
    dialog.querySelector('input[name="label"]').focus();
  }

  async function createEntry(values) {
    const created = await api(`/projects/${current().id}/access`, "POST", values);
    const agent = created.kind === "agent";
    const credential = agent ? created.secret : `${location.origin}/studio#invite=${created.secret}`;
    showDialog("credential", agent ? "Agent key created" : "Invitation ready", `
      <p>${agent ? "Copy this key now. The full key is shown once." : "Send this one-time link to the person you want to invite."}</p>
      <div class="fields"><label class="field">${agent ? "Project key" : "Invitation link"}<input id="access-secret" value="${e(credential)}" readonly></label></div>
      ${agent ? `<div class="agent-endpoint"><span>Read project</span><code>GET ${e(location.origin)}/api/agent/project</code><span>Send the key as a bearer token. The agent kit in Project access contains setup instructions and skills.</span></div>` : ""}
      <div class="dialog-actions">${button("access", "Done")}${button("copy-entry", agent ? "Copy key" : "Copy invitation", "copy", "primary")}</div>`);
  }

  async function activityDialog() {
    if (!current()) return;
    const id = current().id;
    showDialog("activity", "Activity", '<p role="status">Loading history…</p>');
    const changes = await api(`/projects/${id}/activity`);
    if (!isOpen("activity") || current()?.id !== id) return;
    const time = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" });
    const list = changes.map(entry => `<li class="activity-row">${icon(entry.source === "agent" ? "code" : "edit")}
      <div><strong>${e(entry.summary)}</strong><small>${e(entry.actor)} · ${entry.source === "agent" ? "Agent" : "Human"} · Revision ${entry.revision}</small>
      <small>${e(time.format(new Date(entry.at)))}</small></div></li>`).join("");
    showDialog("activity", "Activity", changes.length ? `<ul class="access-list">${list}</ul>` : '<p>No changes have been recorded yet.</p>');
  }

  return { accessDialog, grantDialog, createEntry, activityDialog };
}
