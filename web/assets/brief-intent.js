import { surfaceOf } from "./design.js";

export function briefIntent(text, screen, pending) {
  const brief = text.trim().toLowerCase();
  if (pending && (brief === pending.prompt.trim().toLowerCase() || /^(continue|resume)( flow| project| generation)?[.!]?$/.test(brief))) {
    return { mode: "flow", device: pending.device, surface: pending.surface, prompt: pending.prompt };
  }
  const component = /\b(components?|widgets?|ui kit|ui element|standalone button|design system component)\b/.test(brief);
  const website = /\b(web\s?site|landing page|homepage|web page|webpage|storefront|merch(?:andise)?|streetwear|blog|portfolio|marketing site)\b/.test(brief);
  const app = /\b(app|application|ios|android|iphone|dashboard|admin panel|workspace|saas|planner|tracker|crm|inbox|kanban|task tracking|mobile screen)\b/.test(brief);
  const multiple = /\b(pages|screens|destinations|multi-page|multi-screen|flow)\b/.test(brief) ||
    (brief.match(/\b(screen|page)\b/g) ?? []).length > 1;
  const newPage = !multiple && !/\b(this|current|selected|existing) (screen|page)\b/.test(brief) &&
    (/\b(?:add|another|new|extra|additional|one|single|1)\b[^.\n]*?\b(?:screen|page)\b/.test(brief) ||
     /^(?:design|build|create) (?:a |an )?[\w -]{0,45}\b(?:page|screen)\b/.test(brief));
  const revision = screen && !newPage && !/\b(?:pages|screens):|\b(?:new|another) (?:project|website|app|flow)\b/.test(brief) &&
    (/\b(?:update|change|fix|refine|edit|improve|replace|rewrite|adjust|tweak|remove|restyle|redesign|rename|recolor|revise|switch|move|increase|decrease|this page|this screen|make it|make the|headline:)\b/.test(brief) ||
      /^(?:please )?(add|make|use|give|set)\b/.test(brief) && !website && !app && !component);
  const inherit = screen && (revision || newPage && !app && !website && !component);
  const surface = inherit ? surfaceOf(screen) : component ? "component" : website ? "website" : app ? "app" : screen ? surfaceOf(screen) : "website";
  const device = /\b(tablet|ipad)\b/.test(brief) ? "tablet" :
    /\b(mobile|phone|smartphone|ios|iphone|android)\b/.test(brief) ? "mobile" :
    /\b(desktop|laptop|web app|dashboard|workspace|web application|saas)\b/.test(brief) ? "desktop" :
    inherit ? (screen.width < 600 ? "mobile" : screen.width < 1000 ? "tablet" : "desktop") :
    surface === "app" ? "mobile" : "desktop";
  return { surface, device, mode: revision ? "refine" : newPage || component && !/\b(states|variants|components)\b/.test(brief) ? "new" : "flow", prompt: text.trim() };
}
