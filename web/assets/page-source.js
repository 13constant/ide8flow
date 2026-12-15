function linkedDestination(anchor, screen, attr) {
  if ((anchor.dataset.ide8flowAction ?? anchor.dataset.spindleAction) === "primary" && screen.link) return screen.link;
  const route = /^#page-([1-9]\d*)(?:#[\w-]+)?$/.exec(anchor.getAttribute(attr));
  return route ? screen.design.sourceRoutes?.[Number(route[1]) - 1] : undefined;
}

export function renderPageSource(screen, interactive, routes, screens) {
  const source = screen.design.sourceHTML;
  if ((!interactive && !routes) || (!source.includes("#page-") && !/data-(ide8flow|spindle)-action/.test(source))) return source;
  const page = new DOMParser().parseFromString(source, "text/html");
  const available = new Set(screens.map(item => item.id));
  let connected = false;
  for (const anchor of page.querySelectorAll('a[href^="#page-"], area[href^="#page-"], form[action^="#page-"], [formaction^="#page-"], [data-ide8flow-action="primary"], [data-spindle-action="primary"]')) {
    const attr = anchor.matches("form") ? "action" : anchor.matches("button,input") ? "formaction" : "href";
    const id = linkedDestination(anchor, screen, attr);
    const href = routes?.get(id);
    const section = anchor.getAttribute(attr)?.match(/^#page-\d+(#[\w-]+)$/)?.[1] ?? "";
    if (href) {
      anchor.setAttribute(attr, href + section);
      if (attr === "action") anchor.setAttribute("method", "get");
      if (attr === "formaction") anchor.setAttribute("formmethod", "get");
    }
    else if (interactive && available.has(id)) anchor.dataset.target = id;
    else continue;
    connected = true;
  }
  return connected ? `<!doctype html>\n${page.documentElement.outerHTML}` : source;
}
