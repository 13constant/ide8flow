export const escapeHTML = (value) => String(value ?? "").replace(/[&<>"']/g, char => (
  { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[char]
));

import { renderPageSource } from "./page-source.js";

export const dimensions = screen => `${screen.width} × ${screen.height}`;
export const deviceIcon = screen => screen.width < 600 ? "phone" : "monitor";
export const getFontName = font => ({ serif: "Editorial serif", sans: "System sans", mono: "Monospace" })[font] ?? "System sans";
export const surfaceNames = { website: "Website", app: "App frontend", component: "UI component" };
export const surfaceOf = screen => Object.hasOwn(surfaceNames, screen.surface) ? screen.surface : (["app", "dashboard", "form"].includes(screen.design.layout) ? "app" : screen.design.layout === "component" ? "component" : "website");
export const sectionOrder = design => design.order ?? ((design.layout === "blank") ? [] : ["form", "component"].includes(design.layout) ? ["intro"] : ["intro", "content"]);
export const blockTypes = { text: "Text", features: "Feature list", callout: "Callout", form: "Form fields", table: "Data table", component: "UI element", html: "HTML and CSS" };

export function screenLayers(screen) {
  const { design } = screen;
  if (design.sourceHTML) return [];
  const surface = surfaceOf(screen);
  const appLabels = { dashboard: "Overview", form: "Form", app: "Main view", component: "Component" };
  const header = design.layout === "blank" || surface === "component" ? [] : [{ id: "header", label: surface === "app" ? "App navigation" : "Header" }];
  const footer = header.length && surface === "website" ? [{ id: "footer", label: "Footer" }] : [];
  return [...header, ...sectionOrder(design).map(id => {
    if (id === "intro") return { id, label: appLabels[design.layout] ?? (surface === "website" ? "Hero" : "Main view") };
    if (id === "content") return { id, label: surface === "app" ? "Details" : "Collection" };
    const block = design.blocks?.find(item => item.id === id);
    return { id, label: block?.title ?? "Section" };
  }), ...footer];
}

const palette = { northline: "northline.jpg", dolomites: "dolomites.jpg", iceland: "iceland.jpg" };
const destinations = ["northline", "dolomites", "iceland"];
const color = (value, fallback) => /^#[a-fA-F\d]{6}$/.test(value) ? value : fallback;
const fonts = { serif: "Georgia", sans: "system-ui", mono: "Courier New" };

function readableOn(value) {
  const rgb = [1, 3, 5].map(index => parseInt(value.slice(index, index + 2), 16) / 255);
  const linear = rgb.map(part => part <= .04045 ? part / 12.92 : ((part + .055) / 1.055) ** 2.4);
  const luma = .2126 * linear[0] + .7152 * linear[1] + .0722 * linear[2];
  return luma > .179 ? "#000000" : "#FFFFFF";
}

function imageUrl(key) {
  if (palette[key]) return new URL(`/assets/${palette[key]}`, window.location.href).href;
  return "";
}

const mountain = `<svg width="39" height="25" viewBox="0 0 44 28" fill="none" aria-hidden="true"><path d="M2 24 15 7l7 9L31 3l11 21H2Z" stroke="currentColor" stroke-width="2"/><path d="m11 13 4 3 4-3m8-4 4 4 3-3" stroke="currentColor" stroke-width="2"/></svg>`;

const layoutStyle = `
*{box-sizing:border-box}html{scroll-behavior:smooth}body{margin:0;color:var(--ink);background:var(--paper);font:16px/1.45 system-ui, sans-serif}a{color:inherit;text-decoration:none}a:focus-visible,summary:focus-visible{outline:2px solid currentColor;outline-offset:4px}h1,h2,h3,p{margin:0}header{display:flex;justify-content:space-between;align-items:center;min-height:76px;padding:0 5.5%;gap:16px}.brand{font-weight:780;display:inline-flex;align-items:center;gap:10px;font-size:21px;line-height:1;letter-spacing:-.025em}.editorial .brand{text-transform:uppercase;font-size:16px;letter-spacing:.14em}nav{display:flex;gap:33px;align-items:center;font-size:14px;font-weight:560}.nav-action{border:1px solid currentColor;padding:8px 13px;font-size:13px;font-weight:620}.mobile-menu{display:none}.hero{position:relative;min-height:515px;display:flex;align-items:center;padding:54px 6.1%;isolation:isolate}.hero-image{position:absolute;inset:0;overflow:hidden;z-index:-1;background:#242827}.hero-image img{width:100%;height:100%;object-fit:cover;object-position:center 52%;display:block}.hero-image:after{content:"";position:absolute;inset:0;background:linear-gradient(90deg,#101512dd 0%,#10151295 45%,#10151216 85%)}.has-image{color:#fff}.hero-copy{max-width:735px}.eyebrow{text-transform:uppercase;letter-spacing:.19em;font-size:13px;font-weight:740;margin-bottom:15px}.has-image .eyebrow{color:#e2edce}.hero h1{font-family:var(--display);font-size:clamp(58px,7.3vw,112px);line-height:.92;letter-spacing:-.055em;font-weight:450;white-space:pre-line;text-wrap:balance}.hero p{font-size:18px;max-width:410px;margin-top:18px}.hero .cta{margin-top:24px}.cta{display:inline-flex;align-items:center;justify-content:space-between;gap:20px;padding:12px 16px;background:var(--accent);color:var(--on-accent);font-size:13px;font-weight:740;min-width:135px}.cta:hover{text-decoration:underline}.collection{padding:42px 5.5% 51px}.collection-head{display:flex;align-items:end;justify-content:space-between;gap:14px;margin-bottom:20px}.collection h2{font:450 clamp(34px,4.2vw,62px)/1.04 var(--display);letter-spacing:-.044em}.collection-label{font-size:11px;font-weight:720;letter-spacing:.16em;text-transform:uppercase;margin-bottom:7px;opacity:.76}.cards{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:18px}.card{min-width:0}.card-photo{height:172px;background:var(--accent);display:grid;place-items:center;overflow:hidden;color:var(--on-accent);font:450 50px var(--display)}.card-photo img{display:block;width:100%;height:100%;object-fit:cover}.card:nth-child(3n) .card-photo img{object-position:78% 32%;transform:scale(1.36)}.card:nth-child(3n+2) .card-photo:not(:has(img)){background:color-mix(in srgb,var(--accent) 64%,var(--paper))}.card h3{font-family:var(--display);font-size:23px;font-weight:500;line-height:1.15;margin-top:9px;overflow-wrap:anywhere}.site-footer{border-top:1px solid color-mix(in srgb,var(--ink),transparent 75%);margin:0 5.5%;padding:18px 0 25px;font-size:13px}.minimal .hero{background:color-mix(in srgb,var(--accent) 22%,var(--paper))}.portfolio .hero{min-height:390px;border-block:1px solid color-mix(in srgb,var(--ink),transparent 70%)}.storefront .hero{min-height:425px}.dashboard header{border-bottom:1px solid color-mix(in srgb,var(--ink),transparent 82%)}.dash-title{padding:42px 5.5% 20px;display:flex;justify-content:space-between;align-items:end;gap:10px}.dash-title h1{font:600 clamp(34px,5vw,62px)/1.1 var(--display);letter-spacing:-.04em;white-space:pre-line}.dash-title p{opacity:.8;margin-top:8px}.dash-title .eyebrow{margin-bottom:8px}.dash-metrics{display:grid;grid-template-columns:repeat(3,1fr);gap:15px;margin:5px 5.5% 22px}.metric,.chart{border:1px solid color-mix(in srgb,var(--ink),transparent 78%);padding:18px}.metric b{display:block;font-size:31px;font-weight:650;line-height:1.1;margin-top:7px}.chart{margin:0 5.5% 25px}.chart h2{font-size:18px}.chart-grid{display:flex;height:245px;align-items:flex-end;gap:3%;padding-top:22px;border-bottom:1px solid currentColor}.chart-grid span{display:block;flex:1;background:var(--accent);border:1px solid #0001;border-radius:2px 2px 0 0}.dashboard .collection{padding-top:12px}.dashboard .collection h2{font-size:30px}
@media(max-width:650px){header{min-height:57px;padding-inline:6%}.brand{font-size:16px}.brand svg{height:19px;width:28px}.editorial .brand{font-size:13px;letter-spacing:.13em}header>nav,header>.nav-action{display:none}.mobile-menu{display:block;position:relative}.mobile-menu summary{list-style:none;border:1px solid currentColor;padding:4px 9px;font-size:12px;cursor:pointer}.mobile-menu summary::-webkit-details-marker{display:none}.mobile-menu nav{position:absolute;z-index:2;top:100%;right:0;background:var(--paper);border:1px solid currentColor;padding:9px;display:grid;gap:8px;white-space:nowrap}.hero{min-height:452px;padding:35px 7%;align-items:end}.hero-image img{object-position:62% center}.hero-image:after{background:linear-gradient(0deg,#111810ee,#1118108c 47%,#11181016 90%)}.eyebrow{font-size:10px;margin-bottom:11px}.hero h1{font-size:clamp(40px,13vw,73px);letter-spacing:-.046em;line-height:.98}.hero p{font-size:14px;max-width:275px;margin-top:14px}.hero .cta{margin-top:18px}.cta{padding:9px 12px;font-size:12px;min-width:0;gap:10px}.collection{padding:28px 6% 35px}.collection-head{margin-bottom:13px}.collection h2{font-size:34px}.collection-label{font-size:9px;margin-bottom:5px}.cards{grid-template-columns:1fr 1fr;gap:10px}.card-photo{height:106px;font-size:32px}.card h3{font-size:17px}.site-footer{margin-inline:6%}.dash-title{align-items:start;flex-direction:column;padding-top:25px}.dash-metrics{gap:5px}.metric{font-size:11px;padding:7px}.metric b{font-size:18px}.chart{padding:8px}.chart-grid{height:125px}}`;

function headerMarkup(d, target, pages, home) {
  const section = d.layout === "editorial" ? "Destinations" : d.layout === "dashboard" ? "Activity" : "Explore";
  const sectionLinks = `<a href="#${target}">${section}</a><a href="#about">About</a>`;
  const menu = pages.length ? pages.join("") : sectionLinks;
  const desktop = pages.length > 5 ? `${pages.slice(0, 3).join("")}<details class="all-pages"><summary>All pages</summary><div>${menu}</div></details>` : menu;
  return `<header data-ide8flow-layer="header">
    <a class="brand" ${home}>${d.layout === "editorial" && d.image !== "none" ? mountain : ""}${escapeHTML(d.brand)}</a>
    <nav aria-label="Main">${desktop}</nav>
    ${!pages.length && d.action ? `<a class="nav-action" href="#${target}">${escapeHTML(d.action)} ↗</a>` : ""}
    <details class="mobile-menu"><summary>Menu</summary><nav aria-label="Mobile">${menu}</nav></details>
  </header>`;
}

function collectionMarkup(d, resolve, gallery) {
  const items = Array.isArray(d.items) ? d.items : [];
  const galleryImages = gallery ? destinations.map(resolve) : [];
  return `<section id="collection" class="collection" data-ide8flow-layer="content">
    <div class="collection-head"><div>${gallery ? '<p class="collection-label">EXPLORE THE COLLECTION</p>' : ""}<h2>${escapeHTML(d.heading)}</h2></div></div>
    <div class="cards">${items.map((item, index) => {
      const image = gallery ? galleryImages[index % galleryImages.length] : "";
      return `<article class="card"><div class="card-photo" aria-hidden="true">${image ? `<img src="${escapeHTML(image)}" alt="">` : escapeHTML(Array.from(item)[0])}</div><h3>${escapeHTML(item)}</h3></article>`;
    }).join("")}</div>
  </section>`;
}

function dashboardMarkup(d, cta) {
  return `<div id="intro" data-ide8flow-layer="intro"><section class="dash-title"><div><div class="eyebrow">${escapeHTML(d.label)}</div><h1>${escapeHTML(d.title)}</h1><p>${escapeHTML(d.description)}</p></div>${cta}</section>
    ${d.items.length ? `<div class="dash-metrics">${d.items.map(item => `<article class="metric">${escapeHTML(item)}<b aria-label="No value">—</b></article>`).join("")}</div>` : ""}</div>`;
}

function fieldMarkup(labels) {
  return labels.map(label => {
    const key = label.toLowerCase();
    const type = key.includes("email") ? "email" : key.includes("password") ? "password" : key.includes("phone") ? "tel" : "text";
    return `<label>${escapeHTML(label)}<input type="${type}"${type === "password" ? ' autocomplete="off"' : ""}></label>`;
  }).join("");
}

function productNavigation(d, layers, pages, home) {
  const href = id => id === "intro" ? "intro" : id === "content" ? "collection" : `section-${escapeHTML(id)}`;
  const sections = layers.filter(item => item.id !== "header" && item.id !== "footer");
  const entries = pages.length ? pages : sections.length > 1 ? sections.map(item => `<a href="#${href(item.id)}">${escapeHTML(item.label)}</a>`) : [];
  return `<header class="product-nav" data-ide8flow-layer="header">
  ${d.brand ? `<a ${home} class="brand">${escapeHTML(d.brand)}</a>` : ""}
  ${entries.length ? `<nav aria-label="App"><ul>${entries.map(entry => `<li>${entry}</li>`).join("")}</ul></nav>` : ""}</header>`;
}

function appIntro(d, layout, cta, address, link) {
  if (layout === "dashboard") return dashboardMarkup(d, cta);
  const type = layout === "form" ? "app-form" : layout === "component" ? "component-view" : "app-intro";
  return `<section id="intro" class="${type}" data-ide8flow-layer="intro">
    ${d.label ? `<p class="eyebrow">${escapeHTML(d.label)}</p>` : ""}
    ${d.title ? `<h1>${escapeHTML(d.title)}</h1>` : ""}
    ${d.description ? `<p>${escapeHTML(d.description)}</p>` : ""}
    ${layout === "form" ? `<form action="${escapeHTML(address)}"${link ? ` data-target="${escapeHTML(link)}"` : ""}>${fieldMarkup(d.items)}${d.action ? `<button type="submit" class="cta">${escapeHTML(d.action)}</button>` : ""}</form>` : cta}
  </section>`;
}

function authoredMarkup(block, action) {
  const markup = block.html ?? "";
  if (!action || !/data-(ide8flow|spindle)-action/.test(markup)) return markup;
  const fragment = document.createElement("template");
  fragment.innerHTML = markup;
  const link = fragment.content.querySelector('a[data-ide8flow-action="primary"], a[data-spindle-action="primary"]');
  if (!link) return markup;
  link.setAttribute("href", action.address);
  if (action.target) link.dataset.target = action.target;
  action.wired = true;
  return fragment.innerHTML;
}

function customSection(block, action) {
  const kind = Object.hasOwn(blockTypes, block.kind) ? block.kind : "text";
  if (kind === "html") return `<section id="section-${escapeHTML(block.id)}" class="authored-section" data-ide8flow-layer="${escapeHTML(block.id)}">${authoredMarkup(block, action)}</section>`;
  const labels = block.items ?? [];
  let items = "";
  if (kind === "features" && labels.length) items = `<ul>${labels.map(item => `<li>${escapeHTML(item)}</li>`).join("")}</ul>`;
  if (kind === "form") items = `<fieldset>${fieldMarkup(labels)}</fieldset>`;
  if (kind === "table" && labels.length) items = `<div class="table-wrap"><table><thead><tr>${labels.map(label => `<th scope="col">${escapeHTML(label)}</th>`).join("")}</tr></thead><tbody></tbody></table></div>`;
  return `<section id="section-${escapeHTML(block.id)}" class="custom-section ${kind}" data-ide8flow-layer="${escapeHTML(block.id)}">
    <h2>${escapeHTML(block.title)}</h2>${block.text ? `<p>${escapeHTML(block.text)}</p>` : ""}${items}
  </section>`;
}

function scopedStyles(blocks) {
  return (blocks ?? []).filter(block => block.kind === "html" && block.css)
    .map(block => `@scope (#section-${block.id}) {\n${block.css}\n}`).join("\n");
}

export function buildDocument(screen, resolve = imageUrl, links = false, routes, screens = []) {
  if (screen.design.sourceHTML) return renderPageSource(screen, links, routes, screens);
  const d = screen.design;
  const layouts = ["blank", "editorial", "landing", "dashboard", "storefront", "portfolio", "app", "form", "component"];
  const layout = layouts.includes(d.layout) ? d.layout : "landing";
  const surface = surfaceOf(screen);
  const siblings = screens.filter(page => surface !== "component" && surfaceOf(page) === surface);
  const pageAddress = page => `href="${escapeHTML(routes?.get(page.id) ?? `#page-${encodeURIComponent(page.id)}`)}"${links ? ` data-target="${escapeHTML(page.id)}"` : ""}`;
  const home = siblings.length > 1 ? pageAddress(siblings[0]) : 'href="#top"';
  const pages = siblings.length > 1 ? siblings.map(page => `<a ${pageAddress(page)}${page.id === screen.id ? ' aria-current="page"' : ""}>${escapeHTML(page.name)}</a>`) : [];
  const webPage = surface === "website" && !["dashboard", "app", "component", "form"].includes(layout);
  const display = {
    serif: "Georgia, 'Times New Roman', serif",
    sans: "system-ui, sans-serif",
    mono: "'Courier New', monospace"
  }[d.font] || "system-ui, sans-serif";
  const accent = color(d.accent, "#D6E894");
  const order = sectionOrder(d);
  const alternative = order.find(id => id !== "intro");
  const target = order.includes("content") ? "collection" : alternative ? `section-${escapeHTML(alternative)}` : "about";
  const enabledLink = links && screen.link;
  const address = routes?.get(screen.link) ?? `#${target}`;
  const action = screen.link ? {address, target: enabledLink, wired: false} : null;
  const cta = d.action ? `<a class="cta" href="${escapeHTML(address)}"${enabledLink ? ` data-target="${escapeHTML(screen.link)}"` : ""}>${escapeHTML(d.action)} <span aria-hidden="true">↗</span></a>` : "";
  const heroPhoto = resolve(d.image);
  const intro = !webPage ? appIntro(d, layout, cta, address, enabledLink) : `<section class="hero${heroPhoto ? " has-image" : ""}" id="intro" data-ide8flow-layer="intro">
    ${heroPhoto ? `<div class="hero-image" aria-hidden="true"><img src="${escapeHTML(heroPhoto)}" alt=""></div>` : ""}
    <div class="hero-copy">${d.label ? `<div class="eyebrow">${escapeHTML(d.label)}</div>` : ""}<h1>${escapeHTML(d.title)}</h1><p>${escapeHTML(d.description)}</p>${cta}</div>
  </section>`;
  const collection = webPage ? collectionMarkup(d, resolve, layout === "editorial" && Boolean(heroPhoto)) :
    `<section class="collection app-content" id="collection" data-ide8flow-layer="content">${d.heading ? `<h2>${escapeHTML(d.heading)}</h2>` : ""}
    ${layout === "app" && d.items.length ? `<ul>${d.items.map(item => `<li>${escapeHTML(item)}</li>`).join("")}</ul>` : ""}</section>`;
  const content = order.map(id => {
    if (id === "intro") return intro;
    if (id === "content") return collection;
    const block = d.blocks?.find(item => item.id === id);
    return block ? customSection(block, action) : "";
  }).join("\n");
  const header = (layout === "blank" && !pages.length) || surface === "component" ? "" :
    surface === "website" ? headerMarkup(d, target, pages, home) : productNavigation(d, screenLayers(screen), pages, home);
  const footer = header && webPage ? `<footer class="site-footer" id="about" data-ide8flow-layer="footer">${escapeHTML(d.brand)}</footer>` : "";
  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${escapeHTML(screen.name)} | ${escapeHTML(d.brand)}</title>
<style>
:root{--accent:${accent};--on-accent:${readableOn(accent)};--paper:${color(d.paper, "#F3F0E7")};--ink:${color(d.ink, "#212720")};--display:${display}}
${layoutStyle}
.custom-section{padding:48px 6%;border-top:1px solid color-mix(in srgb,var(--ink),transparent 82%)}
.custom-section h2{font:450 clamp(30px,4.1vw,56px)/1.08 var(--display);letter-spacing:-.04em;text-wrap:balance}
.custom-section p{max-width:65ch;margin-top:12px;white-space:pre-line}
.custom-section.callout{background:color-mix(in srgb,var(--accent) 30%,var(--paper));padding-block:60px}
.custom-section ul{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(160px,100%),1fr));margin:23px 0 0;padding:0;list-style:none;gap:12px}
.custom-section li{border-top:1px solid currentColor;padding:10px 0;font-weight:600}
.product-shell{min-height:100vh;display:grid;grid-template-columns:216px minmax(0,1fr)}
.product-nav{padding:26px 18px;display:flex;align-items:stretch;justify-content:flex-start;flex-direction:column;border-right:1px solid color-mix(in srgb,var(--ink),transparent 83%);background:color-mix(in srgb,var(--paper) 93%,var(--ink));gap:26px}
.product-nav nav{display:block}.product-nav ul{list-style:none;margin:0;padding:0}.product-nav a{display:block;padding:9px 10px;border-radius:6px}.product-nav a:hover{background:color-mix(in srgb,var(--accent) 12%,transparent)}
.surface-app main{min-width:0}.app-intro,.app-form,.component-view{padding:42px 6%}.app-intro h1,.app-form h1,.component-view h1{font:650 clamp(29px,5vw,56px)/1.13 var(--display);letter-spacing:-.045em;white-space:pre-line}
.app-intro p,.app-form p,.component-view p{max-width:58ch;margin:8px 0}.app-intro .cta,.component-view .cta{margin-top:10px}
.app-content{border-top:1px solid color-mix(in srgb,var(--ink),transparent 85%)}.app-content h2{font-size:27px}.app-content ul{list-style:none;padding:0;margin:12px 0 0}.app-content li{padding:12px 0;border-bottom:1px solid color-mix(in srgb,var(--ink),transparent 85%)}
.app-form{max-width:680px}.app-form form,.custom-section fieldset{max-width:460px;display:grid;gap:14px;margin:20px 0 0;padding:0;border:0}.app-form label,.custom-section.form label{display:grid;gap:5px;font-size:14px;font-weight:600}.app-form input,.custom-section.form input{font:inherit;min-width:0;color:inherit;background:transparent;border:1px solid color-mix(in srgb,var(--ink),transparent 68%);border-radius:5px;padding:9px 10px}.app-form button{border:0;border-radius:5px;cursor:pointer;justify-self:start}
.table-wrap{overflow-x:auto;margin-top:16px}.table-wrap table{width:100%;border-collapse:collapse;text-align:left}.table-wrap th,.table-wrap td{padding:9px;border:1px solid color-mix(in srgb,var(--ink),transparent 76%)}
.surface-component main{display:grid;align-content:center;min-height:100vh;max-width:760px;margin:auto}.component-view{border:1px solid color-mix(in srgb,var(--ink),transparent 82%);margin:20px 5%;padding:24px;border-radius:7px}
.authored-section:empty{min-height:100px}
.all-pages{position:relative}.all-pages summary{cursor:pointer;white-space:nowrap}.all-pages>div,.mobile-menu nav{max-height:65vh;overflow:auto;max-width:85vw}.all-pages>div{position:absolute;right:0;top:100%;z-index:3;display:grid;gap:10px;min-width:170px;padding:14px;background:var(--paper);border:1px solid currentColor}nav a[aria-current="page"]{text-decoration:underline;text-underline-offset:4px}.page-action{padding:16px 5.5%}
@media(max-width:700px){.product-shell{grid-template-columns:minmax(0,1fr);align-content:start}.product-nav{border-right:0;border-bottom:1px solid color-mix(in srgb,var(--ink),transparent 83%);padding:10px 5%;gap:5px}.product-nav nav{overflow:auto}.product-nav ul{display:flex;gap:4px;white-space:nowrap}.product-nav a{padding:6px 8px}.app-intro,.app-form{padding-top:27px}}
${scopedStyles(d.blocks)}
</style>
</head>
<body id="top" class="${layout} surface-${surface}${heroPhoto ? "" : " minimal"}${header && surface === "app" ? " product-shell" : ""}">
${header}
<main>${content}${screen.link && !order.includes("intro") && !action?.wired && cta ? `<div class="page-action">${cta}</div>` : ""}</main>
${footer}
</body>
</html>`;
}

import { previewDocument } from "./preview-policy.js";

export function previewScreen(area, screen, onNavigate, screens, remote, section) {
  const frame = document.createElement("iframe");
  frame.className = "preview-frame";
  frame.title = screen.name;
  frame.style.width = `min(100%, ${screen.width}px)`;
  frame.sandbox = "allow-same-origin allow-forms";
  frame.addEventListener("load", () => {
    const page = frame.contentDocument;
    if (!page) return;
    if (section) page.getElementById(section)?.scrollIntoView();
    const destination = value => value?.match(/^#page-\d+#([\w-]+)$/)?.[1];
    page.addEventListener("click", event => {
      const link = event.target.closest("a[href],area[href]");
      if (!link) return;
      event.preventDefault();
      if (link.dataset.target) {
        onNavigate(link.dataset.target, destination(link.getAttribute("href")));
        return;
      }
      const href = link.getAttribute("href");
      if (href.startsWith("#")) page.getElementById(href.slice(1))?.scrollIntoView();
      link.closest("details")?.removeAttribute("open");
    });
    page.addEventListener("submit", event => {
      event.preventDefault();
      const form = event.target;
      const target = event.submitter?.dataset.target || form.dataset.target;
      const action = event.submitter?.getAttribute("formaction") || form.getAttribute("action");
      if (target) onNavigate(target, destination(action));
      else if (action?.startsWith("#")) page.getElementById(action.slice(1))?.scrollIntoView();
    });
  });
  frame.srcdoc = previewDocument(buildDocument(screen, imageUrl, true, undefined, screens), remote);
  area.replaceChildren(frame);
}

export async function portableDocument(screen, routes, screens) {
  if (screen.design.sourceHTML) return buildDocument(screen, imageUrl, false, routes, screens);
  const keys = screen.design.image === "none" ? [] : screen.design.layout === "editorial" ?
    new Set([screen.design.image, ...destinations]) : [screen.design.image];
  const photos = new Map();
  await Promise.all(Array.from(keys, async key => {
    const source = imageUrl(key);
    if (!source) return;
    const response = await fetch(source);
    if (!response.ok) throw new Error("A screen image could not be included in the export.");
    const blob = await response.blob();
    const data = await new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(reader.result);
      reader.onerror = reject;
      reader.readAsDataURL(blob);
    });
    photos.set(key, data);
  }));
  return buildDocument(screen, key => photos.get(key) ?? "", false, routes, screens);
}

export function tokenDocument(screen) {
  const d = screen.design;
  return `---
version: alpha
name: ${JSON.stringify(d.brand)}
colors:
  primary: "${d.accent}"
  on-primary: "${readableOn(d.accent)}"
  surface: "${d.paper}"
  on-surface: "${d.ink}"
typography:
  headline:
    fontFamily: ${JSON.stringify(fonts[d.font] ?? fonts.sans)}
  body:
    fontFamily: system-ui
    fontSize: 16px
    lineHeight: 1.45
---

# ${d.brand} design system

## Colors

Use the primary color for calls to action. Use the surface and on-surface pair for page backgrounds and body text.

## Typography

Use ${getFontName(d.font).toLowerCase()} for display text and the system sans-serif for body copy.

## Layout

${d.layout[0].toUpperCase() + d.layout.slice(1)} layout with a ${dimensions(screen)} px reference screen.
`;
}
