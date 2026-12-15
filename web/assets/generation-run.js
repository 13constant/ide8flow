import { researchLink } from "./research.js";
import { icon } from "./icons.js";

const $ = id => document.getElementById(id);
const mediaType = "application/x-ndjson";
let latestRun;

function showGenerationActivity() {
  $("generation-empty").hidden = true;
  $("generation-activity").dispatchEvent(new Event("show-generation"));
}

export function clearGenerationActivity() {
  latestRun = undefined;
  $("generation-empty").hidden = false;
  $("generation-toggle").hidden = true;
  $("continue-generation").hidden = true;
  $("generation-events").replaceChildren();
}

export function offerContinuation(pending) {
  const button = $("continue-generation");
  button.hidden = !pending;
  if (!pending) return;
  button.textContent = `Continue · ${pending.remaining} ${pending.remaining === 1 ? "page" : "pages"} left`;
  $("generation-toggle").hidden = false;
  if (!latestRun) {
    $("generation-title").textContent = "Saved plan";
    $("generation-context").textContent = pending.prompt;
    $("generation-state").textContent = "Paused";
    $("generation-state").dataset.state = "stopped";
    $("generation-elapsed").textContent = "";
    $("generation-footer").hidden = true;
  }
  showGenerationActivity();
}

export function startGeneration(title, context) {
  const run = {
    controller: new AbortController(),
    steps: new Map(),
    start: Date.now(),
    state: "running",
    label: "Running",
    cancellable: true
  };
  latestRun = run;
  $("continue-generation").hidden = true;
  $("generation-title").textContent = title;
  $("generation-context").textContent = context;
  $("generation-events").replaceChildren();
  $("generation-toggle").hidden = false;
  const showElapsed = () => {
    const seconds = Math.floor((Date.now() - run.start) / 1000);
    $("generation-elapsed").textContent = `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
  };
  showElapsed();
  run.timer = setInterval(showElapsed, 1000);
  updateGeneration(run, "brief", "Submitting the brief", "ide8flow is sending your brief to the project’s design service.");
  showGenerationActivity();
  return run;
}

function renderState(run) {
  const state = $("generation-state");
  state.dataset.state = run.state;
  state.textContent = run.label;
  const footer = $("generation-footer");
  footer.hidden = !run.cancellable && run.state !== "review";
  const stop = footer.querySelector('[data-action="stop-generation"]');
  stop.hidden = !run.cancellable;
  stop.disabled = run.controller.signal.aborted;
  footer.querySelector('[data-action="review-generation"]').hidden = run.state !== "review";
}

function skillList(skills) {
  const details = document.createElement("details");
  details.className = "generation-skills";
  const summary = document.createElement("summary");
  summary.textContent = `${skills.length} ${skills.length === 1 ? "skill" : "skills"} selected`;
  const list = document.createElement("dl");
  for (const skill of skills) {
    const name = document.createElement("dt");
    name.textContent = "$" + skill.name;
    const description = document.createElement("dd");
    description.textContent = skill.description;
    if (skill.source?.startsWith("https://github.com/")) {
      const link = document.createElement("a");
      link.href = skill.source;
      link.textContent = "GitHub source";
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      description.append(" ", link);
    }
    list.append(name, description);
  }
  details.append(summary, list);
  return details;
}

export function updateGeneration(run, step, title, detail, skills) {
  if (run !== latestRun) return;
  const events = $("generation-events");
  const nearEnd = events.scrollHeight - events.clientHeight - events.scrollTop < 45;
  let entry = run.steps.get(step);
  if (!entry) {
    entry = document.createElement("li");
    entry.className = "generation-step";
    entry.innerHTML = '<span class="step-mark" aria-hidden="true"></span><div><strong></strong><p></p></div>';
    run.steps.set(step, entry);
    events.append(entry);
    $("generation-announcement").textContent = title;
  }
  entry.querySelector("strong").textContent = title;
  const description = entry.querySelector("p");
  description.textContent = detail ?? "";
  if (step === "research" && detail?.includes("https://")) {
    description.replaceChildren();
    for (const line of detail.split("\n")) {
      const link = line.startsWith("https://") && researchLink(line);
      if (link) description.append(link);
      else description.append(document.createTextNode(line + "\n"));
    }
  }
  if (skills?.length && !entry.querySelector("details")) entry.querySelector("div").append(skillList(skills));
  for (const item of run.steps.values()) {
    const current = item === events.lastElementChild && run.state === "running";
    const failed = item === events.lastElementChild && run.state === "error";
    item.dataset.current = String(current);
    item.dataset.error = String(failed);
    item.querySelector(".step-mark").innerHTML = icon(failed || (item === events.lastElementChild && run.state === "stopped") ? "close" : current ? "pulse" : "check");
  }
  if (nearEnd) events.scrollTop = events.scrollHeight;
  renderState(run);
}

export function settleGeneration(run) {
  run.cancellable = false;
  if (run === latestRun) renderState(run);
}

export function finishGeneration(run, state, label, title, detail) {
  clearInterval(run.timer);
  run.cancellable = false;
  run.state = state;
  run.label = label;
  updateGeneration(run, state === "review" ? "review" : "outcome", title, detail);
}

export function stopGeneration() {
  if (!latestRun?.cancellable || latestRun.controller.signal.aborted) return;
  latestRun.controller.abort();
  updateGeneration(latestRun, "cancel", "Stopping the request", "Closing the connection to the design service.");
}

export async function fetchGeneration(path, body, run, onCheckpoint) {
  const response = await fetch(`/api${path}`, {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: mediaType },
    body: JSON.stringify(body),
    signal: run.controller.signal
  });
  if (!response.ok || !response.headers.get("Content-Type")?.startsWith(mediaType)) {
    const result = await response.json();
    if (!response.ok) throw new Error(result.error || "Generation failed.");
    return result;
  }

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let pending = "";
  try {
    while (true) {
      const { done, value } = await reader.read();
      pending += decoder.decode(value, { stream: !done });
      const lines = pending.split("\n");
      pending = lines.pop() ?? "";
      if (done && pending.trim()) lines.push(pending);
      for (const line of lines) {
        if (!line.trim()) continue;
        const event = JSON.parse(line);
        if (event.type === "error") throw new Error(event.error || "Generation failed.");
        if (event.type === "result") return event.result;
        if (event.type === "checkpoint") await onCheckpoint?.(event.result);
        if (event.type === "progress") updateGeneration(run, event.step, event.title, event.detail, event.skills);
      }
      if (done) throw new Error("The generation connection closed before a design was returned.");
    }
  } finally {
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}
