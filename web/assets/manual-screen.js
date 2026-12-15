import { api } from "./studio-api.js";
import { openBuilder } from "./builder.js";

export function createManualEditor({dialog,showDialog,closeDialog,activeScreen,current,canEdit,edit,flush,notify,select}) {
  return function buildByHand() {
    const screen = activeScreen(), project = current();
    if (!screen || !canEdit()) return;
    const original = screen.design;
    const before = JSON.stringify(screen.design);
    openBuilder({
      screen, pages:project.screens, dialog, showDialog, closeDialog,
      validate: html => api("/validate-page","POST",{html}),
      async commit(sourceHTML, sourceRoutes) {
        if (!canEdit() || current()!==project || activeScreen()!==screen || JSON.stringify(screen.design)!==before) {
          throw new Error("The page has changed. Reopen it before editing.");
        }
        const next = {...original, sourceHTML, sourceRoutes, title:original.title || screen.name};
        delete next.blocks;
        delete next.order;
        edit(()=>{screen.design=next;select();});
        closeDialog();
        if (await flush()) notify("Page saved. Undo is available on the canvas.");
      }
    });
  };
}
