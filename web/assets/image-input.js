import { icon } from "./icons.js";

const types = ["image/jpeg","image/png","image/webp"];
const budget = 3 * 1024 * 1024;
export const homeImageKey = "ide8flow-brief-images";
export const imageOnlyBrief = "Design an editable frontend following the attached visual reference.";
export const fileTypes = types.join(",");

// Normalize pixels locally so camera location and other file metadata stay out
// of prompts. Assets placed in the builder keep transparency and travel in HTML.
export async function readImage(file, asset = false) {
  if (!types.includes(file.type)) throw new Error("Choose a PNG, JPEG or WebP image.");
  if (file.size > 24 * 1024 * 1024) throw new Error("Choose an image under 24 MB.");
  let bitmap;
  try { bitmap = await createImageBitmap(file); }
  catch { throw new Error("Could not read this image. Try a PNG or JPEG."); }
  try {
    const canvas = document.createElement("canvas");
    const scale = Math.min(1, 1920 / Math.max(bitmap.width, bitmap.height));
    canvas.width = Math.max(1, Math.round(bitmap.width * scale));
    canvas.height = Math.max(1, Math.round(bitmap.height * scale));
    const ctx = canvas.getContext("2d");
    if (!asset) {
      ctx.fillStyle = "#fff";
      ctx.fillRect(0,0,canvas.width,canvas.height);
    }
    ctx.drawImage(bitmap,0,0,canvas.width,canvas.height);
    const url = canvas.toDataURL(asset ? "image/webp" : "image/jpeg",.9);
    if (!url.startsWith("data:image/")) throw new Error("Could not process this image.");
    return url;
  } finally { bitmap.close(); }
}

export function imageInput(form, button, strip) {
  strip.replaceChildren();
  form.querySelector("[data-reference-picker]")?.remove();
  const chooser = document.createElement("input");
  chooser.dataset.referencePicker = "";
  chooser.type = "file";
  chooser.accept = fileTypes;
  chooser.multiple = chooser.hidden = true;
  strip.classList.add("reference-strip");
  strip.setAttribute("aria-live","polite");
  strip.after(chooser);
  let files = [], pending = false, version = 0;
  function render(message = "") {
    if (!chooser.isConnected) return;
    strip.replaceChildren();
    for (const [index,url] of files.entries()) {
      const thumb = document.createElement("button");
      thumb.type = "button";
      thumb.title = "Remove reference " + (index+1);
      thumb.setAttribute("aria-label",thumb.title);
      thumb.innerHTML = '<img alt="">' + icon("close");
      thumb.firstChild.src = url;
      thumb.onclick = () => {
        files = files.filter((_,n) => n !== index);
        render();
        button.focus();
      };
      strip.append(thumb);
    }
    if (message || pending || files.length) {
      const note = document.createElement("span");
      note.textContent = message || (pending ? "Preparing images…" : "Reference only · Sent to the selected AI model");
      if (message) note.className = "image-error";
      strip.append(note);
    }
  }
  async function add(list) {
    if (pending || button.disabled) return;
    const token = version;
    pending = true;
    render();
    let message = "";
    try {
      for (const item of list) {
        const data = await readImage(item);
        if (token !== version) return;
        if (files.reduce((sum,s) => sum + s.length, data.length) > budget) {
          throw new Error("This image did not fit. Remove a reference or choose a smaller image.");
        }
        files = files.concat(data);
      }
    } catch (error) { message = error.message; }
    finally { if (version === token) { pending = false; render(message); } }
  }
  button.onclick = () => chooser.click();
  chooser.onchange = () => {
    void add(Array.from(chooser.files));
    chooser.value = "";
  };
  form.onpaste = event => {
    if (!event.clipboardData?.files.length) return;
    event.preventDefault();
    void add(Array.from(event.clipboardData.files));
  };
  form.ondragover = event => {
    if (!event.dataTransfer.types.includes("Files")) return;
    event.preventDefault();
    form.classList.add("drop-reference");
  };
  form.ondragleave = () => form.classList.remove("drop-reference");
  form.ondrop = event => {
    form.classList.remove("drop-reference");
    if (!event.dataTransfer.files.length) return;
    event.preventDefault();
    void add(Array.from(event.dataTransfer.files));
  };
  return {
    get pending() { return pending; },
    get files() { return files; },
    set(filesIn = []) {
      version++;
      pending = false;
      files = filesIn;
      render();
    },
    restore(key) {
      try {
        const items = JSON.parse(sessionStorage.getItem(key) || "[]");
        if (Array.isArray(items)) this.set(items.filter(item => typeof item === "string" && item.startsWith("data:image/jpeg;base64,")));
        sessionStorage.removeItem(key);
      } catch { render("Attach your reference again to continue."); }
    },
    store(key) {
      if (files.length) sessionStorage.setItem(key, JSON.stringify(files));
      else sessionStorage.removeItem(key);
    }
  };
}

export function briefImages(form) {
  return imageInput(form,document.getElementById("attach-image"),document.getElementById("brief-images"));
}
