const paths = {
  ide8flow: '<path d="M12 1.5v21M4.5 7l15 10M4.5 12l15-5M4.5 17l15-5"/>',
  folder: '<path d="M3 6a1 1 0 0 1 1-1h5l2 2h9a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1Z"/>',
  chevron: '<path d="m6 9 6 6 6-6"/>',
  search: '<circle cx="10.5" cy="10.5" r="6.75"/><path d="m15.5 15.5 5 5"/>',
  attach: '<path d="m20 11-8.7 8.7a5.5 5.5 0 0 1-7.8-7.8l9.4-9.4a3.7 3.7 0 0 1 5.2 5.2l-9.4 9.4a1.9 1.9 0 0 1-2.7-2.7l8-8"/>',
  palette: '<path d="M12 3a9 9 0 1 0 0 18c2 0 2.4-1.6 1.6-3-1.2-2 .1-3.5 2.1-3.5H18c2.2 0 3-1.4 3-3.3C21 6.7 17 3 12 3Z"/><g fill="currentColor" stroke="none"><circle cx="7" cy="12" r="1.2"/><circle cx="10" cy="8" r="1.2"/><circle cx="15" cy="8" r="1.2"/></g>',
  settings: '<circle cx="12" cy="12" r="3"/><path d="M10 3h4l.6 2.3 2 .95 2.3-.6 2 3.5-1.7 1.7v2.3l1.7 1.7-2 3.5-2.3-.6-2 .95L14 21h-4l-.6-2.3-2-.95-2.3.6-2-3.5 1.7-1.7v-2.3L3.1 9.15l2-3.5 2.3.6 2-.95L10 3Z"/>',
  down: '<path d="M12 4v15m-5-5 5 5 5-5"/>',
  users: '<circle cx="9" cy="7" r="3"/><path d="M3 20v-2a5 5 0 0 1 5-5h2a5 5 0 0 1 5 5v2m1-16a3 3 0 0 1 0 6m2 3a5 5 0 0 1 3 5v2"/>',
  history: '<path d="M3 12a9 9 0 1 0 3-6l-3 3m0-5v5h5m4-2v5l3 2"/>',
  link: '<path d="m10 13 4-4m-6 7-1 1a3.5 3.5 0 0 1-5-5l4-4a3.5 3.5 0 0 1 5 0m2 0 1-1a3.5 3.5 0 0 1 5 5l-4 4a3.5 3.5 0 0 1-5 0" transform="translate(1 1)"/>',
  play: '<path d="M8 5.5v13l11-6.5z"/>',
  export: '<path d="M12 3v12m-4-4 4 4 4-4M4 16v4a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-4"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  minus: '<path d="M5 12h14"/>',
  monitor: '<rect x="3" y="4" width="18" height="13" rx="2"/><path d="M8 21h8m-4-4v4"/>',
  phone: '<rect x="7" y="2.5" width="10" height="19" rx="2"/><path d="M11 18.5h2"/>',
  arrowUpRight: '<path d="M6 18 18 6M8 6h10v10"/>',
  image: '<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="9.5" r="1.5"/><path d="m4 18 5-5 3 3 4-5 5 5"/>',
  grid: '<rect x="4" y="4" width="16" height="16" rx="2"/><path d="M12 4v16M4 12h16"/>',
  help: '<circle cx="12" cy="12" r="9"/><path d="M9.5 9a2.6 2.6 0 0 1 5 .8c0 1.7-2.5 2.5-2.5 4m0 2.8v.1"/>',
  cursor: '<path d="m5 3 14 10-7 1-3 6Z"/>',
  hand: '<path d="M7 13V6a1.5 1.5 0 0 1 3 0v5-7a1.5 1.5 0 0 1 3 0v7-5a1.5 1.5 0 0 1 3 0v6-2a1.5 1.5 0 0 1 3 0v5a6 6 0 0 1-6 6h-1c-2 0-3.5-1-4.7-2.5L4 14.2a1.6 1.6 0 0 1 2.4-2.1L7 13Z"/>',
  expand: '<path d="M9 4H4v5m11-5h5v5M4 15v5h5m11-5v5h-5"/>',
  pulse: '<path d="M2 12h5l3-9 4 18 3-9h5"/>',
  send: '<path d="M12 20V4m-7 7 7-7 7 7"/>',
  layers: '<path d="m12 3 9 5-9 5-9-5Zm-9 9 9 5 9-5M3 16l9 5 9-5"/>',
  sliders: '<path d="M4 6h5m4 0h7M4 12h10m4 0h2M4 18h3m4 0h9"/><circle cx="11" cy="6" r="2"/><circle cx="16" cy="12" r="2"/><circle cx="9" cy="18" r="2"/>',
  code: '<path d="m8 6-6 6 6 6m8-12 6 6-6 6m-3-15-2 18"/>',
  undo: '<path d="M8 4 4 8l4 4M4 8h10a5 5 0 0 1 0 10h-4"/>',
  redo: '<path d="m16 4 4 4-4 4m4-4H10a5 5 0 0 0 0 10h4"/>',
  copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>',
  close: '<path d="m6 6 12 12M6 18 18 6"/>',
  sidebar: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/>',
  check: '<path d="m5 12 4 4L19 6"/>',
  edit: '<path d="m14 5 5 5M4 20l5-1 11-11a2 2 0 0 0-5-5L4 14z"/>',
  trash: '<path d="M4 7h16m-14 0 1 14h10l1-14M9 7V4h6v3m-5 4v6m4-6v6"/>'
};

function svg(name) {
  return `<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round">${paths[name] ?? ""}</svg>`;
}

export function icon(name) {
  return `<i data-icon="${name}" aria-hidden="true">${svg(name)}</i>`;
}

export function mountIcons(scope = document) {
  scope.querySelectorAll("i[data-icon]:empty").forEach(node => {
    node.innerHTML = svg(node.dataset.icon);
    node.setAttribute("aria-hidden", "true");
  });
}
