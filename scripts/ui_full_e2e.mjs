// Full EOI UI E2E: eight workspace kinds are clickable, queryable and executable.
// Usage: node scripts/ui_full_e2e.mjs [baseURL] [tenant] [token]
import fs from "node:fs";
import path from "node:path";

const baseURL = process.argv[2] || "http://127.0.0.1:18100";
const tenant = process.argv[3] || "demo";
const token = process.argv[4] || "config-test-token-0123456789abcdef";
const cdpURL = process.env.EOI_CDP || "http://127.0.0.1:9222";
const outDir = path.resolve("artifacts");

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function pageTarget() {
  const targets = await (await fetch(`${cdpURL}/json`)).json();
  const page = targets.find((t) => t.type === "page");
  if (!page) throw new Error("no Chrome page target");
  return page;
}

const target = await pageTarget();
const ws = new WebSocket(target.webSocketDebuggerUrl);
let seq = 0;
const pending = new Map();
const exceptions = [];

function send(method, params = {}) {
  return new Promise((resolve, reject) => {
    const id = ++seq;
    pending.set(id, { resolve, reject });
    ws.send(JSON.stringify({ id, method, params }));
  });
}

ws.addEventListener("message", (event) => {
  const msg = JSON.parse(event.data);
  if (msg.method === "Runtime.exceptionThrown") {
    exceptions.push(msg.params.exceptionDetails?.exception?.description || msg.params.exceptionDetails?.text);
    return;
  }
  if (!msg.id || !pending.has(msg.id)) return;
  const { resolve, reject } = pending.get(msg.id);
  pending.delete(msg.id);
  if (msg.error) reject(new Error(`${msg.error.code}: ${msg.error.message}`));
  else resolve(msg.result);
});

await new Promise((resolve, reject) => {
  ws.addEventListener("open", resolve, { once: true });
  ws.addEventListener("error", reject, { once: true });
});

async function evaluate(expression, awaitPromise = false) {
  const r = await send("Runtime.evaluate", { expression, returnByValue: true, awaitPromise });
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text);
  return r.result.value;
}

async function waitFor(expression, label, timeout = 8000) {
  const started = Date.now();
  while (Date.now() - started < timeout) {
    if (await evaluate(expression)) return;
    await sleep(150);
  }
  throw new Error(`timeout waiting for ${label}`);
}

async function capture(name) {
  const metrics = await send("Page.getLayoutMetrics");
  const size = metrics.cssContentSize;
  const result = await send("Page.captureScreenshot", {
    format: "png",
    captureBeyondViewport: true,
    clip: { x: 0, y: 0, width: size.width, height: Math.min(size.height, 2200), scale: 1 },
  });
  fs.mkdirSync(outDir, { recursive: true });
  fs.writeFileSync(path.join(outDir, name), Buffer.from(result.data, "base64"));
  console.log("screenshot", name, `${size.width}x${Math.min(size.height, 2200)}`);
  return { name, width: size.width, height: Math.min(size.height, 2200) };
}

await send("Page.enable");
await send("Runtime.enable");
await send("Log.enable");
await send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 1100, deviceScaleFactor: 1, mobile: false });
await send("Page.navigate", { url: `${baseURL}/ui/` });
await sleep(400);
await evaluate(`sessionStorage.setItem('eoi.tenant', ${JSON.stringify(tenant)}); sessionStorage.setItem('eoi.token', ${JSON.stringify(token)}); true`);
await send("Page.reload", { ignoreCache: true });
await waitFor(`document.querySelectorAll('.workspace-item').length >= 8 && !!state.model`, "model loaded");

const model = await evaluate(`({ id: state.model.id, workspaces: state.model.workspaces.map(w => ({ id: w.id, kind: w.kind || '', entity: w.entity })) })`);
console.log("model", model.id, model.workspaces.length);

await evaluate(`document.querySelector('[data-tab="full"]').click(); true`);
await waitFor(`document.querySelectorAll('#workspaceKinds .kind-card').length >= 8`, "kind cards");

const overview = await evaluate(`({ cards: document.querySelectorAll('#workspaceKinds .kind-card').length, clickable: document.querySelectorAll('#workspaceKinds .kind-card').length === 8, titles: [...document.querySelectorAll('#workspaceKinds .kind-card')].map(e => e.innerText.split('\\n')[0]) })`);
console.log("overview", JSON.stringify(overview));
if (!overview.clickable) throw new Error("workspace kind cards are not eight clickable cards");
const shots = [await capture("ui-full-overview.png")];

const checks = [];
const executed = [];
for (const item of model.workspaces) {
  await evaluate(`(() => { const w = state.model.workspaces.find(x => x.id === ${JSON.stringify(item.id)}); selectWorkspace(w); switchTab('work'); return true; })()`);
  await waitFor(`state.workspace && state.workspace.id === ${JSON.stringify(item.id)} && !document.querySelector('#entityBrowser').classList.contains('hidden')`, `workspace ${item.id}`);
  await sleep(350);
  const info = await evaluate(`({
    id: state.workspace.id,
    kind: state.workspace.kind || '',
    entity: state.workspace.entity,
    sections: document.querySelectorAll('#sectionStrip .section-pill').length,
    sectionText: [...document.querySelectorAll('#sectionStrip .section-pill')].map(e => e.innerText.replace(/\\n/g, ' ')),
    rows: document.querySelectorAll('#entityBrowserBody tr').length,
    firstEntity: document.querySelector('#entityInput').value,
    actions: [...document.querySelectorAll('.action-btn')].map(b => b.textContent.trim()),
    detail: document.querySelector('#statePill').textContent,
    formVisible: !document.querySelector('#entityFormCard').classList.contains('hidden'),
    formFields: document.querySelectorAll('#entityFormFields input').length,
  })`);
  checks.push(info);
  console.log("workspace", JSON.stringify(info));
  shots.push(await capture(`ui-ws-${info.kind || info.id}.png`));

  if (info.rows > 0 && info.actions.length > 0) {
    const clicked = await evaluate(`(() => {
      const rows = [...document.querySelectorAll('#entityBrowserBody tr')];
      const first = rows.find(r => !r.classList.contains('row-placeholder'));
      if (first) first.click();
      const b = document.querySelector('.action-btn');
      if (!b) return false;
      b.click(); return true;
    })()`);
    if (!clicked) throw new Error(`no executable action in ${item.id}`);
    await sleep(1300);
    const execution = await evaluate(`({
      workspace: state.workspace.id,
      entity: document.querySelector('#entityInput').value,
      state: document.querySelector('#statePill').textContent,
      result: ((document.querySelector('#resultBox') || {}).innerText || '').slice(0, 500),
    })`);
    if (!execution.result || execution.result.includes('"error"') || execution.result.includes('not yet')) {
      throw new Error(`action failed in ${item.id}: ${execution.result}`);
    }
    executed.push(execution);
    console.log("executed", JSON.stringify(execution));
  }
}

const distinctEntities = new Set(checks.map((c) => c.entity));
if (distinctEntities.size !== 8) throw new Error(`workspaces are not differentiated: ${JSON.stringify(checks.map((c) => [c.id, c.entity]))}`);
const bad = checks.filter((c) => c.sections === 0 || !c.kind || !c.formVisible || c.formFields === 0);
if (bad.length) throw new Error("workspace check failed: " + JSON.stringify(bad));
if (executed.length !== 8) throw new Error(`expected 8 executed actions, got ${executed.length}`);
if (exceptions.length) throw new Error("runtime exceptions: " + exceptions.join("\n"));

// Editable model-driven form: change the manager task owner through Grant -> Execute -> Audit.
await evaluate(`(() => { const w = state.model.workspaces.find(x => x.id === 'manager'); selectWorkspace(w); switchTab('work'); return true; })()`);
await waitFor(`state.workspace && state.workspace.id === 'manager' && document.querySelector('#entityFormFields input[data-field="owner"]')`, "manager form");
const formCheck = await evaluate(`(() => {
  const owner = document.querySelector('#entityFormFields input[data-field="owner"]');
  if (!owner) return { ok: false, error: 'owner input missing' };
  owner.value = 'ui-e2e-owner';
  document.querySelector('#saveFormBtn').click();
  return { ok: true };
})()`);
if (!formCheck.ok) throw new Error(formCheck.error);
await sleep(1400);
const formResult = await evaluate(`({
  owner: (() => { const input = document.querySelector('#entityFormFields input[data-field="owner"]'); return input ? input.value : ''; })(),
  detail: [...document.querySelectorAll('#fieldTable tr')].map(r => r.innerText).join(' | '),
  error: (document.querySelector('#formError') || {}).textContent || '',
  result: ((document.querySelector('#resultBox') || {}).innerText || '').slice(0, 500),
})`);
if (formResult.owner !== 'ui-e2e-owner' || formResult.detail.includes('—') && !formResult.detail.includes('ui-e2e-owner')) {
  throw new Error(`form update failed: ${JSON.stringify(formResult)}`);
}
if (formResult.error) throw new Error(`form error: ${formResult.error}`);
shots.push(await capture("ui-form-edited.png"));

const report = {
  at: new Date().toISOString(),
  baseURL,
  tenant,
  model: model.id,
  overview,
  workspaces: checks,
  distinctEntities: [...distinctEntities],
  executed,
  form: formResult,
  screenshots: shots,
  exceptions,
};
fs.writeFileSync(path.join(outDir, "ui_full_e2e.json"), JSON.stringify(report, null, 2));
console.log("ui_full_e2e ok", JSON.stringify({ workspaces: checks.length, distinctEntities: distinctEntities.size, executed: executed.length, screenshots: shots.length, form: formResult.owner }));
ws.close();
