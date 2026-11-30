// Headless Chrome CDP smoke test for the EOI operator console.
// Usage: node scripts/ui_smoke.mjs [baseURL] [tenant] [token] [entityID]
import fs from "node:fs";
import path from "node:path";

const baseURL = process.argv[2] || "http://127.0.0.1:8099";
const tenant = process.argv[3] || "demo";
const token = process.argv[4] || "local-dev-token-0123456789abcdef";
const entityID = process.argv[5] || "ui-o2";
const outDir = path.resolve("artifacts");

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function pageTarget() {
  const targets = await (await fetch("http://127.0.0.1:9222/json")).json();
  const page = targets.find((t) => t.type === "page");
  if (!page) throw new Error("no Chrome page target");
  return page;
}

const target = await pageTarget();
const ws = new WebSocket(target.webSocketDebuggerUrl);
let seq = 0;
const pending = new Map();

function send(method, params = {}) {
  return new Promise((resolve, reject) => {
    const id = ++seq;
    pending.set(id, { resolve, reject });
    ws.send(JSON.stringify({ id, method, params }));
  });
}

ws.addEventListener("message", (event) => {
  const msg = JSON.parse(event.data);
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

await send("Page.enable");
await send("Runtime.enable");
await send("Network.enable");
await send("Network.clearBrowserCookies");
await send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 1100, deviceScaleFactor: 1, mobile: false });
await send("Page.navigate", { url: `${baseURL}/ui/` });
await sleep(600);
await send("Runtime.evaluate", {
  expression: `sessionStorage.setItem('eoi.tenant', ${JSON.stringify(tenant)}); sessionStorage.setItem('eoi.token', ${JSON.stringify(token)}); true`,
});
await send("Page.reload", { ignoreCache: true });
await sleep(1800);

const connected = await send("Runtime.evaluate", {
  expression: `(document.querySelectorAll('.workspace-item').length > 0) && !document.querySelector('#modelPanel').classList.contains('hidden')`,
  returnByValue: true,
});
if (!connected.result.value) {
  const text = await send("Runtime.evaluate", { expression: "document.body.innerText", returnByValue: true });
  throw new Error("UI did not connect:\n" + text.result.value);
}

async function capture(name) {
  const metrics = await send("Page.getLayoutMetrics");
  const size = metrics.cssContentSize;
  const result = await send("Page.captureScreenshot", {
    format: "png",
    captureBeyondViewport: true,
    clip: { x: 0, y: 0, width: size.width, height: Math.min(size.height, 1800), scale: 1 },
  });
  fs.mkdirSync(outDir, { recursive: true });
  fs.writeFileSync(path.join(outDir, name), Buffer.from(result.data, "base64"));
  console.log("screenshot", path.join(outDir, name), `${size.width}x${Math.min(size.height, 1800)}`);
}

await capture("ui-console-connected.png");

await send("Runtime.evaluate", {
  expression: `(() => { const input = document.querySelector('#entityInput'); input.value = ${JSON.stringify(entityID)}; document.querySelector('#loadEntityBtn').click(); return true; })()`,
});
await sleep(1200);
await capture("ui-console-workspace.png");

const clicked = await send("Runtime.evaluate", {
  expression: `(() => { const btn = [...document.querySelectorAll('.action-btn')].find(b => b.textContent.includes('ConfirmOrder')); if (!btn) return false; btn.click(); return true; })()`,
  returnByValue: true,
});
if (clicked.result.value) {
  await sleep(1800);
  await capture("ui-console-result.png");
  console.log("executed ConfirmOrder through UI");
} else {
  console.log("ConfirmOrder action was not available for entity", entityID);
}

await send("Runtime.evaluate", { expression: `document.querySelector('[data-tab="audit"]').click(); true` });
await sleep(1200);
await capture("ui-console-audit.png");

await send("Runtime.evaluate", { expression: `document.querySelector('[data-tab="billing"]').click(); true` });
await sleep(1200);
await capture("ui-console-billing.png");
const billing = await send("Runtime.evaluate", {
  expression: `({ plan: document.querySelector('#billingPlan').innerText, quota: document.querySelector('#quotaLabel').innerText, invoices: document.querySelectorAll('#invoiceBody tr').length })`,
  returnByValue: true,
});
console.log("billing", JSON.stringify(billing.result.value));

const platformVisible = await send("Runtime.evaluate", {
  expression: `!document.querySelector('#platformTabButton').classList.contains('hidden')`,
  returnByValue: true,
});
if (platformVisible.result.value) {
  await send("Runtime.evaluate", { expression: `document.querySelector('[data-tab="platform"]').click(); true` });
  await sleep(1200);
  await capture("ui-console-platform.png");
  const platform = await send("Runtime.evaluate", {
    expression: `({ cards: document.querySelectorAll('#platformOverview .overview-card').length, tenants: document.querySelectorAll('#tenantBody tr').length, jobs: document.querySelectorAll('#providerJobBody tr').length })`,
    returnByValue: true,
  });
  console.log("platform", JSON.stringify(platform.result.value));
}

const summary = await send("Runtime.evaluate", {
  expression: `({ title: document.querySelector('#wsName').textContent, state: document.querySelector('#statePill').textContent, actions: [...document.querySelectorAll('.action-btn')].map(b => b.textContent.trim()), rows: document.querySelectorAll('#auditBody tr').length })`,
  returnByValue: true,
});
console.log(JSON.stringify(summary.result.value));
ws.close();
