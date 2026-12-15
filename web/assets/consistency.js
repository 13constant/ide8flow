import { reviewPage } from "./page-review.js";
import { escapeHTML as e } from "./design.js";
import { icon } from "./icons.js";

// Keep existing one-based #page-N links stable when extending a flow.
export function linkAdditionalScreen(screens, referenceId, addition) {
  const reference = screens.find(page => page.id === referenceId);
  if (!reference?.design.sourceHTML) return;
  const routes = reference.design.sourceRoutes ?? [];
  const old = routes.length ? routes : [referenceId];
  if (!old.includes(referenceId)) return;
  const next = [...old, addition.id];
  for (const page of screens) {
    if (!old.includes(page.id) || !page.design.sourceHTML) continue;
    const current = page.design.sourceRoutes ?? [];
    if (routes.length === current.length && routes.every((id, i) => current[i] === id)) {
      page.design.sourceRoutes = [...next];
    }
  }
  addition.design.sourceRoutes = next;
}

const roles = [
  ["page", "body"],
  ["header", "body > header"],
  ["footer", "body > footer"]
];

function readStyles(frame) {
  const doc = frame?.contentDocument;
  if (!doc?.body || doc.URL !== "about:srcdoc" || doc.readyState !== "complete") return;
  const values = new Map();
  for (const [role, selector] of roles) {
    const element = doc.querySelector(selector);
    if (!element) continue;
    const css = doc.defaultView.getComputedStyle(element);
    values.set(role, {
      typeface: css.fontFamily,
      "text size": css.fontSize,
      "text color": css.color,
      background: css.backgroundColor,
      ...(role === "page" ? {} : { spacing: css.padding, layout: css.display })
    });
  }
  return values;
}

function compare(reference, current) {
  const changes = [];
  for (const [role, expected] of reference) {
    const actual = current.get(role);
    if (!actual) {
      changes.push("missing " + role);
      continue;
    }
    const differences = Object.keys(expected).filter(key => expected[key] !== actual[key]);
    if (differences.length) changes.push(role + " " + differences.join(", "));
  }
  return changes;
}

// Read the existing sandboxed boards. Never trigger extra page or asset loads.
// Lazy frames join the comparison when they render on the canvas.
export function reviewCanvas(ids, screens, report) {
  if (!(ids?.length > 1)) return;
  const frames = new Map(Array.from(document.querySelectorAll("#artboards .board"),
    board => [board.dataset.id, board.querySelector("iframe")]));
  const byId = new Map(screens.map(screen => [screen.id, screen]));
  const reference = byId.get(ids[0]);
  if (!reference) return;
  const pages = ids.map(id => byId.get(id)).filter(page => page && page.width === reference.width);
  const styles = new Map();
  const issues = new Map();
  function inspect(page, frame) {
    issues.set(page.id, reviewPage(frame?.contentDocument, page, byId));
  }
  let scheduled = false;
  function update() {
    scheduled = false;
    const first = styles.get(reference.id);
    const differences = [];
    let differentStyles = false;
    for (const page of pages) {
      const current = styles.get(page.id);
      if (!current) continue;
      const changes = first && page !== reference ? compare(first, current) : [];
      if (changes.length) differentStyles = true;
      changes.push(...(issues.get(page.id) ?? []));
      if (changes.length) differences.push({ page, changes });
    }
    const remaining = pages.length - styles.size;
    const detail = [
      first && styles.size > 1 ? "Compared page, header and footer styles on " + styles.size + " screens at " + reference.width + " px using " + reference.name + " as the reference." : "",
      first && styles.size > 1 && !differentStyles ? "No differences found in these styles." : "",
      remaining ? remaining + " awaiting canvas rendering." : "",
      ids.length > pages.length ? "Other canvas widths were skipped." : ""
    ].filter(Boolean).join(" ");
    report(detail, differences);
  }
  for (const page of pages) {
    const frame = frames.get(page.id);
    if (!frame) continue;
    const sample = readStyles(frame);
    if (sample) {
      styles.set(page.id, sample);
      inspect(page, frame);
    } else frame.addEventListener("load", () => {
      const loaded = readStyles(frame);
      if (!loaded || !frame.isConnected) return;
      styles.set(page.id, loaded);
      inspect(page, frame);
      if (!scheduled) {
        scheduled = true;
        requestAnimationFrame(update);
      }
    }, { once: true });
  }
  update();
}

export function styleReviewDialog(project, selected, showDialog, openPage) {
  const route = selected.design.sourceRoutes;
  const all = new Set(project.screens.map(page => page.id));
  const group = route?.filter(id => all.has(id));
  const ids = group?.length > 1 ? group : [...all];
  showDialog("consistency", "Check rendered styles", '<div id="style-report" aria-live="polite"></div>');
  const output = document.getElementById("style-report");
  reviewCanvas(ids, project.screens, (detail, differences) => {
    if (!output.isConnected) return;
    output.innerHTML = `<p>${e(detail)}</p>` + differences.map(({ page, changes }) =>
      `<button class="dialog-option" type="button">${icon("layers")}<span>${e(page.name)}<small>${e(changes.join(" · "))}</small></span>${icon("arrowUpRight")}</button>`
    ).join("");
    output.querySelectorAll("button").forEach((button, index) => {
      button.onclick = () => openPage(differences[index].page.id);
    });
  });
}
