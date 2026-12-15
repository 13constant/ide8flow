import { mountIcons } from "./icons.js";
import { previewScreen } from "./design.js";
import { usesRemoteAssets } from "./preview-policy.js";

const title = document.getElementById("shared-title");
const picker = document.getElementById("shared-screen");
const area = document.getElementById("shared-content");
const switcher = document.getElementById("shared-switcher");
const assets = document.getElementById("shared-assets");
const token = location.pathname.split("/").filter(Boolean).at(-1);
const endpoint = "/api/share/" + encodeURIComponent(token);
let result, loading = false, revoked = false, loadAssets = false;
mountIcons();

function showLocation() {
  if (!result) return;
  const [route, section] = location.hash.slice(1).split("#");
  const target = result.screens.find(screen => "#" + route === "#page/" + encodeURIComponent(screen.id)) ?? result.screens[0];
  picker.value = target.id;
  assets.hidden = loadAssets || !usesRemoteAssets(target.design.sourceHTML);
  previewScreen(area, target, openPage, result.screens, loadAssets, section);
}

function openPage(id, section) {
  location.hash = "page/" + encodeURIComponent(id) + (section ? "#" + section : "");
}

function unavailable(message) {
  result = null;
  title.textContent = "Shared preview";
  document.title = "ide8flow — Shared preview";
  picker.replaceChildren();
  switcher.hidden = assets.hidden = true;
  const alert = document.createElement("p");
  alert.setAttribute("role", "alert");
  alert.textContent = message;
  area.replaceChildren(alert);
}

async function refresh() {
  if (revoked || loading || document.hidden) return;
  loading = true;
  try {
    if (result) {
      const check = await fetch(endpoint, { method: "HEAD", credentials: "omit", cache: "no-store" });
      if (check.status === 404) {
        revoked = true;
        return unavailable("This preview is no longer shared.");
      }
      if (!check.ok) throw new Error();
      if (check.headers.get("X-Project-Revision") === String(result.revision)) return;
    }
    const response = await fetch(endpoint, { credentials: "omit", cache: "no-store" });
    if (response.status === 404) {
      revoked = true;
      return unavailable("This preview is unavailable. Its link may have been turned off.");
    }
    if (!response.ok) throw new Error();
    result = await response.json();
    if (!result.screens.length) return unavailable("This project has no screens to preview.");
    title.textContent = result.name;
    document.title = result.name + " — ide8flow";
    picker.replaceChildren(...result.screens.map(screen => new Option(screen.name, screen.id)));
    switcher.hidden = result.screens.length === 1;
    showLocation();
  } catch {
    unavailable("Unable to check this preview. Retrying automatically…");
  } finally { loading = false; }
}

picker.addEventListener("change", () => openPage(picker.value));
document.getElementById("load-assets").addEventListener("click", () => {
  loadAssets = true;
  showLocation();
});
window.addEventListener("hashchange", showLocation);
window.addEventListener("pageshow", refresh);
document.addEventListener("visibilitychange", refresh);
setInterval(refresh, 5000);
