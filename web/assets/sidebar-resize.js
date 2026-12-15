export function enableResize() {
  const left = panel(false, layout);
  const right = panel(true, layout);
  function layout() {
    // Reserve 72px for the rail and at least 390px for the canvas.
    const available = innerWidth - 462;
    const leftWidth = left.preferredWidth(available - right.min);
    const rightWidth = right.preferredWidth(available - leftWidth);
    left.apply(leftWidth, available - rightWidth);
    right.apply(rightWidth, available - leftWidth);
  }
  layout();
  window.addEventListener("resize",layout);
}

function panel(right, resize) {
  const handle = document.getElementById(right ? "inspector-resize" : "sidebar-resize");
  const key = right ? "ide8flow-inspector-width" : "ide8flow-panel-width";
  const min = right ? 224 : 216;
  const sign = right ? -1 : 1;
  let preferred = Number(localStorage.getItem(key));
  let width, max, start;
  const clamp = value => Math.max(min, Math.min(560, value));
  function preferredWidth(limit) {
    const fallback = innerWidth <= 1140 ? min : right ? 263 : 256;
    return clamp(Math.min(Math.round(preferred || fallback), limit));
  }
  function apply(next, limit) {
    width = next;
    max = clamp(limit);
    document.body.style.setProperty(right ? "--inspector-width" : "--panel-width", width + "px");
    handle.setAttribute("aria-valuemin", min);
    handle.setAttribute("aria-valuemax", max);
    handle.setAttribute("aria-valuenow", width);
    handle.setAttribute("aria-valuetext", width + " pixels");
  }
  function save() {
    if (preferred) localStorage.setItem(key, width);
    else localStorage.removeItem(key);
  }
  function reset() {
    preferred = 0;
    resize();
    save();
  }
  handle.addEventListener("pointerdown", event => {
    if (event.button !== 0 || !event.isPrimary) return;
    start = { x: event.clientX, width, preferred };
    handle.setPointerCapture(event.pointerId);
    handle.classList.add("dragging");
  });
  handle.addEventListener("pointermove", event => {
    if (!start || !handle.hasPointerCapture(event.pointerId)) return;
    preferred = Math.min(max, Math.max(min, start.width + sign * (event.clientX - start.x)));
    resize();
  });
  handle.addEventListener("lostpointercapture", event => {
    if (!start || event.target !== handle) return;
    handle.classList.remove("dragging");
    if (width !== start.width) {
      preferred = width;
      save();
    } else preferred = start.preferred;
    start = undefined;
  });
  handle.addEventListener("dblclick", reset);
  handle.addEventListener("keydown", event => {
    const delta = event.shiftKey ? 32 : 8;
    const values = { ArrowLeft: width - sign * delta, ArrowRight: width + sign * delta, Home: min, End: max };
    if (event.key === "Enter") return reset();
    if (!Object.hasOwn(values, event.key)) return;
    event.preventDefault();
    preferred = Math.min(max, Math.max(min, values[event.key]));
    resize();
    save();
  });
  handle.addEventListener("reset-width", reset);
  return { apply, min, preferredWidth };
}
