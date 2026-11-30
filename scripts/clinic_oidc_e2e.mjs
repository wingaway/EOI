// Real OIDC login (Dex) + clinic pilot UI action.
// Usage: node scripts/clinic_oidc_e2e.mjs [baseURL] [cdpURL]
import fs from "node:fs";
import path from "node:path";

const baseURL = process.argv[2] || "http://127.0.0.1:18100";
const cdpURL = process.argv[3] || process.env.EOI_CDP || "http://127.0.0.1:9222";
const outDir = path.resolve("artifacts");
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

const targets = await (await fetch(`${cdpURL}/json`)).json();
const target = targets.find((t) => t.type === "page");
if (!target) throw new Error("no Chrome page target");
const ws = new WebSocket(target.webSocketDebuggerUrl);
let seq = 0;
const pending = new Map();
const exceptions = [];
const send = (method, params = {}) => new Promise((resolve, reject) => {
  const id = ++seq;
  pending.set(id, { resolve, reject });
  ws.send(JSON.stringify({ id, method, params }));
});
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
async function waitFor(expression, label, timeout = 12000) {
  const started = Date.now();
  while (Date.now() - started < timeout) {
    if (await evaluate(expression)) return;
    await sleep(150);
  }
  throw new Error(`timeout waiting for ${label}; url=${await evaluate("location.href")}`);
}
async function capture(name) {
  const metrics = await send("Page.getLayoutMetrics");
  const size = metrics.cssContentSize;
  const result = await send("Page.captureScreenshot", {
    format: "png", captureBeyondViewport: true,
    clip: { x: 0, y: 0, width: size.width, height: Math.min(size.height, 3200), scale: 1 },
  });
  fs.mkdirSync(outDir, { recursive: true });
  fs.writeFileSync(path.join(outDir, name), Buffer.from(result.data, "base64"));
  console.log("screenshot", name, `${size.width}x${Math.min(size.height, 3200)}`);
  return { name, width: size.width, height: Math.min(size.height, 3200) };
}

await send("Page.enable");
await send("Runtime.enable");
await send("Network.enable");
await send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 1100, deviceScaleFactor: 1, mobile: false });
await send("Network.clearBrowserCookies");
await send("Page.navigate", { url: `${baseURL}/ui/` });
await sleep(500);
await evaluate(`sessionStorage.clear(); true`);
await send("Page.navigate", { url: `${baseURL}/auth/oidc/start?tenant=clinic&return=/ui/` });
await sleep(1000);
console.log("login url", await evaluate("location.href"));

const hasLogin = await evaluate(`!!document.querySelector('input[name="login"]')`);
if (!hasLogin) {
  const text = await evaluate(`document.body.innerText.slice(0, 500)`);
  throw new Error(`Dex login form missing: ${text}`);
}
await evaluate(`(() => {
  const login = document.querySelector('input[name="login"]');
  const password = document.querySelector('input[name="password"]');
  const submit = document.querySelector('button[type="submit"], input[type="submit"], #submit-login');
  login.value = 'clinic-admin@example.com';
  password.value = 'pilot-password';
  login.dispatchEvent(new Event('input', { bubbles: true }));
  password.dispatchEvent(new Event('input', { bubbles: true }));
  if (!submit) throw new Error('Dex submit button missing');
  submit.click();
  return true;
})()`);
await waitFor(`location.href.startsWith(${JSON.stringify(baseURL + "/ui/")})`, "OIDC callback back to UI", 15000);
await waitFor(`typeof state !== 'undefined' && !!state.model`, "clinic model loaded", 12000);
const uiState = await evaluate(`({ session: state.session, tenant: state.tenant, actor: state.actor, permissions: state.permissions, csrf: !!state.csrf })`);
console.log("ui state", JSON.stringify(uiState));
const sessionDebug = await evaluate(`fetch('/auth/session', { credentials: 'same-origin' }).then(async r => ({ status: r.status, url: r.url, contentType: r.headers.get('content-type'), text: (await r.text()).slice(0, 300) }))`, true);
console.log("session debug", JSON.stringify(sessionDebug));
const session = await evaluate(`fetch('/auth/session', { credentials: 'same-origin' }).then(r => r.json())`, true);
console.log("session", JSON.stringify(session));
if (session.tenant_id !== "clinic" || session.method !== "session" || !String(session.issuer || "").includes("5556/dex")) throw new Error("OIDC session assertions failed: " + JSON.stringify(session));
if (!(session.permissions || []).includes("clinic.confirm")) throw new Error("clinic.confirm permission missing");
const roles = session.roles || [];
if (new Set(roles).size !== roles.length) throw new Error("OIDC session roles are not unique: " + JSON.stringify(roles));
console.log("roles", JSON.stringify({ unique: true, values: roles }));

await waitFor(`state.workspace && state.workspace.id === 'clinic-ops' && document.querySelectorAll('#entityBrowserBody tr').length >= 20`, "clinic visits", 12000);
const overview = await evaluate(`({
  model: state.model.id,
  workspace: state.workspace.id,
  kind: state.workspace.kind,
  entity: state.workspace.entity,
  rows: document.querySelectorAll('#entityBrowserBody tr').length,
  sections: document.querySelectorAll('#sectionStrip .section-pill').length,
  formFields: document.querySelectorAll('#entityFormFields input').length,
  meta: document.querySelector('#entityBrowserMeta').innerText,
})`);
console.log("overview", JSON.stringify(overview));
if (overview.entity !== "ClinicVisit" || overview.rows < 20 || overview.sections < 6) throw new Error("clinic overview assertions failed");
const shots = [await capture("ui-ws-clinic-ops.png")];

const selectResult = await evaluate(`(() => {
  const rows = [...document.querySelectorAll('#entityBrowserBody tr')];
  const row = rows.find(r => {
    const cells = r.cells || [];
    return cells.length && (cells[cells.length - 1].innerText || '').trim().toLowerCase() === 'scheduled';
  });
  if (!row) return { ok: false, error: 'no scheduled visit row' };
  row.click();
  return { ok: true, text: row.innerText.replace(/\\s+/g, ' ').trim() };
})()`);
if (!selectResult.ok) throw new Error(selectResult.error);
await sleep(900);
const before = await evaluate(`({ entity: document.querySelector('#entityInput').value, state: document.querySelector('#statePill').innerText, formFields: document.querySelectorAll('#entityFormFields input').length, actions: [...document.querySelectorAll('.action-btn')].map(b => ({ text: b.innerText.replace(/\\s+/g, ' ').trim(), disabled: b.disabled })) })`);
console.log("before", JSON.stringify(before));
if (before.state.toLowerCase() !== "scheduled") throw new Error("selected visit is not scheduled: " + JSON.stringify(before));
if (before.formFields === 0) throw new Error("clinic entity form did not render: " + JSON.stringify(before));

await evaluate(`(() => {
  const b = [...document.querySelectorAll('.action-btn')].find(x => x.innerText.includes('ConfirmVisit') && !x.disabled);
  if (!b) throw new Error('ConfirmVisit action not available');
  b.click();
  return true;
})()`);
await sleep(1500);
const after = await evaluate(`({
  entity: document.querySelector('#entityInput').value,
  state: document.querySelector('#statePill').innerText,
  result: ((document.querySelector('#resultBox') || {}).innerText || '').slice(0, 600),
})`);
console.log("after", JSON.stringify(after));
if (after.state.toLowerCase() !== "confirmed") throw new Error("ConfirmVisit did not reach confirmed: " + JSON.stringify(after));
if (after.result.includes('"error"') || after.result.includes('not yet')) throw new Error("ConfirmVisit failed: " + after.result);
shots.push(await capture("ui-clinic-confirmed.png"));

const formEdit = await evaluate(`(() => {
  const input = document.querySelector('#entityFormFields input[data-field="amount"]');
  if (!input) return { ok: false, error: 'amount field missing' };
  input.value = '490';
  input.dispatchEvent(new Event('input', { bubbles: true }));
  document.querySelector('#saveFormBtn').click();
  return { ok: true };
})()`);
if (!formEdit.ok) throw new Error(formEdit.error);
await sleep(1600);
const afterForm = await evaluate(`({
  amount: (() => { const input = document.querySelector('#entityFormFields input[data-field="amount"]'); return input ? input.value : ''; })(),
  detail: [...document.querySelectorAll('#fieldTable tr')].map(r => r.innerText.replace(/\\s+/g, ' ').trim()).join(' | '),
  error: (document.querySelector('#formError') || {}).textContent || '',
  result: ((document.querySelector('#resultBox') || {}).innerText || '').slice(0, 600),
})`);
console.log("form", JSON.stringify(afterForm));
if (afterForm.amount !== "490" || afterForm.error) throw new Error("clinic form update failed: " + JSON.stringify(afterForm));
if (afterForm.result.includes('"error"')) throw new Error("clinic form result error: " + afterForm.result);
shots.push(await capture("ui-clinic-form.png"));

const report = {
  at: new Date().toISOString(),
  baseURL,
  oidc: { tenant: session.tenant_id, actor: session.actor_id, method: session.method, issuer: session.issuer, roles: session.roles, roles_unique: new Set(session.roles || []).size === (session.roles || []).length, permissions: session.permissions },
  overview,
  action: { before, after },
  form: afterForm,
  screenshots: shots,
  exceptions,
};
if (exceptions.length) throw new Error("runtime exceptions: " + exceptions.join("\n"));
fs.writeFileSync(path.join(outDir, "clinic_oidc_e2e.json"), JSON.stringify(report, null, 2));
console.log("clinic_oidc_e2e ok", JSON.stringify({ tenant: session.tenant_id, entity: after.entity, state: after.state, screenshots: shots.length }));
ws.close();
