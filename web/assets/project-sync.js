import { api } from "./studio-api.js";

// Source strings are immutable. Keep references instead of encoding every
// page of HTML on each keystroke or retaining mutable screen objects.
export function screenStamp(screen) {
  return {
    html: screen.design.sourceHTML,
    properties: JSON.stringify({ ...screen, design: { ...screen.design, sourceHTML: undefined } })
  };
}

export function unchanged(a, b) {
  return a && b && a.html === b.html && a.properties === b.properties;
}

function snapshot({ id, name, brief, screens, revision }) {
  return { id, name, brief, revision, pages: new Map(screens.map(page => [page.id, screenStamp(page)])) };
}

export function createProjectSync() {
  let base;
  let stopWatching;
  function remember(project) {
    base = project && snapshot(project);
  }
  async function save(project) {
    const before = base;
    const next = snapshot(project);
    const url = `/projects/${project.id}`;
    let result;
    if (before?.id !== project.id || before.revision !== next.revision) {
      result = await api(url, "PUT", project);
    } else {
      const patch = { revision: before.revision };
      if (before.name !== next.name) patch.name = next.name;
      if (before.brief !== next.brief) patch.brief = next.brief;
      const previous = Array.from(before.pages.keys());
      const order = Array.from(next.pages.keys());
      if (order.length !== previous.length || order.some((id, i) => previous[i] !== id)) patch.order = order;
      const changed = project.screens.filter(s => !unchanged(before.pages.get(s.id), next.pages.get(s.id)));
      if (changed.length) patch.screens = changed;
      if (Object.keys(patch).length === 1) return project;
      // api encodes the request synchronously. Edits during the save are
      // compared with this exact snapshot on the next pass.
      result = await api(url, "PATCH", patch);
    }
    if (base === before) base = { ...next, revision: result.revision };
    return result;
  }
  function watch(id, refresh) {
    stopWatching?.();
    if (!id) return;
    let stream, timer;
    const check = signal => refresh(signal).catch(() => {});
    const poll = () => {
      if (timer) return;
      void check();
      timer = setInterval(() => void check(), 6000);
    };
    function stopPolling() {
      clearInterval(timer);
      timer = null;
    }
    function pause() {
      stream?.close();
      stream = null;
      stopPolling();
    }
    function connect() {
      pause();
      if (document.hidden) return;
      if (!window.EventSource) return poll();
      stream = new EventSource(`/api/projects/${id}/events`);
      stream.onmessage = event => {
        stopPolling();
        void check(JSON.parse(event.data));
      };
      stream.addEventListener("revoked", () => { pause(); void check(); });
      stream.onerror = poll;
    }
    document.addEventListener("visibilitychange", connect);
    window.addEventListener("pagehide", pause);
    window.addEventListener("pageshow", connect);
    stopWatching = () => {
      pause();
      document.removeEventListener("visibilitychange", connect);
      window.removeEventListener("pagehide", pause);
      window.removeEventListener("pageshow", connect);
    };
    connect();
  }
  return { remember, save, watch };
}

export async function projectStatus(id) {
  const check = await fetch(`/api/projects/${id}`, { method: "HEAD", cache: "no-store" });
  if (!check.ok) throw Object.assign(new Error("Could not check project access."), { status: check.status });
  return { role: check.headers.get("X-Project-Role"), revision: Number(check.headers.get("X-Project-Revision")) };
}
