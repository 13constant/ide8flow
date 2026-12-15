import { screenStamp, unchanged } from "./project-sync.js";

const stamps = new WeakMap();

// Moving or replacing a mounted iframe reloads its document and drops
// scroll and selection state. Leave unaffected frames in the DOM.
export function renderRow(container, project, createBoard) {
  let row = container.querySelector(".board-row");
  const remote = localStorage.getItem("ide8flow-remote-assets") === "true";
  if (!row || row.dataset.project !== project.id || row.dataset.assets !== String(remote)) {
    row = document.createElement("div");
    row.className = "board-row";
    row.dataset.project = project.id;
    row.dataset.assets = String(remote);
    container.replaceChildren(row);
  }
  const ids = new Set(project.screens.map(page => page.id));
  for (const board of [...row.children]) if (!ids.has(board.dataset.id)) board.remove();
  const navigation = JSON.stringify(project.screens.map(page => [page.id, page.name, page.surface]));
  for (const [i, screen] of project.screens.entries()) {
    const current = row.children[i];
    const stamp = screenStamp(screen);
    if (!stamp.html) stamp.properties += navigation;
    if (unchanged(stamps.get(current), stamp)) continue;
    const board = createBoard(screen);
    stamps.set(board, stamp);
    if (!current) row.append(board);
    else if (current.dataset.id === screen.id) current.replaceWith(board);
    else {
      // A new page was inserted or moved before an existing frame.
      const duplicate = [...row.children].find(entry => entry.dataset.id === screen.id);
      duplicate?.remove();
      row.insertBefore(board, current);
    }
  }
}
