// Read the sandboxed canvas only. The inspector never runs generated scripts,
// follows links, or loads extra product media.
const label = element => (element?.innerText || element?.getAttribute("aria-label") || "")
  .replace(/\s+/g, " ").trim().slice(0, 72);

function routeFor(link, screen, href) {
  const route = /^#page-([1-9]\d*)(?:#([\w-]+))?$/.exec(href);
  const primary = (link.dataset.ide8flowAction ?? link.dataset.spindleAction) === "primary";
  const id = primary && screen.link || (route && screen.design.sourceRoutes?.[Number(route[1]) - 1]);
  return { id, route, fragment: route?.[2] };
}

function productName(link) {
  const card = link.closest("article,li,[data-product],[class*='product-card']");
  if (!card) return "";
  return label(card.querySelector("h2,h3,h4,[data-product-name]")) || label(link);
}

export function reviewPage(doc, page, pages) {
  const warnings = new Set();
  if (!page.design.sourceHTML || !doc?.body) return [];
  if (doc.documentElement.scrollWidth > doc.documentElement.clientWidth + 2) warnings.add("Horizontal overflow");
  const cards = new Map();
  for (const link of doc.querySelectorAll("a[href],area[href],form[action],[formaction]")) {
    const href = link.getAttribute("href") ?? link.getAttribute("formaction") ?? link.getAttribute("action");
    if (!href?.startsWith("#")) continue;
    const { id, route, fragment } = routeFor(link, page, href);
    if (!route && !id) {
      if (!doc.getElementById(href.slice(1)) && href !== "#top") warnings.add("Missing destination " + href);
      continue;
    }
    const target = pages.get(id);
    if (!target) {
      warnings.add("Missing page for " + (label(link) || href));
      continue;
    }
    if (!link.closest("main") || !/\b(product|item|detail|merch|garment)s?\b/i.test(target.name)) continue;
    const name = productName(link);
    if (!name) continue;
    const key = id + "#" + (fragment || "");
    if (!cards.has(key)) cards.set(key, { target, names: new Set() });
    cards.get(key).names.add(name);
  }
  for (const { target, names } of cards.values()) {
    if (names.size > 1) warnings.add(`Check ${names.size} different items opening the same ${target.name} view`);
  }
  for (const nav of doc.querySelectorAll("nav")) {
    if (nav.querySelectorAll('[aria-current="page"]').length > 1) warnings.add("Multiple current links in one menu");
  }
  for (const button of doc.querySelectorAll("[popovertarget], [commandfor]")) {
    const id = button.getAttribute("popovertarget") ?? button.getAttribute("commandfor");
    if (!doc.getElementById(id)) warnings.add("Missing control target #" + id);
  }
  return [...warnings];
}
