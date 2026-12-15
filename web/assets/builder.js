import { escapeHTML as e, buildDocument } from "./design.js";
import { icon } from "./icons.js";
import { previewDocument } from "./preview-policy.js";
import { fileTypes, readImage } from "./image-input.js";
import { insertTypes, newElement, container, properties, updateProperty } from "./builder-fields.js";

function initialPage(screen, pages, routes) {
  const d = screen.design;
  if (d.sourceHTML) return d.sourceHTML;
  if (d.layout !== "blank" || d.blocks?.length || d.title || d.action || d.description || d.heading || d.items.length) {
    return buildDocument(screen, undefined, false, new Map(routes.map((id,i)=>[id,"#page-"+(i+1)])),pages);
  }
  return '<!doctype html>\n<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>'+e(screen.name)+'</title><style>\n'+
    ':root{--paper:#ffffff;--ink:#212129;--accent:#343441}\n*{box-sizing:border-box;min-width:0}\nbody{margin:0;min-height:100vh;font:16px/1.5 system-ui,sans-serif;color:var(--ink);background:var(--paper)}\nimg{max-width:100%;height:auto}\n'+
    '</style></head><body></body></html>';
}

function tool(action,label,symbol) {
  return '<button type="button" class="icon-button" data-do="'+action+'" title="'+label+'" aria-label="'+label+'">'+icon(symbol)+'</button>';
}
const toolbar = Object.entries(insertTypes).map(([k,v]) => '<button type="button" data-insert="'+k+'">'+v+'</button>').join("");
const template = `<div class="build-tools"><span>Insert</span>`+toolbar+`</div>
  <div class="build-body">
    <div class="build-stage">
      <div class="build-paper">
        <iframe title="Editable page" sandbox="allow-same-origin" referrerpolicy="no-referrer"></iframe>
        <div class="build-mark" hidden></div>
        <div class="build-start" hidden>Insert an element above, or open Code to write HTML and CSS.</div>
      </div>
    </div>
    <aside class="build-inspector">
      <div class="build-tree" aria-label="Page layers"></div>
      <div class="build-ops">`+tool("parent","Select parent","layers")+tool("up","Move up","arrowUpRight")+tool("down","Move down","down")+tool("duplicate","Duplicate element","copy")+tool("remove","Delete element","trash")+`</div>
      <div class="build-settings"></div>
    </aside>
    <textarea aria-label="Page HTML and CSS" class="build-source" spellcheck="false" hidden></textarea>
  </div>
  <div class="build-foot">
    <input type="file" hidden>
    <span role="status"></span>
    <button type="button" class="button" data-do="cancel">Cancel</button>
    <button type="button" class="button primary" data-do="save">Apply</button>
  </div>`;

// All mutations are scoped to the sandbox. Selection UI lives outside the
// frame. Only the two policy tags added by previewDocument are removed.
export function openBuilder({screen, pages, dialog, showDialog, closeDialog, validate, commit}) {
  let routes = screen.design.sourceRoutes?.slice() ?? pages.map(p=>p.id);
  const initial = initialPage(screen,pages,routes);
  showDialog("builder",screen.name,template,"page-builder");
  const q = selector => dialog.querySelector(selector);
  const root = q(".dialog-body");
  q(".dialog-head .icon-button").remove();
  q(".dialog-head").insertAdjacentHTML("beforeend",tool("undo","Undo change","undo")+tool("redo","Redo change","redo")+
    '<select aria-label="Builder viewport"><option value="'+screen.width+'">Frame · '+screen.width+'</option><option value="390">Mobile · 390</option><option value="768">Tablet · 768</option><option value="1440">Desktop · 1440</option></select>'+
    '<button type="button" class="button" data-do="code">'+icon("code")+'Code</button>');
  const frame=q("iframe"), paper=q(".build-paper"), stage=q(".build-stage"), mark=q(".build-mark");
  const settings=q(".build-settings"), tree=q(".build-tree"), status=q('[role="status"]');
  const source=q(".build-source"), chooser=q('[type="file"]'), viewport=q(".dialog-head select");
  const action = name => q('[data-do="'+name+'"]');
  const undo=[], redo=[];
  let doc, selected, editing, loading=true, busy=false, replacing, dragged, observer, scale=1;
  const controller = new AbortController();
  const on = (el,type,fn) => el.addEventListener(type,fn,{signal:controller.signal});
  const hint = () => {status.textContent = "Select a layer to edit it. Insert inside a container or after a selection.";};
  const error = text => { status.textContent=text; status.classList.add("build-error"); };
  function clearError() { status.classList.remove("build-error"); hint(); }
  function fit() {
    const width = Number(viewport.value);
    scale = Math.min(1, Math.max(1,stage.clientWidth-32) / width);
    paper.style.width = Math.floor(width*scale)+"px";
    paper.style.height = Math.max(100,stage.clientHeight-32)+"px";
    frame.style.width = width+"px";
    frame.style.height = Math.ceil(paper.clientHeight/scale)+"px";
    frame.style.transform = "scale("+scale+")";
    highlight();
  }
  function highlight() {
    if (!selected || loading || !selected.isConnected) return;
    const r=selected.getBoundingClientRect();
    mark.hidden = selected===doc.body || r.right<=0 || r.bottom<=0;
    Object.assign(mark.style,{left:r.x*scale+"px",top:r.y*scale+"px",width:r.width*scale+"px",height:r.height*scale+"px"});
  }
  function html() {
    const copy=doc.documentElement.cloneNode(true);
    const head=copy.querySelector("head");
    head.querySelector('meta[http-equiv="Content-Security-Policy"]')?.remove();
    head.querySelector('meta[name="referrer"]')?.remove();
    return "<!doctype html>\n"+copy.outerHTML;
  }
  function snapshot() {
    return {source:html(),routes:routes.slice(),index:[...doc.querySelectorAll("body, body *")].indexOf(selected),scroll:frame.contentWindow.scrollY};
  }
  function controls() {
    action("undo").disabled = !source.hidden || loading || !undo.length;
    action("redo").disabled = !source.hidden || loading || !redo.length;
    action("save").disabled = loading || busy;
    action("code").disabled = loading || busy;
    q(".build-tools").hidden = !source.hidden;
    viewport.disabled = !source.hidden;
  }
  function record(field) {
    if (field && editing === field) return;
    editing=field;
    undo.push(snapshot());
    while (undo.length > 1 && (undo.length>45 || undo.reduce((sum,entry)=>sum+entry.source.length,0)>16*1024*1024)) undo.shift();
    redo.length=0;
    controls();
  }
  function historyStep(from,to) {
    if (!from.length || !source.hidden) return;
    to.push(snapshot());
    const prev = from.pop();
    routes = prev.routes;
    load(prev.source,prev.index,prev.scroll);
  }
  function layers() {
    const nodes = [...doc.querySelectorAll("body, body *")].filter(n=>n.namespaceURI===doc.body.namespaceURI && !n.closest("style,title,script,link,meta,template,noscript,svg"));
    const fragment=document.createDocumentFragment();
    for (const node of nodes) {
      const row=document.createElement("button");
      let depth=0;
      for(let p=node;p && p!==doc.body;p=p.parentElement) depth++;
      row.type="button";
      row.style.paddingLeft=(10+Math.min(depth,8)*12)+"px";
      const name = node===doc.body ? "Page" : node.localName;
      const label = node.alt || node.placeholder || (node.childElementCount ? node.id : node.textContent.trim().slice(0,45));
      row.textContent=name+(label ? "  ·  "+label : "");
      row.setAttribute("aria-pressed",String(node===selected));
      row.onclick=()=>select(node,true);
      row.draggable = node!==doc.body;
      row.ondragstart=event=>{dragged=node;event.dataTransfer.setData("text/plain",name);};
      row.ondragend=()=>{dragged=null;};
      row.ondragover=event=>{if(dragged && !dragged.contains(node)) event.preventDefault();};
      row.ondrop=event=>{
        event.preventDefault();
        if (!dragged || dragged.contains(node) || busy || loading) return;
        if (!node.matches(container) && node.parentElement===dragged) return;
        record();
        insertAt(node,dragged);
        select(dragged,true);
        dragged=null;
      };
      fragment.append(row);
    }
    tree.replaceChildren(fragment);
    const row = tree.querySelector('[aria-pressed="true"]');
    if (row && (row.offsetTop<tree.scrollTop || row.offsetTop+row.clientHeight>tree.scrollTop+tree.clientHeight)) tree.scrollTop=row.offsetTop-tree.clientHeight/2;
    q(".build-start").hidden=!!(doc.body.children.length || doc.body.textContent.trim());
  }
  function select(node, scroll=false) {
    if (!node || loading || busy || !doc.body.contains(node)) return;
    selected=node;
    editing=null;
    const page=node===doc.body;
    for (const id of ["parent","duplicate","remove"]) action(id).disabled=page;
    action("up").disabled=page || !selected.previousElementSibling;
    action("down").disabled=page || !selected.nextElementSibling;
    observer?.disconnect();
    observer=new ResizeObserver(highlight);
    observer.observe(selected);
    settings.innerHTML=properties(selected,pages,routes);
    settings.scrollTop=0;
    layers();
    if(scroll) node.scrollIntoView({block:"nearest"});
    highlight();
    clearError();
  }
  function load(value,index=0,scroll=0) {
    loading=true;
    mark.hidden=true;
    controls();
    frame.onload=()=>{
      if (!root.isConnected) return;
      doc=frame.contentDocument;
      loading=false;
      frame.contentWindow.scrollTo(0,scroll);
      doc.addEventListener("click",event=>{
        event.preventDefault();
        const el=event.target.closest("svg")?.parentElement || event.target;
        select(el===doc.documentElement ? doc.body : el);
      },true);
      doc.addEventListener("submit",event=>event.preventDefault());
      doc.addEventListener("keydown",shortcuts);
      doc.addEventListener("scroll",highlight,true);
      controls();
      select(doc.querySelectorAll("body, body *")[index] || doc.body);
      fit();
    };
    frame.srcdoc=previewDocument(value);
  }
  function insertAt(where,node) {
    if(where.matches(container)) where.append(node);
    else where.after(node);
  }
  function insert(kind,url) {
    const node=newElement(doc,kind);
    if(url) node.src=url;
    record();
    insertAt(selected,node);
    select(node,true);
    if (settings.querySelector("[data-copy]")) settings.querySelector("[data-copy]").select();
  }
  chooser.accept=fileTypes;
  chooser.onchange=async()=>{
    const file=chooser.files[0], current=selected;
    chooser.value="";
    if (!file) return;
    try {
      const url=await readImage(file,true);
      if (!root.isConnected || selected!==current || busy || loading) return;
      if (replacing) {record(); selected.src=url; select(selected);}
      else insert("img",url);
      settings.querySelector('[data-attr="alt"]')?.focus();
    } catch (err) {error(err.message);}
  };
  settings.oninput=event=>{
    const field=event.target;
    if (busy || loading || !field.validity?.valid) return;
    record(field);
    updateProperty(field,selected,routes);
    if(field.dataset.destination!==undefined) settings.querySelector('[data-attr="href"]').value=selected.getAttribute("href");
    if(field.dataset.inline===undefined) settings.querySelector("[data-inline]").value=selected.getAttribute("style")||"";
    highlight();
  };
  settings.onchange=()=>{editing=null;layers();};
  settings.onfocusout=()=>{editing=null;};
  function shortcuts(event) {
    if(busy || loading || event.target.matches?.("input,textarea,select")) return;
    const key=event.key.toLowerCase();
    if((event.ctrlKey||event.metaKey) && key==="z") {
      event.preventDefault();
      if(event.shiftKey) historyStep(redo,undo); else historyStep(undo,redo);
    }
  }
  function close() {
    if (!busy && (!undo.length && source.hidden || confirm("Discard unapplied changes?"))) closeDialog();
  }
  async function handle(event) {
    const btn=event.target.closest("button");
    if(!btn || btn.disabled || busy) return;
    const op=btn.dataset.do, kind=btn.dataset.insert;
    if (op==="cancel") return close();
    if (loading) return;
    if (kind==="img" || op==="replace") {replacing=op==="replace";chooser.click();return;}
    if (kind) {insert(kind);return;}
    if (op==="undo") return historyStep(undo,redo);
    if (op==="redo") return historyStep(redo,undo);
    if (op==="parent") return select(selected.parentElement,true);
    if (op==="up" || op==="down" || op==="duplicate" || op==="remove") {
      if (selected===doc.body) return;
      record();
      let next=selected;
      if (op==="up") selected.previousElementSibling.before(selected);
      if (op==="down") selected.nextElementSibling.after(selected);
      if (op==="remove") {next=selected.parentElement;selected.remove();}
      if (op==="duplicate") {
        next=selected.cloneNode(true);
        next.removeAttribute("id");
        next.querySelectorAll("[id]").forEach(n=>n.removeAttribute("id"));
        selected.after(next);
      }
      return select(next,true);
    }
    if (op==="code" && source.hidden) {
      source.value=html();
      source.hidden=false;
      btn.textContent="Design";
      controls();
      source.focus();
      return;
    }
    if (op!=="code" && op!=="save") return;
    const value = source.hidden ? html() : source.value.trim();
    busy=true;
    controls();
    root.inert=true;
    try {
      await validate(value);
      if(!root.isConnected) return;
      if (op==="code") {
        record();
        source.hidden=true;
        btn.innerHTML=icon("code")+"Code";
        load(value);
      } else {
        await commit(value,routes);
      }
    } catch (err) {error(err.message);}
    finally {
      busy=false;
      if (root.isConnected) {root.inert=false;controls();}
    }
  }
  const resize=new ResizeObserver(fit);
  resize.observe(stage);
  viewport.onchange=fit;
  on(dialog,"click",handle);
  on(dialog,"keydown",shortcuts);
  on(dialog,"cancel",event=>{event.preventDefault();close();});
  const cleanup=()=>{
    controller.abort();
    resize.disconnect();
    observer?.disconnect();
    frame.onload=null;
    changes.disconnect();
  };
  const changes=new MutationObserver(()=>{if(!root.isConnected) cleanup();});
  changes.observe(dialog,{childList:true});
  on(dialog,"close",cleanup);
  on(window,"beforeunload",event=>{if(undo.length || !source.hidden){event.preventDefault();event.returnValue="";}});
  load(initial);
}
