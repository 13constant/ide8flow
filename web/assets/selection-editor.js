import { imageInput } from "./image-input.js";
import { icon } from "./icons.js";
import { visualDraft } from "./visual-edit.js";

// Map the preview back to its original source. Never save runtime navigation
// attributes, focus styles or any other changes made by the preview itself.
function pathOf(node) {
  const path = [];
  while (node && node !== node.ownerDocument.body) {
    const parent = node.parentNode;
    if (!parent) return null;
    path.unshift(Array.prototype.indexOf.call(parent.childNodes, node));
    node = parent;
  }
  return path;
}

function resolve(doc, path) {
  return path?.reduce((node, index) => node?.childNodes[index], doc.body);
}

export function sourceLayers(screen) {
  if (!screen?.design.sourceHTML) return [];
  const doc = new DOMParser().parseFromString(screen.design.sourceHTML, "text/html");
  return Array.from(doc.body.querySelectorAll("header, nav, main, section, article, aside, form, footer"), node => {
    const name = node.getAttribute("aria-label") || node.querySelector("h1,h2,h3,legend")?.textContent?.trim() || node.id;
    const tag = node.localName;
    return { path: pathOf(node).join("."), label: name || tag[0].toUpperCase() + tag.slice(1) };
  });
}

function selectionData(screen, element, range) {
  const doc = new DOMParser().parseFromString(screen.design.sourceHTML, "text/html");
  const target = resolve(doc,pathOf(element));
  if (!target || target.localName !== element.localName) return;
  const part = doc.createRange();
  if (range) {
    const start = resolve(doc,pathOf(range.startContainer));
    const end = resolve(doc,pathOf(range.endContainer));
    if (!start || !end) return;
    part.setStart(start, range.startOffset);
    part.setEnd(end, range.endOffset);
    if (part.toString() !== range.toString()) return;
  } else part.selectNode(target);
  const copy = doc.createElement("div");
  copy.append(part.cloneContents());
  const selection = {
    kind: range ? "text" : "element",
    html: copy.innerHTML,
    context: `${screen.name} · ${element.localName} · ${element.parentElement?.localName || ""}`
  };
  const apply = replacement => {
    const fragment = part.createContextualFragment(replacement);
    if (!fragment.childNodes.length || (!range && !fragment.childElementCount)) throw new Error("Choose a valid replacement for this element.");
    part.deleteContents();
    part.insertNode(fragment);
    return "<!doctype html>\n" + doc.documentElement.outerHTML;
  };
  return {selection, apply, doc, target, sourceRange: part};
}

export function attachSelectionEditor(dialog, frame, screen, edit, initialPath, applyVisual, visualMode = false) {
  const toggle = dialog.querySelector("#pick-element");
  const box = dialog.querySelector("#selection-edit");
  const mark = dialog.querySelector(".selection-outline");
  toggle.hidden = !screen.design.sourceHTML;
  toggle.setAttribute("aria-pressed","false");
  box.hidden = mark.hidden = true;
  if (toggle.hidden) return;
  const ai = box.querySelector("[data-ai-edit]");
  const visual = box.querySelector("[data-visual-edit]");
  const designButton = box.querySelector('[data-pick="design"]');
  const designLabel = icon("sliders") + "Design";
  let draft;
  const input = ai.querySelector("input");
  const refs = imageInput(box, ai.querySelector("[data-selection-attach]"), box.querySelector("[data-selection-images]"));
  const label = box.querySelector("strong");
  const parent = box.querySelector('[data-pick="parent"]');
  const feedback = box.querySelector('[role="status"]');
  const submit = ai.querySelector('[type="submit"]');
  const picker = value => toggle.setAttribute("aria-pressed", String(value));
  const picking = () => toggle.getAttribute("aria-pressed") === "true";
  let selected, range, busy = false;
  const highlight = target => {
    if (!target || !frame.isConnected) { mark.hidden = true; return; }
    const rect = target.getBoundingClientRect();
    const pane = frame.getBoundingClientRect(), base = dialog.getBoundingClientRect();
    const top = Math.max(0,rect.top), left = Math.max(0,rect.left);
    const width = Math.min(rect.right, pane.width) - left, height = Math.min(rect.bottom,pane.height) - top;
    mark.hidden = width <= 0 || height <= 0;
    // Dock above low selections so the live result stays visible.
    const topInDialog = pane.top-base.top+top;
    const fitsAbove = topInDialog > pane.top-base.top + box.offsetHeight + 12;
    const overlaps = topInDialog+height > base.height-box.offsetHeight-28;
    box.style.top = fitsAbove && overlaps ? (pane.top-base.top+4)+"px" : "";
    box.style.bottom = fitsAbove && overlaps ? "auto" : "";
    Object.assign(mark.style, { top: pane.top-base.top+top+"px", left: pane.left-base.left+left+"px", width:width+"px", height:height+"px" });
  };
  function closeDesign() {
    draft?.cancel();
    draft = null;
    visual.hidden = true;
    visual.disabled = true;
    visual.replaceChildren();
    ai.hidden = input.disabled = false;
    designButton.innerHTML = designLabel;
    designButton.hidden = parent.disabled = false;
    feedback.textContent = "";
    highlight(range || selected);
  }
  function openDesign() {
    if (busy || !selected || draft) return;
    try {
      const part = selectionData(screen,selected,range);
      if (!part) throw new Error("This element changed. Select it again.");
      draft = visualDraft(visual, part, selected, range, node => {
        designButton.hidden = draft.changed();
        highlight(node);
      });
      ai.hidden = input.disabled = parent.disabled = true;
      designButton.textContent = "Ask AI";
      visual.hidden = visual.disabled = false;
      feedback.textContent = "";
      visual.querySelector("[data-ve-cancel]").onclick = () => {
        if (!busy) { closeDesign(); designButton.focus(); }
      };
      highlight(draft.live);
    } catch (err) { feedback.textContent = err.message; }
  }
  closeDesign();
  designButton.onclick = () => {
    if (!draft) return openDesign();
    if (!busy && !draft.changed()) {
      visualMode = false;
      closeDesign();
      input.focus();
    }
  };
  const dismiss = () => {
    closeDesign();
    refs.set();
    selected = range = null;
    box.hidden = mark.hidden = true;
    picker(false);
    feedback.textContent = input.value = "";
  };
  const choose = (node, textRange) => {
    if (draft || !node || busy || !node.ownerDocument.body.contains(node) || (!textRange && node === node.ownerDocument.body)) return;
    selected = node;
    range = textRange;
    label.textContent = textRange ? "“" + textRange.toString().trim().slice(0,65) + "”" : node.localName + (node.id ? " #" + node.id : "");
    parent.hidden = !textRange && node.parentElement === node.ownerDocument.body;
    feedback.textContent = "";
    picker(false);
    box.hidden = false;
    highlight(range || node);
    if (visualMode) openDesign();
  };
  toggle.onclick = () => {
    if (busy) return;
    if (draft?.changed()) { feedback.textContent = "Apply or cancel your changes before selecting another element."; return; }
    const next = !picking();
    dismiss();
    picker(next);
  };
  parent.onclick = () => choose(range ? selected : selected.parentElement);
  box.querySelector('[data-pick="clear"]').onclick = () => { if (!busy) dismiss(); };
  box.onkeydown = event => {
    if (event.key === "Escape" && draft) { event.preventDefault(); closeDesign(); designButton.focus(); }
  };
  box.onsubmit = async event => {
    event.preventDefault();
    event.stopPropagation();
    if (busy || !selected) return;
    if (draft) {
      if (!draft.changed()) return;
      try {
        busy = visual.disabled = true;
        feedback.textContent = "Checking changes…";
        await applyVisual(screen, draft.html(), frame);
      } catch (error) {
        feedback.textContent = error.message;
      } finally {
        busy = false;
        if (frame.isConnected) visual.disabled = false;
      }
      return;
    }
    if (!input.value.trim()) return;
    try {
      const part = selectionData(screen,selected,range);
      if (!part) throw new Error("This selection changed. Select it again.");
      busy = submit.disabled = parent.disabled = true;
      feedback.textContent = "Editing selection…";
      if (refs.pending) throw new Error("Wait for the image to finish preparing.");
      await edit(screen,part,input.value.trim(),refs.files);
    } catch (error) {
      feedback.textContent = error.message;
    } finally {
      busy = submit.disabled = parent.disabled = false;
    }
  };
  frame.addEventListener("load", () => {
    const page = frame.contentDocument;
    if (!page) return;
    if (visualMode) picker(true);
    page.addEventListener("pointermove", event => {
      if (picking()) highlight(event.target);
    });
    page.addEventListener("click", event => {
      if (draft) {
        event.preventDefault();
        event.stopImmediatePropagation();
        return;
      }
      if (picking()) {
        event.preventDefault();
        event.stopImmediatePropagation();
        choose(event.target);
        if (!draft) input.focus();
      }
    }, true);
    const textSelected = () => {
      const selection = page.getSelection();
      if (!selection?.rangeCount || selection.isCollapsed || !selection.toString().trim()) return;
      const r = selection.getRangeAt(0).cloneRange();
      const n = r.commonAncestorContainer;
      choose(n.nodeType === 1 ? n : n.parentElement,r);
    };
    page.addEventListener("selectionchange", textSelected);
    frame.contentWindow.addEventListener("resize", () => highlight(draft?.live || range || selected));
    page.addEventListener("keydown", event => {
      if (event.key === "Escape" && draft) { event.preventDefault(); closeDesign(); designButton.focus(); }
    });
    page.addEventListener("scroll", () => highlight(draft?.live || range || selected), {passive:true});
    if (initialPath) {
      const node = resolve(page, initialPath.split(".").map(Number));
      node?.scrollIntoView({block:"center"});
      choose(node);
      input.focus();
    }
  }, {once:true});
}
