import { api } from "./studio-api.js";
import { escapeHTML as e } from "./design.js";

const $ = id => document.getElementById(id);
export let hasAI = false;
export let aiStatus = { provider: "local", model: "" };
let openRouterModels = [];

export function setAIStatus(status) {
  aiStatus = status;
  hasAI = status.provider !== "local";
  const label = status.reconnect ? "Reconnect OpenRouter" :
    status.provider === "openrouter" ? `OpenRouter · ${status.model}` : hasAI ? "AI design agent" : "Local layout builder";
  const indicator = $("generator-status");
  const name = document.createElement("span");
  name.className = "model-label";
  name.textContent = label;
  indicator.replaceChildren(document.createElement("span"), name);
  indicator.disabled = false;
  indicator.setAttribute("aria-label", `AI model settings: ${label}`);
  indicator.title = status.provider === "local" ? "Configure AI · Local layout builder" : label;
}

function updateModelPrice(input) {
  const match = openRouterModels.find(item => item.id === input.value.trim());
  const price = $("router-model-price");
  const figures = [match?.prompt, match?.completion];
  if (!figures.every(value => typeof value === "string" && value.length && Number.isFinite(Number(value)) && Number(value) >= 0)) {
    price.textContent = match?.vision ? "Supports image references" : "";
    return;
  }
  const usd = new Intl.NumberFormat(undefined, { style: "currency", currency: "USD", maximumFractionDigits: 4 });
  price.textContent = (match?.vision ? 'Image input · ' : '') + `Per million tokens · ${usd.format(Number(figures[0]) * 1e6)} input · ${usd.format(Number(figures[1]) * 1e6)} output`;
}

export async function openModelSettings(showDialog, button) {
  const configured = aiStatus.provider === "openrouter";
  showDialog("model-settings", "AI model · OpenRouter", `
    <form id="openrouter-settings" data-form="openrouter-settings">
      <div class="fields">
        <label class="field"><span>OpenRouter API key</span><input name="key" type="password" maxlength="512" autocomplete="new-password" spellcheck="false" aria-describedby="router-key-note"></label>
        <p id="router-key-note" class="model-note"></p>
        <label class="field"><span>Model</span><input id="router-model" name="model" list="router-models" value="${configured ? e(aiStatus.model) : ""}" placeholder="Search models or enter a model ID" maxlength="192" required autocomplete="off" spellcheck="false"></label>
        <datalist id="router-models"></datalist>
        <label class="vision-filter"><input type="checkbox" id="vision-filter"> Show models with image input only</label>
        <p id="router-catalog" role="status">Loading OpenRouter models…</p>
        <p id="router-model-price" class="model-price"></p>
      </div>
      <p class="form-error" role="alert"></p>
      <p id="router-test-status" role="status"></p>
      <div class="dialog-actions model-actions">
        <a class="studio-home-link" id="router-get-key" href="https://openrouter.ai/settings/keys" target="_blank" rel="noopener noreferrer">Get an API key</a>
        ${button("disconnect-model", "Disconnect")}
        ${button("test-model", "Test model")}
        <button class="button primary" type="submit">Use model</button>
      </div>
      <p class="model-note">ide8flow saves the key for this Studio session, including across server restarts. Test model sends a short request to OpenRouter.</p>
    </form>`);
  const form = $("openrouter-settings");
  const input = $("router-model");
  const list = $("router-models");
  const key = form.elements.key;
  const showConnection = status => {
    const saved = status.provider === "openrouter" && !status.reconnect;
    key.required = !saved;
    key.placeholder = saved ? "Paste a new key to replace the saved key" : "Paste your OpenRouter API key";
    $("router-key-note").textContent = saved ? "A key is saved. Leave this field blank to keep it." :
      status.reconnect ? "Enter your API key again to reconnect the saved model." : "";
    $("router-get-key").hidden = saved;
    form.querySelector('[data-action="disconnect-model"]').hidden = status.provider !== "openrouter";
  };
  showConnection(aiStatus);
  input.addEventListener("input", () => {
    updateModelPrice(input);
    $("router-test-status").textContent = "";
  });
  key.addEventListener("input", () => { $("router-test-status").textContent = ""; });
  const priorModel = input.value;
  const connection = api("/ai/openrouter").then(status => {
    if (!form.isConnected) return;
    setAIStatus(status);
    showConnection(status);
    if (input.value === priorModel && status.model) input.value = status.model;
    updateModelPrice(input);
  }).catch(error => {
    if (form.isConnected) form.querySelector(".form-error").textContent = error.message;
  });
  const catalog = api("/ai/openrouter/models").then(models => {
    if (!form.isConnected) return;
    openRouterModels = models;
    const filter = $("vision-filter");
    const listModels = () => list.replaceChildren(...openRouterModels.filter(item => !filter.checked || item.vision)
      .map(item => new Option((item.name || item.id) + (item.vision ? " · Image input" : ""), item.id)));
    filter.onchange = listModels;
    listModels();
    $("router-catalog").textContent = openRouterModels.length ? "Choose a model for writing HTML and CSS." : "Enter an OpenRouter model ID directly.";
    updateModelPrice(input);
  }).catch(error => {
    if (form.isConnected) $("router-catalog").textContent = error.message;
  });
  await Promise.all([connection, catalog]);
}

export async function testSelectedModel() {
  const form = $("openrouter-settings");
  if (!form.reportValidity()) return;
  const values = Object.fromEntries(new FormData(form));
  const status = $("router-test-status");
  const control = form.querySelector('[data-action="test-model"]');
  control.disabled = true;
  form.querySelector(".form-error").textContent = "";
  status.textContent = "Testing model…";
  try {
    await api("/ai/openrouter/test", "POST", values);
    if (form.elements.key.value === values.key && form.elements.model.value === values.model) {
      status.textContent = "Connection passed. The model returned text.";
    }
  } catch (error) {
    if (form.elements.key.value === values.key && form.elements.model.value === values.model) {
      status.textContent = error.message;
    }
  } finally {
    control.disabled = false;
  }
}
