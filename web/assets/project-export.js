import { portableDocument, tokenDocument } from "./design.js";

export function download(content, name, type) {
  const blob = URL.createObjectURL(new Blob([content], { type }));
  const link = document.createElement("a");
  link.href = blob;
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(blob), 1000);
}

export function filename(name) {
  return name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "ide8flow-screen";
}

export function pageRoutes(current) {
  return new Map(current.screens.map((screen, index) => [screen.id,
    index === 0 ? "index.html" : `${index + 1}-${filename(screen.name).slice(0, 66)}.html`
  ]));
}

export async function downloadFrontend(current) {
  const routes = pageRoutes(current);
  const files = await Promise.all(current.screens.map(async screen => ({ name: routes.get(screen.id), content: await portableDocument(screen, routes, current.screens) })));
  files.push({ name: "DESIGN.md", content: tokenDocument(current.screens[0]) });
  const response = await fetch(`/api/projects/${current.id}/export`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ files })
  });
  if (!response.ok) throw new Error((await response.json()).error || "Frontend export failed.");
  download(await response.blob(), `${filename(current.name)}.zip`, "application/zip");
}
