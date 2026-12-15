import { icon } from "./icons.js";

export const viewportMenu = `<label>Width <select id="preview-width" aria-label="Preview width">
  <option value="">Design width</option><option value="390">Phone · 390</option>
  <option value="768">Tablet · 768</option><option value="1440">Desktop · 1440</option>
  <option value="fit">Fit window</option>
</select></label>`;

export function applyViewport(area) {
  const width = document.getElementById("preview-width").value;
  if (!width) return;
  const frame = area.querySelector("iframe");
  frame.style.width = width === "fit" ? "100%" : width + "px";
}

export function connectPreview(dialog, navigate) {
  const picker = dialog.querySelector("#preview-screen");
  const width = dialog.querySelector("#preview-width");
  const area = dialog.querySelector("#preview-area");
  const go = delta => {
    const next = picker.options[picker.selectedIndex + delta];
    if (next) navigate(next.value);
  };
  const controls = document.createElement("div");
  controls.className = "preview-navigation";
  controls.innerHTML = `<button type="button" class="icon-button" title="Previous screen" aria-label="Previous preview screen">${icon("chevron")}</button>
    <button type="button" class="icon-button" title="Next screen" aria-label="Next preview screen">${icon("chevron")}</button>`;
  picker.parentElement.after(controls);
  const [back, next] = controls.children;
  back.onclick = () => go(-1);
  next.onclick = () => go(1);
  picker.onchange = () => navigate(picker.value);
  width.onchange = () => {
    dialog.querySelector('[data-pick="clear"]')?.click();
    // Restore the intrinsic design width by rendering the current page.
    if (!width.value) navigate(picker.value);
    else applyViewport(area);
  };
}
export function syncPreviewToolbar(area) {
  const picker = document.getElementById("preview-screen");
  const controls = document.querySelector(".preview-navigation");
  controls.firstElementChild.disabled = picker.selectedIndex <= 0;
  controls.lastElementChild.disabled = picker.selectedIndex >= picker.options.length - 1;
  applyViewport(area);
}
