import { enableResize } from "./sidebar-resize.js";

const $ = id => document.getElementById(id);
const preference = "spindle-sidebar-collapsed";

function reveal(listId) {
  const list = $(listId);
  const row = list.querySelector(".active:not([hidden])");
  if (!row || !list.clientHeight) return;
  const bounds = list.getBoundingClientRect();
  const active = row.getBoundingClientRect();
  if (active.top < bounds.top) list.scrollTop += active.top - bounds.top;
  else if (active.bottom > bounds.bottom) list.scrollTop += active.bottom - bounds.bottom;
}

export function createSidebar(setDrawer) {
  enableResize();
  const mobile = matchMedia("(max-width: 940px)");
  const sidebar = $("left-panel");
  const toggle = $("sidebar-toggle");
  const body = $("sidebar-body");
  const search = $("sidebar-search");
  const activity = $("generation-activity");
  const tabs = [$("project-tab"), $("generation-tab")];
  let selected = "project";
  let following = true;
  const groups = Array.from(sidebar.querySelectorAll("[data-group]"), section => {
    const button = section.querySelector("h2 button");
    const list = $(button.getAttribute("aria-controls"));
    return { section, button, list, counter: button.querySelector(".group-count") };
  });

  if (/Mac|iPhone|iPad/.test(navigator.platform)) $("sidebar-search-key").textContent = "⌘ K";

  function refresh() {
    const query = search.value.trim().toLowerCase();
    const searching = !!query;
    const hasScreens = !!$("screen-list").querySelector(".screen-row");
    let matches = 0;
    $("sidebar-search-key").hidden = !!search.value;
    $("clear-search").hidden = !search.value;
    for (const group of groups) {
      const { section, button, list, counter } = group;
      const name = section.dataset.group;
      const rows = list.querySelectorAll(".screen-row, .layer-row");
      let count = 0;
      for (const row of rows) {
        row.hidden = searching && !row.textContent.toLowerCase().includes(query);
        if (!row.hidden) count++;
      }
      matches += count;
      if (counter) {
        const settings = list.querySelector('.layer-row[data-id=""]:not([hidden])');
        counter.textContent = (count - (settings ? 1 : 0)) || "";
      }
      section.hidden = searching && (name === "system" || !count);
      button.disabled = searching;
      const expanded = group.expanded ?? (hasScreens || name === "screens");
      list.hidden = !expanded && !button.disabled;
      button.setAttribute("aria-expanded", String(!list.hidden));
    }
    $("search-status").hidden = !searching || matches > 0;
  }

  const events = $("generation-events");
  function display(tab, expanded) {
    if (!activity.hidden && !body.hidden && events.clientHeight) {
      following = events.scrollHeight - events.clientHeight - events.scrollTop < 45;
    }
    selected = tab;
    const collapsed = !expanded && !mobile.matches;
    document.body.classList.toggle("sidebar-collapsed", collapsed);
    body.hidden = collapsed;
    $("project-tools").hidden = selected !== "project";
    activity.hidden = selected !== "generation";
    for (const button of tabs) {
      const current = button.id === selected + "-tab";
      button.setAttribute("aria-selected", String(!collapsed && current));
      button.tabIndex = current ? 0 : -1;
    }
    $("generation-toggle").setAttribute("aria-expanded", String(!collapsed && !activity.hidden));
    toggle.title = collapsed ? "Expand sidebar" : "Collapse sidebar";
    toggle.setAttribute("aria-label", toggle.title);
    toggle.setAttribute("aria-expanded", String(!collapsed));
    if (collapsed) return;
    if (!activity.hidden && following) events.scrollTop = events.scrollHeight;
    else if (!search.value) reveal("screen-list");
  }

  function open(tab, remember = false) {
    if (mobile.matches) setDrawer(true);
    else if (remember) localStorage.setItem(preference, "false");
    display(tab, true);
  }

  function close() {
    if (mobile.matches) {
      setDrawer(false);
      $("toggle-screens").focus();
    } else {
      localStorage.setItem(preference, "true");
      display(selected, false);
      $(selected + "-tab").focus();
    }
  }

  function syncMode() {
    display(selected, localStorage.getItem(preference) === "false");
  }

  function focusSearch() {
    open("project");
    search.focus();
    search.select();
  }

  for (const group of groups) {
    group.button.addEventListener("click", () => {
      group.expanded = group.list.hidden;
      refresh();
      if (group.expanded) reveal(group.list.id);
    });
  }

  for (const tab of tabs) {
    const name = tab === tabs[0] ? "project" : "generation";
    tab.addEventListener("click", () => {
      if (selected === name && !body.hidden) close();
      else open(name, true);
    });
    tab.addEventListener("keydown", event => {
      if (!["ArrowUp", "ArrowDown", "Home", "End"].includes(event.key)) return;
      event.preventDefault();
      const first = event.key === "Home" || (event.key !== "End" && tab === tabs[1]);
      open(first ? "project" : "generation", true);
      tabs[first ? 0 : 1].focus();
    });
  }
  activity.addEventListener("show-generation", () => {
    following = true;
    open("generation");
  });
  $("write-brief").addEventListener("click", () => {
    close();
    $("prompt").focus();
  });
  toggle.addEventListener("click", () => {
    if (body.hidden) open(selected, true);
    else close();
  });
  mobile.addEventListener("change", syncMode);
  search.addEventListener("input", refresh);
  search.parentElement.addEventListener("click", () => search.focus());
  $("clear-search").addEventListener("click", () => {
    search.value = "";
    refresh();
    search.focus();
  });
  body.addEventListener("keydown", event => {
    if (event.isComposing) return;
    const input = event.target === search;
    if (input && event.key === "Enter") {
      event.preventDefault();
      body.querySelector(".sidebar-group:not([hidden]) :is(.screen-row, .layer-row):not([hidden])")?.click();
    }
    if (!["ArrowUp", "ArrowDown"].includes(event.key)) return;
    const rows = Array.from(body.querySelectorAll(".screen-row, .layer-row")).filter(row => row.getClientRects().length);
    const index = rows.indexOf(event.target);
    if (!input && index === -1) return;
    event.preventDefault();
    const next = input && event.key === "ArrowUp" ? rows.length - 1 : index + (event.key === "ArrowUp" ? -1 : 1);
    if (next < 0 && search.getClientRects().length) search.focus();
    else rows[next]?.focus();
  });
  document.addEventListener("keydown", event => {
    if (event.defaultPrevented || event.isComposing || $("dialog").open) return;
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") {
      event.preventDefault();
      focusSearch();
    } else if (event.key === "Escape" && sidebar.contains(event.target)) {
      if (search.value && selected === "project") $("clear-search").click();
      else if (!body.hidden) close();
    }
  });
  document.addEventListener("pointerdown", event => {
    if (mobile.matches && sidebar.classList.contains("open") && !sidebar.contains(event.target)
      && !$("toggle-screens").contains(event.target) && !$("dialog").open) setDrawer(false);
  });
  body.addEventListener("click", event => {
    if (search.value && event.target.closest(".screen-row, .layer-row")) {
      search.value = "";
      refresh();
    }
  });

  syncMode();
  return {
    refresh, reveal, open, close,
    reset() {
      for (const group of groups) group.expanded = undefined;
      search.value = "";
      selected = "project";
      syncMode();
    },
    account(email, role) {
      $("account-avatar").textContent = Array.from(email || "G")[0].toUpperCase();
      const access = { owner: "Project owner", edit: "Editor", view: "Viewer" }[role] ?? "Account";
      $("account-button").dataset.hint = email ? email + " · " + access : "Guest · Sign in or create account";
    }
  };
}
