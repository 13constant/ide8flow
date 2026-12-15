const layouts = new Set(["auto", "free", "row", "1", "2", "3", "4"]);
const labelHeight = 24;
const $ = id => document.getElementById(id);

export function createCanvas(canvas, { project, active, select, preview, canPreview, selectLayer }) {
  const layout = $("canvas-layout");
  const stage = canvas.closest(".stage");
  let settings, view, boxes = new Map(), drag, lastTap, holdingSpace = false;
  let swallowClick = false;
  const key = () => "spindle-canvas-" + project().id;

  function save() {
    try {
      localStorage.setItem(key(), JSON.stringify(settings));
    } catch { /* A private window may have storage disabled. */ }
  }

  function open() {
    settings = { layout: "auto", order: [], positions: {} };
    try {
      const raw = JSON.parse(localStorage.getItem(key()));
      if (layouts.has(raw?.layout) && Array.isArray(raw.order)) {
        settings = { ...settings, ...raw };
      }
    } catch { /* Start with a fresh view if the browser discarded the layout. */ }
    layout.value = settings.layout;
    view = drag = lastTap = undefined;
    boxes.clear();
  }

  function paint() {
    if (!view) return;
    const { scale, x, y } = view;
    for (const box of boxes.values()) {
      const { board, left, top } = box;
      board.style.transform = `translate(${Math.round(x + left * scale)}px,${Math.round(y + top * scale)}px)`;
    }
    stage.style.backgroundPosition = `${x % 19}px ${y % 19}px`;
    const level = Math.round(scale * 100) + "%";
    $("zoom-level").textContent = level;
    $("zoom-level").setAttribute("aria-label", "Fit canvas, current zoom " + level);
  }

  function size() {
    const screens = project()?.screens ?? [];
    const row = $("artboards").querySelector(".board-row");
    const count = screens.length;
    const index = screens.findIndex(screen => screen.id === active());
    const w = canvas.clientWidth, h = canvas.clientHeight;
    const mode = layout.value;
    const pager = mode === "auto" && w < 520;
    $("board-pager").hidden = !pager || count < 2;
    $("board-position").textContent = `${index + 1} / ${count}`;
    $("board-pager").querySelector('[data-action="previous-board"]').disabled = index < 1;
    $("board-pager").querySelector('[data-action="next-board"]').disabled = index >= count - 1;
    boxes.clear();
    if (!settings || !row || !count || !w || !h) {
      $("zoom-level").textContent = "Fit";
      view = undefined;
      return;
    }
    const boards = new Map(Array.from(row.children, board => [board.dataset.id, board]));
    const rank = new Map(settings.order.map((id, i) => [id, i]));
    const ordered = [...screens].sort((a,b) => (rank.get(a.id) ?? Infinity) - (rank.get(b.id) ?? Infinity));
    const columns = Math.min(count, mode === "row" ? count : Number(mode) || (w < 520 ? 1 : 2));
    const gap = parseFloat(getComputedStyle(row).columnGap);
    const visible = pager ? [screens[Math.max(0, index)]] : ordered;
    const maxWidth = Math.max(...visible.map(s => s.width));
    const maxHeight = Math.max(...visible.map(s => s.height));
    const fitting = mode === "row" && !view?.fitAll ? Math.min(2, count) : columns;
    const rows = view?.fitAll && !pager && mode !== "free" ? Math.ceil(count / columns) : 1;
    const fit = Math.max(.02, Math.min(.85, (w - (w < 520 ? 36 : 52) - gap * (fitting - 1)) / (maxWidth * fitting),
      (h - 24 - rows * labelHeight - (rows - 1) * gap) / (rows * maxHeight)));
    const auto = !view || view.auto;
    let scale = auto ? fit : view.scale;
    const occupied = ordered.filter(screen => settings.positions[screen.id]).map(screen => {
      const {x,y} = settings.positions[screen.id];
      return {x,y,width:screen.width,height:screen.height};
    });
    let added = false;
    for (const [i,screen] of ordered.entries()) {
      const board = boards.get(screen.id);
      if (!board) continue;
      board.hidden = pager && screen.id !== active();
      if (board.hidden) continue;
      let left = pager ? 0 : (i % columns) * (maxWidth + gap / scale);
      let top = pager ? 0 : Math.floor(i / columns) * (maxHeight + (gap + labelHeight) / scale);
      if (mode === "free") {
        let pos = settings.positions[screen.id];
        if (!Number.isFinite(pos?.x) || !Number.isFinite(pos?.y)) {
          // New pages fill the nearest vacant grid cell without moving the
          // screens the designer has already placed.
          const origin = occupied[0] ?? {x:0,y:0};
          for (let slot = i; ; slot++) {
            left = origin.x + slot % columns * (maxWidth + gap / scale);
            top = origin.y + Math.floor(slot / columns) * (maxHeight + (gap + labelHeight) / scale);
            const intersects = occupied.some(item =>
              left < item.x + item.width && left + screen.width > item.x &&
              top < item.y + item.height + labelHeight / scale && top + screen.height + labelHeight / scale > item.y);
            if (!intersects) break;
          }
          pos = settings.positions[screen.id] = {x: left, y: top};
          occupied.push({x:left,y:top,width:screen.width,height:screen.height});
          added = true;
        }
        left = pos.x;
        top = pos.y;
      }
      boxes.set(screen.id, { board, screen, left, top });
    }
    if (!boxes.size) return;
    if (added) save();
    const bounds = [...boxes.values()];
    const minX = Math.min(...bounds.map(b => b.left)), minY = Math.min(...bounds.map(b => b.top));
    const width = Math.max(...bounds.map(b => b.left + b.screen.width)) - minX;
    const height = Math.max(...bounds.map(b => b.top + b.screen.height)) - minY;
    if (auto) {
      if (mode === "free") scale = Math.max(.02, Math.min(.9, (w - 46) / width, (h - 48) / height));
      view = { scale, auto: true, fitAll: view?.fitAll, x: Math.max(18, (w - width * scale) / 2) - minX * scale,
        y: Math.max(10, (h - height * scale - labelHeight) / 2) - minY * scale };
    }
    for (const { board, screen } of boxes.values()) {
      const width = Math.round(screen.width * scale);
      const surface = board.querySelector(".board-surface");
      const frame = surface.firstChild;
      board.style.width = surface.style.width = width + "px";
      board.classList.toggle("compact", width < 170);
      surface.style.height = Math.round(screen.height * scale) + "px";
      frame.style.width = screen.width + "px";
      frame.style.height = screen.height + "px";
      frame.style.transform = `scale(${scale})`;
    }
    paint();
  }

  function reveal(id = active()) {
    const box = boxes.get(id);
    if (!view || !box) return;
    const {left,top,screen} = box;
    const { scale, x, y } = view;
    const w = canvas.clientWidth, h = canvas.clientHeight;
    const center = (origin, start, length, limit) => {
      const pos = origin + start * scale;
      if (pos >= 0 && pos + length <= limit) return origin;
      return Math.max(12, (limit - length) / 2) - start * scale;
    };
    const nextX = center(x,left,screen.width * scale,w);
    const nextY = center(y,top,screen.height * scale + labelHeight,h);
    if (nextX !== x || nextY !== y) {
      view = {scale,x:nextX,y:nextY};
      paint();
    }
  }

  function zoom(factor, cx = canvas.clientWidth / 2, cy = canvas.clientHeight / 2) {
    if (!view) return;
    if (factor === 1) {
      view = {auto:true,fitAll:true};
      size();
      return;
    }
    const scale = Math.min(3, Math.max(.02, view.scale * factor));
    view = { scale, x: cx - (cx - view.x) * scale / view.scale, y: cy - (cy - view.y) * scale / view.scale };
    size();
  }

  function free() {
    if (layout.value === "free") return;
    for (const [id,box] of boxes) settings.positions[id] = { x: box.left, y: box.top };
    layout.value = settings.layout = "free";
    view.auto = false;
    size();
    save();
  }

  layout.addEventListener("change", () => {
    if (!project()) return;
    if (layout.value === "free" && view) {
      layout.value = settings.layout;
      free();
      return;
    }
    settings.layout = layout.value;
    view = undefined;
    save();
    size();
  });

  function openPreview(board) {
    if (!board || !canPreview()) return;
    view.auto = false;
    select(board.dataset.id, true);
    preview(board.dataset.id);
  }

  canvas.addEventListener("pointerdown", event => {
    swallowClick = false;
    if (!view || !event.isPrimary || event.button > 1) return;
    const board = event.target.closest(".board");
    const moving = event.button === 0 && !holdingSpace && !canvas.classList.contains("panning") && board;
    drag = { pointer: event.pointerId, board, moving, x: event.clientX, y: event.clientY, startX: view.x, startY: view.y };
    if (event.button === 1) event.preventDefault();
    (board || canvas).setPointerCapture(event.pointerId);
  });
  canvas.addEventListener("pointermove", event => {
    if (!drag || drag.pointer !== event.pointerId || !view) return;
    const dx = event.clientX - drag.x, dy = event.clientY - drag.y;
    if (!drag.started) {
      if (Math.hypot(dx, dy) < 5) return;
      drag.started = true;
      lastTap = undefined;
      canvas.classList.add("dragging");
      view.auto = false;
      if (drag.moving) {
        select(drag.board.dataset.id, true);
        free();
        const box = boxes.get(drag.board.dataset.id);
        drag.left = box.left;
        drag.top = box.top;
        drag.board.classList.add("board-moving");
      }
    }
    if (drag.moving) {
      const box = boxes.get(drag.board.dataset.id);
      if (!box) return;
      box.left = drag.left + dx / view.scale;
      box.top = drag.top + dy / view.scale;
      settings.positions[drag.board.dataset.id] = { x: box.left, y: box.top };
    } else {
      view.x = drag.startX + dx;
      view.y = drag.startY + dy;
    }
    paint();
  });
  const finish = event => {
    if (!drag || event.pointerId !== drag.pointer) return;
    const { board, moving, started } = drag;
    drag = undefined;
    canvas.classList.remove("dragging");
    board?.classList.remove("board-moving");
    swallowClick = Boolean(started || !moving);
    if (started && moving) save();
    if (!started && moving && event.type === "pointerup" && event.pointerType === "touch") {
      const now = performance.now();
      if (lastTap?.board === board && now - lastTap.time < 380 && Math.hypot(lastTap.x-event.clientX, lastTap.y-event.clientY)<28) {
        lastTap = undefined;
        openPreview(board);
      } else lastTap = {board,time:now,x:event.clientX,y:event.clientY};
    }
  };
  for (const name of ["pointerup", "pointercancel", "lostpointercapture"]) canvas.addEventListener(name, finish);
  canvas.addEventListener("click", event => {
    const board = event.target.closest(".board");
    if (!board) return;
    if (swallowClick && event.detail) {
      event.stopPropagation();
      event.preventDefault();
      return;
    }
    select(board.dataset.id, true);
    if (!event.detail || !view) return;
    const frame = board.querySelector("iframe");
    const rect = frame.getBoundingClientRect();
    const hit = frame.contentDocument?.elementFromPoint((event.clientX - rect.x)/view.scale, (event.clientY - rect.y)/view.scale);
    selectLayer(hit?.closest("[data-ide8flow-layer]")?.dataset.ide8flowLayer ?? "");
  });
  canvas.addEventListener("dblclick", event => {
    if (!swallowClick) openPreview(event.target.closest(".board"));
  });
  canvas.addEventListener("wheel", event => {
    if (!view) return;
    event.preventDefault();
    if (event.ctrlKey || event.metaKey) {
      const rect = canvas.getBoundingClientRect();
      zoom(Math.exp(-event.deltaY * .002), event.clientX - rect.x, event.clientY - rect.y);
    } else {
      view.auto = false;
      view.x -= event.shiftKey && !event.deltaX ? event.deltaY : event.deltaX;
      view.y -= event.shiftKey && !event.deltaX ? 0 : event.deltaY;
      paint();
    }
  }, {passive:false});
  canvas.addEventListener("keydown", event => {
    const board = event.target.closest(".board");
    if (!board) return;
    if (event.key === "Enter") {
      event.preventDefault();
      openPreview(board);
    }
    if (!event.altKey || !["ArrowRight","ArrowLeft","ArrowDown","ArrowUp"].includes(event.key)) return;
    event.preventDefault();
    free();
    const id = board.dataset.id;
    const box = boxes.get(id);
    const delta = (event.shiftKey ? 48 : 10) / view.scale;
    box.left += delta * ((event.key === "ArrowRight") - (event.key === "ArrowLeft"));
    box.top += delta * ((event.key === "ArrowDown") - (event.key === "ArrowUp"));
    settings.positions[id] = {x:box.left, y:box.top};
    save();
    select(id, true);
    paint();
  });
  document.addEventListener("keydown", event => {
    if (event.code !== "Space" || !view || !canPreview() || event.target.closest("input,textarea,select,[contenteditable],button:not(.board)")) return;
    event.preventDefault();
    holdingSpace = true;
  });
  document.addEventListener("keyup", event => { if (event.code === "Space") holdingSpace = false; });
  window.addEventListener("blur", () => { holdingSpace = false; });
  return {open, size, zoom, reveal};
}
