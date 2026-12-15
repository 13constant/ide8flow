import { escapeHTML as e } from "./design.js";

export const insertTypes = {
  section: "Section", row: "Row", grid: "Grid", h1: "Heading", p: "Text",
  a: "Button", img: "Image", input: "Input", link: "Link", hr: "Divider",
  header: "Header", nav: "Navigation", footer: "Footer", main: "Main", form: "Form"
};
export const container = "body,main,section,article,header,footer,div,nav,aside,form,fieldset,li,figure,details,dialog,td";
export function newElement(doc, kind) {
  const tag = ({row:"div", grid:"div", link:"a"})[kind] || kind;
  const node = doc.createElement(tag);
  if (node.matches(container)) {
    Object.assign(node.style, {display:"flex", flexDirection:"column", gap:"16px", minHeight:"64px", padding:"24px"});
    if (kind === "grid") {
      node.style.display = "grid";
      node.style.gridTemplateColumns = "repeat(auto-fit, minmax(min(100%, 220px),1fr))";
    }
    if (["header","row","nav"].includes(kind)) {
      Object.assign(node.style,{flexDirection:"row",alignItems:"center",flexWrap:"wrap"});
    }
  } else if (tag === "a") {
    node.href = "#";
    node.textContent = insertTypes[kind];
    if (kind === "a") Object.assign(node.style, { display:"inline-block", alignSelf:"flex-start", width:"fit-content", backgroundColor:"var(--accent, #30313b)", color:"#fff", padding:"12px 20px", borderRadius:"6px", textDecoration:"none" });
  } else if (tag === "input") {
    node.placeholder = "Input";
    node.setAttribute("aria-label","Input");
    Object.assign(node.style,{padding:"12px",border:"1px solid #c9cbd1",borderRadius:"5px",font:"inherit"});
  } else if (tag === "img") {
    node.alt = "";
    Object.assign(node.style,{display:"block",maxWidth:"100%",objectFit:"cover"});
  } else if (tag === "hr") {
    node.style.cssText = "border:0;border-top:1px solid #d7d8de;width:100%;margin:0";
  } else {
    node.textContent = insertTypes[kind];
    node.style.margin = "0";
  }
  return node;
}

function select(label, attr, choices, value) {
  const opts = Object.entries(choices).map(([k,v]) =>
    '<option value="'+e(k)+'"'+(k===value ? ' selected' : '')+'>'+e(v)+'</option>').join("");
  return `<label>${e(label)}<select ${attr}>${opts}</select></label>`;
}
function color(name,label,value) {
  const rgb = value.match(/^rgba?\((\d+),\s*(\d+),\s*(\d+)/);
  const hex = rgb ? "#"+rgb.slice(1).map(x=>Number(x).toString(16).padStart(2,"0")).join("") : "#000000";
  return '<label>'+label+'<span class="build-color"><input type="color" data-css="'+name+'" value="'+hex+'"><small>'+(value==="rgba(0, 0, 0, 0)" ? "None" : hex.toUpperCase())+'</small></span></label>';
}
function property(prop,label,css) {
  const value = css.getPropertyValue(prop);
  const number = /^\d+(\.\d+)?px$/.test(value) ? Math.round(parseFloat(value)*10)/10 : "";
  return '<label>'+label+'<input type="number" min="0" step="any" placeholder="Auto" data-css="'+prop+'" value="'+number+'"></label>';
}
function named(label,key,value) {
  return '<label>'+label+'<input data-attr="'+key+'" value="'+e(value??"")+'"></label>';
}

export function properties(node, pages, routes) {
  const css = node.ownerDocument.defaultView.getComputedStyle(node);
  const copy = [...node.childNodes].filter(n => n.nodeType === 3 && n.data.trim());
  const text = !node.matches("textarea,select,option") && (copy.length === 1 || (!node.children.length && node.matches("p,h1,h2,h3,h4,h5,h6,a,button,span,label")));
  const textField = text ? '<label>Text<textarea rows="2" data-copy>'+e(copy[0]?.data || "")+'</textarea></label>' : "";
  let extras = "";
  if (node.matches("a")) {
    const index = Number(node.getAttribute("href")?.match(/^#page-(\d+)$/)?.[1]) - 1;
    const destination = routes[index];
    extras = select("Link to","data-destination",Object.fromEntries([["","URL or anchor"],...pages.map(page=>[page.id,page.name])]),destination) +
      named("URL or anchor","href",node.getAttribute("href"));
  }
  if (node.matches("img")) extras = named("Alt text","alt",node.alt)+'<button type="button" class="button" data-do="replace">Replace image</button>';
  if (node.matches("input,textarea")) extras = named("Placeholder","placeholder",node.placeholder) + named("Accessible name","aria-label",node.getAttribute("aria-label"));
  const grid = (...fields) => '<div class="build-pair">'+fields.join("")+'</div>';
  const metric = (name,label) => property(name,label,css);
  const flow = css.display === "flex" ? css.flexDirection : css.display;
  const layout = node.matches(container) ?
    grid(select("Layout","data-layout",{block:"Stack",column:"Column",row:"Row",grid:"Grid"},flow),
         select("Alignment",'data-css="align-items"',{"":"Default",stretch:"Stretch","flex-start":"Start",center:"Center","flex-end":"End"},css.alignItems)) +
    grid(select("Distribute",'data-css="justify-content"',{"":"Default","flex-start":"Start",center:"Center","flex-end":"End","space-between":"Between","space-evenly":"Evenly"},css.justifyContent),
         metric("gap","Gap · px")) : "";
  const typography = !node.matches("img,hr,svg") ? '<h3>Typography</h3>'+
    select("Typeface",'data-css="font-family"',{"":"Inherit","system-ui, sans-serif":"System","Arial, sans-serif":"Arial","Georgia, serif":"Georgia","ui-monospace, monospace":"Monospace"},node.style.fontFamily)+
    grid(metric("font-size","Size · px"),select("Weight",'data-css="font-weight"',{"300":"Light","400":"Regular","500":"Medium","600":"Semibold","700":"Bold","800":"Extra bold","900":"Black"},css.fontWeight))+
    select("Text align",'data-css="text-align"',{"":"Default",left:"Left",center:"Center",right:"Right"},css.textAlign) : "";
  return textField + extras + '<h3>Appearance</h3>'+grid(color("color","Text color",css.color),color("background-color","Fill",css.backgroundColor))+
    '<h3>Layout</h3>'+layout+
    grid(metric("padding","Padding · px"),metric("border-radius","Radius · px"))+
    grid(...["width","height"].map(key=>'<label>'+key[0].toUpperCase()+key.slice(1)+'<input data-size="'+key+'" value="'+e(node.style[key])+'" placeholder="Auto"></label>'))+
    typography+'<details><summary>Inline CSS</summary><label>Style declarations<textarea rows="5" spellcheck="false" data-inline>'+e(node.getAttribute("style")||"")+'</textarea></label></details>';
}

export function updateProperty(el,node,routes) {
  const d = el.dataset, value = el.value;
  if (d.copy !== undefined) {
    let text = [...node.childNodes].find(n => n.nodeType === 3 && n.data.trim());
    if (!text) text = [...node.childNodes].find(n=>n.nodeType===3) || node.appendChild(node.ownerDocument.createTextNode(""));
    text.data = value;
  }
  if (d.layout !== undefined) {
    const flex = value === "column" || value === "row";
    node.style.display = flex ? "flex" : value;
    node.style.flexDirection = flex ? value : "";
    node.style.flexWrap = value === "row" ? "wrap" : "";
    node.style.gridTemplateColumns = value === "grid" ? "repeat(auto-fit,minmax(min(100%,220px),1fr))" : "";
  }
  if (d.css) {
    node.style.setProperty(d.css, value && el.type === "number" ? value+"px" : value);
    if (el.type==="color") el.nextElementSibling.textContent = value.toUpperCase();
  }
  if (d.size) {
    const size = /^\d+(\.\d+)?$/.test(value) ? value + "px" : value;
    if (!size || CSS.supports(d.size,size)) node.style[d.size] = size;
  }
  if (d.destination !== undefined) {
    if (value && !routes.includes(value)) routes.push(value);
    node.setAttribute("href",value ? "#page-"+(routes.indexOf(value)+1) : "#");
    node.removeAttribute("data-ide8flow-action");
    node.removeAttribute("data-spindle-action");
  }
  if (d.attr) {
    if (d.attr==="href") {
      if (value && !/^(?:https?:\/\/|mailto:|tel:|#|\/(?!\/)|\.{1,2}\/)/i.test(value.trim())) return;
      node.removeAttribute("data-ide8flow-action");
      node.removeAttribute("data-spindle-action");
    }
    node.setAttribute(d.attr,value);
  }
  if (d.inline !== undefined) node.style.cssText = value;
}
