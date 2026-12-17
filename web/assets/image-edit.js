import { fileTypes, readImage } from "./image-input.js";

const fits = [["cover", "Crop to fill"], ["contain", "Fit inside"], ["fill", "Stretch"], ["none", "Actual size"], ["scale-down", "Scale down"]];
const positions = [
  ["50% 50%", "Center"], ["50% 0%", "Top"], ["50% 100%", "Bottom"], ["0% 50%", "Left"], ["100% 50%", "Right"],
  ["0% 0%", "Top left"], ["100% 0%", "Top right"], ["0% 100%", "Bottom left"], ["100% 100%", "Bottom right"]
];

function populate(select, entries, current) {
  if (!entries.some(([key]) => key === current)) select.add(new Option("Original", current));
  for (const [key, label] of entries) select.add(new Option(label, key));
  select.value = current;
}

function restore(node, snapshot, replaced = false) {
  for (const name of ["alt", "style", "srcset", "src", "data-ide8flow-art"]) {
    if (replaced && name !== "style" && name !== "alt") continue;
    const original = snapshot[name] ?? null;
    if (original === node.getAttribute(name)) continue;
    if (original === null) node.removeAttribute(name);
    else node.setAttribute(name, original);
  }
}

export function imageDraft(host, { target, doc }, live, changed) {
  host.innerHTML = `
    <label>Alt text<textarea rows="1" placeholder="Leave blank for a decorative image"></textarea></label>
    <div class="ve-row">
      <label>Image fit<select data-fit></select></label>
      <label>Focal point<select data-focus></select></label>
    </div>
    <div class="ve-row">
      <button type="button" class="button" data-replace>Replace image</button>
      <input type="file" hidden aria-label="Upload replacement" accept="${fileTypes}">
      <a class="button" data-download hidden>Download</a>
      <div class="ve-actions"><button type="button" class="button" data-ve-cancel>Cancel</button>
        <button class="button primary" type="submit" disabled>Apply</button></div>
    </div>
    <span role="status" class="image-error" hidden></span>`;
  const alt = host.querySelector("textarea");
  const fit = host.querySelector("[data-fit]");
  const position = host.querySelector("[data-focus]");
  const file = host.querySelector('[type="file"]');
  const replace = host.querySelector("[data-replace]");
  const download = host.querySelector("[data-download]");
  const apply = host.querySelector('[type="submit"]');
  const error = host.querySelector('[role="status"]');
  const snapshot = node => Object.fromEntries([...node.attributes].map(attr => [attr.name, attr.value]));
  const before = snapshot(live);
  const original = snapshot(target);
  const originalAlt = target.alt;
  const css = live.ownerDocument.defaultView.getComputedStyle(live);
  const originalFit = css.objectFit, originalPosition = css.objectPosition;
  populate(fit, fits, originalFit);
  populate(position, positions, originalPosition);
  alt.value = originalAlt;
  let replacement, cancelled = false, pending = false;
  function update(node, baseline) {
    restore(node, baseline, !!replacement);
    if (alt.value !== originalAlt) node.alt = alt.value;
    if (fit.value !== originalFit) node.style.objectFit = fit.value;
    if (position.value !== originalPosition) node.style.objectPosition = position.value;
    if (replacement) {
      node.removeAttribute("srcset");
      node.removeAttribute("data-ide8flow-art");
      if (node.getAttribute("src") !== replacement) node.src = replacement;
    }
  }
  function showDownload() {
    const src = replacement || original.src || "";
    const kind = /^data:image\/(jpeg|png|webp);base64,/.exec(src)?.[1];
    download.hidden = !kind;
    if (kind) {
      download.href = src;
      download.download = "artwork." + (kind === "jpeg" ? "jpg" : kind);
    }
  }
  showDownload();
  function preview() {
    update(live, before);
    apply.disabled = pending || (!replacement && alt.value === originalAlt && fit.value === originalFit && position.value === originalPosition);
    changed(live);
  }
  alt.oninput = fit.onchange = position.onchange = preview;
  // A picture element may have several responsive sources that would override a replacement.
  replace.hidden = target.parentElement?.localName === "picture";
  replace.onclick = () => file.click();
  file.onchange = async () => {
    if (!file.files.length) return;
    error.hidden = true;
    pending = replace.disabled = apply.disabled = true;
    try { replacement = await readImage(file.files[0], true); }
    catch (err) { error.textContent = err.message; error.hidden = false; }
    finally {
      file.value = "";
      pending = replace.disabled = false;
      if (!cancelled) {
        showDownload();
        preview();
      }
    }
  };
  return {
    live,
    changed: () => !apply.disabled,
    html() {
      update(target, original);
      return "<!doctype html>\n" + doc.documentElement.outerHTML;
    },
    cancel() {
      cancelled = true;
      restore(live, before);
    }
  };
}
