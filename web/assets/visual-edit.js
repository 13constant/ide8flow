import { imageDraft } from "./image-edit.js";

// Keep the preview and the parsed source separate. Only allow the properties
// below to cross into source, never sandbox attributes or runtime link data.
const metrics = [
  ["font-size", "Size"], ["padding", "Padding"], ["border-radius", "Radius"]
];
const colors = [["color", "Text color"], ["background-color", "Fill"]];
const fontWeights = [[300,"Light"],[400,"Regular"],[500,"Medium"],[600,"Semibold"],[700,"Bold"],[800,"Extra bold"],[900,"Black"]];

function hexColor(value) {
  const channels = value.match(/^rgba?\((\d+),\s*(\d+),\s*(\d+)/);
  if (!channels) return "#000000";
  return "#" + channels.slice(1).map(c => Number(c).toString(16).padStart(2,"0")).join("");
}

function textIndex(node) {
  const text = Array.from(node.childNodes).filter(child => child.nodeType === 3 && child.data.trim());
  return text.length === 1 ? Array.from(node.childNodes).indexOf(text[0]) : -1;
}

function canStyle(target) {
  return target?.namespaceURI === "http://www.w3.org/1999/xhtml" &&
    !["script","style","template","noscript","iframe","object","embed"].includes(target.localName);
}

function wrapWord(part) {
  const word = part.startContainer.ownerDocument.createElement("span");
  part.surroundContents(word);
  return word;
}

function numberControl([prop, label], css) {
  const value = css.getPropertyValue(prop).trim();
  const px = /^\d+(?:\.\d+)?px$/.test(value) ? String(Math.round(parseFloat(value)*10)/10) : "";
  return `<label><span>${label}</span><span class="ve-size"><input aria-label="${label}" type="number" step="any" min="${prop === "font-size" ? 1 : 0}" placeholder="Mixed" data-style="${prop}" value="${px}"><small>px</small></span></label>`;
}

function colorControl([prop, label], css) {
  const value = css.getPropertyValue(prop);
  const transparent = value === "rgba(0, 0, 0, 0)";
  const hex = hexColor(value);
  return `<label><span>${label}</span><span class="ve-color"><input type="color" data-style="${prop}" aria-label="${label}" value="${hex}"><code>${transparent ? "None" : hex.toUpperCase()}</code></span></label>`;
}

export function visualDraft(host, part, selected, range, changed) {
  const { doc, target, sourceRange } = part;
  if (!canStyle(target)) throw new Error("Select a text or layout element. For artwork, try its parent.");
  if (!range && target.localName === "img") return imageDraft(host, part, selected, changed);
  if (range && (range.startContainer.nodeType !== 3 || range.startContainer !== range.endContainer)) {
    throw new Error("Select text within one element, or use Select parent.");
  }
  const css = selected.ownerDocument.defaultView.getComputedStyle(selected);
  const weight = Number(css.fontWeight);
  const weights = fontWeights.some(([n]) => n === weight) ? fontWeights : [[weight,weight], ...fontWeights];
  const index = range ? 0 : textIndex(target);
  const editable = index >= 0 && !["select","option","textarea","title"].includes(target.localName);
  const fields = range ? metrics.slice(0,1) : metrics;
  host.innerHTML = `${editable ? '<label class="ve-copy"><span>Text</span><textarea aria-label="Selected text" rows="2" spellcheck="true"></textarea></label>' : ""}
    <div class="ve-row">
      ${fields.map(item => numberControl(item, css)).join("")}
      <label class="ve-weight"><span>Weight</span><select data-style="font-weight" aria-label="Weight">
        ${weights.map(([n,label]) => '<option value="'+n+'"'+(n === weight ? ' selected' : '')+'>'+label+'</option>').join("")}
      </select></label>
    </div>
    <div class="ve-row ve-paint">
      ${colors.map(item => colorControl(item, css)).join("")}
      <div class="ve-actions"><button type="button" class="button" data-ve-cancel>Cancel</button><button class="button primary" type="submit" disabled>Apply</button></div>
    </div>`;

  const text = host.querySelector("textarea");
  const apply = host.querySelector('[type="submit"]');
  const originalStyle = selected.getAttribute("style");
  const targetStyle = target.getAttribute("style");
  const savedChildren = range ? [...selected.childNodes] : [];
  const originalNode = range?.startContainer;
  const originalData = originalNode?.data;
  const offsets = range && [range.startOffset, range.endOffset];
  const value = range ? range.toString() : (editable ? target.childNodes[index].data : "");
  if (text) text.value = value;
  const baseline = new Map([...host.querySelectorAll("[data-style]")].map(el => [el, el.value]));
  const source = range ? wrapWord(sourceRange) : target;
  const live = range ? wrapWord(range.cloneRange()) : selected;
  const styles = new Map();
  const originalCopy = text?.value;
  const restoreStyle = node => {
    if (range || originalStyle === null) node.removeAttribute("style");
    else node.setAttribute("style", originalStyle);
  };
  function update(event) {
    const el = event.target;
    if (baseline.has(el)) {
      const key = el.dataset.style;
      if (el.value === "" || (el.type !== "color" && el.value === baseline.get(el))) styles.delete(key);
      else if (el.validity.valid) styles.set(key, el.value + (el.type === "number" ? "px" : ""));
      if (el.type === "color") el.nextElementSibling.textContent = el.value.toUpperCase();
    }
    restoreStyle(live);
    for (const [name, setting] of styles) live.style.setProperty(name, setting);
    if (text) live.childNodes[index].data = text.value;
    apply.disabled = (!styles.size && (!text || text.value === originalCopy)) ||
      [...baseline.keys()].some(field => !field.validity.valid);
    changed(live);
  }
  host.oninput = update;
  host.onchange = update;
  return {
    live,
    changed: () => !apply.disabled,
    html() {
      if (range) source.removeAttribute("style");
      else if (targetStyle === null) source.removeAttribute("style");
      else source.setAttribute("style",targetStyle);
      if (text) source.childNodes[index].data = text.value;
      for (const [name, setting] of styles) source.style.setProperty(name, setting);
      // A word-only copy change needs no permanent wrapper in the HTML.
      const result = doc.cloneNode(true);
      if (range && !styles.size) {
        const indices = [];
        for (let node = source; node !== doc.body; node = node.parentNode) {
          indices.unshift(Array.prototype.indexOf.call(node.parentNode.childNodes, node));
        }
        const span = indices.reduce((node,i) => node.childNodes[i],result.body);
        span.replaceWith(...span.childNodes);
      }
      return "<!doctype html>\n" + result.documentElement.outerHTML;
    },
    cancel() {
      host.oninput = host.onchange = null;
      if (range) {
        originalNode.data = originalData;
        selected.replaceChildren(...savedChildren);
        range.setStart(originalNode,offsets[0]);
        range.setEnd(originalNode,offsets[1]);
      } else {
        restoreStyle(selected);
        if (text) selected.childNodes[index].data = value;
      }
    }
  };
}
