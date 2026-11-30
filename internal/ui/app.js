const LANG_KEY = "eoi.lang";
const lang = localStorage.getItem(LANG_KEY) === "zh" ? "zh" : "en";
const ZH = (window.EOI_I18N && window.EOI_I18N.zh) || {};
document.documentElement.lang = lang;

function t(text, ...args) {
  if (text === undefined || text === null) return text;
  let out = String(text);
  if (lang === "zh" && ZH[out]) out = ZH[out];
  args.forEach((value, index) => {
    out = out.split(`{${index}}`).join(String(value));
  });
  return out;
}

function applyStaticI18n() {
  document.title = t("EOI Core · Enterprise Operating Kernel");
  for (const el of document.querySelectorAll("[data-i18n]")) {
    el.textContent = t(el.dataset.i18n);
  }
  for (const el of document.querySelectorAll("[data-i18n-placeholder]")) {
    el.setAttribute("placeholder", t(el.dataset.i18nPlaceholder));
  }
  const enButton = $("langEn");
  const zhButton = $("langZh");
  if (enButton) enButton.classList.toggle("active", lang === "en");
  if (zhButton) zhButton.classList.toggle("active", lang === "zh");
}

function setLanguage(next) {
  localStorage.setItem(LANG_KEY, next === "zh" ? "zh" : "en");
  location.reload();
}

const state = {
  tenant: sessionStorage.getItem("eoi.tenant") || "",
  token: sessionStorage.getItem("eoi.token") || "",
  session: false,
  csrf: "",
  permissions: [],
  actor: "",
  model: null,
  schema: null,
  workspace: null,
  entityId: "",
  plans: [],
  busy: false,
};

const demoEntities = {
  sales_order: "o1",
  service_ticket: "s1",
  equipment_maintenance: "m1",
};

const $ = (id) => document.getElementById(id);

function node(tag, className, text) {
  const el = document.createElement(tag);
  if (className) el.className = className;
  if (text !== undefined && text !== null) el.textContent = t(text);
  return el;
}

function setText(id, text) {
  const el = $(id);
  if (el) el.textContent = t(text);
}

function showToast(message, isError = false) {
  const toast = $("toast");
  toast.textContent = t(message);
  toast.className = "toast" + (isError ? " err" : "");
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => { toast.className = "toast hidden"; }, 4200);
}

function apiPath(path) {
  return `/v1/tenants/${encodeURIComponent(state.tenant)}${path}`;
}

async function api(path, options = {}) {
  const method = options.method || "GET";
  const headers = { "Accept": "application/json" };
  if (state.session) {
    if (method !== "GET" && method !== "HEAD") headers["X-CSRF-Token"] = state.csrf;
  } else {
    headers["Authorization"] = `Bearer ${state.token}`;
    headers["X-Tenant-ID"] = state.tenant;
  }
  if (options.body !== undefined) headers["Content-Type"] = "application/json";
  let response;
  try {
    response = await fetch(apiPath(path), {
      method,
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      credentials: "same-origin",
    });
  } catch (err) {
    return { ok: false, status: 0, error: "Network unreachable" };
  }
  let data = null;
  const text = await response.text();
  if (text) {
    try { data = JSON.parse(text); } catch { data = { raw: text }; }
  }
  if (!response.ok) {
    const message = data && (data.error || data.raw) ? (data.error || data.raw) : `HTTP ${response.status}`;
    return { ok: false, status: response.status, error: message, data };
  }
  return { ok: true, status: response.status, data };
}

function id(prefix) {
  if (globalThis.crypto && globalThis.crypto.randomUUID) return `${prefix}-${globalThis.crypto.randomUUID()}`;
  return `${prefix}-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function setConnection(text, kind) {
  const el = $("connectionState");
  el.textContent = t(text);
  el.className = "connection-state" + (kind ? " " + kind : "");
}

function renderModel() {
  const model = state.model;
  if (!model) return;
  $("modelPanel").classList.remove("hidden");
  const meta = $("modelMeta");
  meta.replaceChildren();
  meta.appendChild(node("strong", "", model.id));
  meta.appendChild(document.createTextNode(`v${model.version}`));
  const br = document.createElement("br");
  meta.appendChild(br);
  meta.appendChild(document.createTextNode(`digest ${String(model.digest).slice(0, 16)}…`));
  meta.appendChild(document.createElement("br"));
  meta.appendChild(document.createTextNode(t("{0} entities · {1} workspaces · {2} commands", model.entities.length, model.workspaces.length, model.commands.length)));

  const list = $("workspaceList");
  list.replaceChildren();
  for (const ws of model.workspaces) {
    const button = node("button", "workspace-item");
    const copy = node("div");
    copy.appendChild(node("div", "ws-name", t(ws.name)));
    copy.appendChild(node("div", "ws-entity", `${ws.entity} · ${ws.roles.join(" / ")}`));
    button.appendChild(copy);
    button.appendChild(node("span", "ws-role", ws.roles[0] || "—"));
    button.addEventListener("click", () => selectWorkspace(ws));
    list.appendChild(button);
  }
  const select = $("createEntityType");
  select.replaceChildren();
  for (const entity of model.entities) {
    const option = node("option", "", entity.name);
    option.value = entity.name;
    select.appendChild(option);
  }
  $("actorBadge").textContent = `${state.tenant}${state.actor ? " · " + state.actor : ""}`;
  queueMicrotask(restoreWorkspaceFromHash);
}

async function connect() {
  const tenant = state.session ? state.tenant : $("tenantInput").value.trim();
  const token = state.session ? "" : $("tokenInput").value.trim();
  if (!tenant || (!state.session && !token)) {
    showToast("Enter a tenant ID and access token", true);
    return;
  }
  state.tenant = tenant;
  if (!state.session) {
    state.token = token;
    sessionStorage.setItem("eoi.tenant", tenant);
    sessionStorage.setItem("eoi.token", token);
  }
  setConnection("Connecting…", "");
  $("connectBtn").disabled = true;
  const result = await api("/model");
  $("connectBtn").disabled = false;
  if (!result.ok) {
    setConnection(result.status === 401 ? "Authentication failed" : t("Connection failed · {0}", result.error), "err");
    $("healthBadge").className = "badge err";
    $("healthBadge").textContent = t("Connection failed");
    showToast(result.error, true);
    return;
  }
  state.model = result.data;
  setConnection(t("Connected · {0}", tenant), "ok");
  $("healthBadge").className = "badge ok";
  $("healthBadge").textContent = t("Kernel online");
  $("emptyState").classList.add("hidden");
  $("workspacePanel").classList.remove("hidden");
  renderModel();
  const first = result.data.workspaces[0];
  if (first) selectWorkspace(first);
  showToast(t("Model loaded {0}", result.data.id));
  await probeCommercial();
  await loadFullData();
}

function selectWorkspace(ws) {
  if (!state.workspace || state.workspace.id !== ws.id) state.entityId = "";
  state.workspace = ws;
  state.schema = null;
  $("entityFormCard").classList.add("hidden");
  $("entityFormFields").replaceChildren();
  $("formError").classList.add("hidden");
  $("entityInput").value = state.entityId;
  setText("pageTitle", t(ws.name));
  setText("wsName", t(ws.name));
  setText("wsEntityType", ws.entity.toUpperCase());
  setText("wsMeta", t("{0} · allowed roles {1}", ws.id, ws.roles.join(" / ")));
  for (const item of document.querySelectorAll(".workspace-item")) item.classList.remove("active");
  const items = [...document.querySelectorAll(".workspace-item")];
  const idx = state.model.workspaces.findIndex((w) => w.id === ws.id);
  if (idx >= 0 && items[idx]) items[idx].classList.add("active");
  if (state.entityId) loadEntity();
  loadEntityList(ws);
  history.replaceState(null, "", "#ws=" + encodeURIComponent(ws.id));
}

async function loadEntityList(workspace) {
  const seq = (state.entityListSeq || 0) + 1;
  state.entityListSeq = seq;
  const browser = $("entityBrowser");
  const body = $("entityBrowserBody");
  const head = $("entityBrowserHead");
  const strip = $("sectionStrip");
  strip.replaceChildren();
  browser.classList.remove("hidden");
  body.replaceChildren();
  head.replaceChildren();
  const schema = await api(`/workspaces/${encodeURIComponent(workspace.id)}/schema`);
  if (seq !== state.entityListSeq) return;
  let listFields = workspace.fields || [];
  if (schema.ok) {
    state.schema = schema.data;
    for (const section of schema.data.sections || []) {
      const pill = node("span", "section-pill");
      pill.appendChild(node("strong", "", section.title || section.id));
      pill.appendChild(document.createTextNode(" " + section.type));
      strip.appendChild(pill);
      if (section.type === "list" && section.fields && section.fields.length) listFields = section.fields;
    }
  }
  const result = await api(`/entities?entity_type=${encodeURIComponent(workspace.entity)}&limit=100`);
  if (seq !== state.entityListSeq) return;
  if (!result.ok) {
    $("entityBrowserMeta").textContent = result.error;
    const row = document.createElement("tr");
    const cell = tableCell(row, "Entity list unavailable", "meta");
    cell.colSpan = Math.max(1, listFields.length);
    body.appendChild(row);
    return;
  }
  const rows = result.data.entities || [];
  $("entityBrowserMeta").textContent = t("{0} records · {1}", rows.length, workspace.entity);
  const header = document.createElement("tr");
  for (const field of listFields) tableCell(header, field);
  tableCell(header, "State");
  head.appendChild(header);
  if (!rows.length) {
    const row = document.createElement("tr");
    const cell = tableCell(row, "No entities yet. Create one in New entity.", "meta");
    cell.colSpan = listFields.length + 1;
    body.appendChild(row);
    const fallback = demoEntities[state.model.id] || "";
    if (!state.entityId && fallback) {
      $("entityInput").value = fallback;
      await loadEntity();
    }
    return;
  }
  for (const entity of rows) {
    const row = document.createElement("tr");
    if (entity.id === state.entityId) row.classList.add("active");
    row.addEventListener("click", () => {
      $("entityInput").value = entity.id;
      loadEntity();
      for (const item of body.querySelectorAll("tr")) item.classList.remove("active");
      row.classList.add("active");
    });
    for (const field of listFields) {
      const value = field === "state" ? entity.state : (entity.attributes || {})[field];
      tableCell(row, value === undefined || value === null ? "—" : String(value));
    }
    tableCell(row, entity.state || "—");
    body.appendChild(row);
  }
  if (!state.entityId && rows.length) {
    $("entityInput").value = rows[0].id;
    await loadEntity();
    const firstRow = body.querySelector("tr");
    if (firstRow) firstRow.classList.add("active");
  }
}

function openWorkspaceKind(kind) {
  if (!state.model) return;
  const workspace = state.model.workspaces.find((ws) => (ws.kind || "") === kind) || state.model.workspaces[0];
  if (!workspace) return;
  selectWorkspace(workspace);
  switchTab("work");
  $("workspacePanel").scrollIntoView({ behavior: "smooth", block: "start" });
}

function restoreWorkspaceFromHash() {
  const hash = location.hash || "";
  if (!hash.startsWith("#ws=") || !state.model) return;
  const id = decodeURIComponent(hash.slice(4));
  const workspace = state.model.workspaces.find((ws) => ws.id === id);
  if (workspace) {
    selectWorkspace(workspace);
    switchTab("work");
  }
}

async function loadEntity(preserveResult = false) {
  const entityId = $("entityInput").value.trim();
  if (!entityId) {
    showToast("Enter an entity ID", true);
    return;
  }
  if (!state.workspace) return;
  state.entityId = entityId;
  const result = await api(`/workspaces/${encodeURIComponent(state.workspace.id)}?entity_id=${encodeURIComponent(entityId)}`);
  if (!result.ok) {
    setText("statePill", "—");
    $("fieldTable").replaceChildren();
    $("actionList").replaceChildren();
    setResult({ error: result.error }, false);
    showToast(result.error, true);
    return;
  }
  renderWorkspaceData(result.data);
  if (!preserveResult) resetResult();
}

function renderWorkspaceData(view) {
  setText("statePill", view.values.state || "—");
  const table = $("fieldTable");
  table.replaceChildren();
  for (const field of view.fields) {
    const tr = document.createElement("tr");
    tr.appendChild(node("td", "key", field));
    tr.appendChild(node("td", "val", formatValue(view.values[field])));
    table.appendChild(tr);
  }
  const actions = $("actionList");
  actions.replaceChildren();
  if (!view.actions.length) {
    actions.appendChild(node("p", "card-note", "No action is available for this role, or the entity state does not allow a transition."));
    return;
  }
  for (const action of view.actions) {
    const button = node("button", "action-btn");
    const copy = node("div");
    copy.appendChild(node("div", "action-name", action.name));
    const detail = action.from && action.from.length ? `${action.from.join(" / ")} → ${action.to || "?"}` : (action.capability || "");
    copy.appendChild(node("div", "action-meta", detail));
    button.appendChild(copy);
    button.appendChild(node("span", "risk " + riskClass(action.risk), action.risk || "—"));
    button.addEventListener("click", () => executeAction(action, button));
    actions.appendChild(button);
  }
  renderWorkspaceForm(view);
}

function renderWorkspaceForm(view) {
  const card = $("entityFormCard");
  const grid = $("entityFormFields");
  const form = state.schema || {};
  const fields = form.field_defs || [];
  const hasForm = (form.sections || []).some((s) => s.type === "form");
  if (!hasForm || !fields.length || !view) {
    card.classList.add("hidden");
    return;
  }
  card.classList.remove("hidden");
  grid.replaceChildren();
  setText("formHint", t("{0} · {1} fields", state.workspace.entity, fields.length));
  for (const field of fields) {
    const label = node("label", "field");
    label.appendChild(node("span", "", `${field.name}${field.required ? " *" : ""}`));
    const hint = node("span", "hint", field.type);
    label.appendChild(hint);
    const input = document.createElement("input");
    input.dataset.field = field.name;
    input.dataset.type = field.type || "string";
    input.value = formatValue(view.values[field.name]) === "—" ? "" : String(view.values[field.name]);
    if (field.type === "decimal" || field.type === "number" || field.type === "int") input.type = "number";
    input.step = field.type === "decimal" ? "any" : "1";
    label.appendChild(input);
    grid.appendChild(label);
  }
  $("formError").classList.add("hidden");
}

async function saveWorkspaceForm() {
  if (state.busy || !state.workspace || !state.entityId) return;
  const fields = state.schema && state.schema.field_defs ? state.schema.field_defs : [];
  const attributes = {};
  for (const field of fields) {
    const input = document.querySelector(`#entityFormFields input[data-field="${CSS.escape(field.name)}"]`);
    if (!input) continue;
    const value = input.value.trim();
    if (field.required && value === "") {
      showFormError(t("Field {0} is required", field.name));
      return;
    }
    if (value === "") continue;
    if (field.type === "decimal" || field.type === "number" || field.type === "int") {
      const number = Number(value);
      if (Number.isNaN(number)) {
        showFormError(t("Field {0} must be a number", field.name));
        return;
      }
      attributes[field.name] = number;
    } else {
      attributes[field.name] = value;
    }
  }
  state.busy = true;
  $("saveFormBtn").disabled = true;
  $("formError").classList.add("hidden");
  const grantId = id("ui-form-grant");
  const requestId = id("ui-form-request");
  const expires = new Date(Date.now() + 10 * 60 * 1000).toISOString();
  const grant = await api("/grants", {
    method: "POST",
    body: {
      grant_id: grantId, owner_id: "ui-form-owner", owner_kind: "human",
      capability: "entity.update", entity_type: state.workspace.entity, entity_id: state.entityId,
      permission: "entity.write", risk: "R1", max_calls: 1, expires_at: expires,
    },
  });
  if (!grant.ok) {
    state.busy = false;
    $("saveFormBtn").disabled = false;
    showFormError(grant.error);
    return;
  }
  const execution = await api("/execute", {
    method: "POST",
    body: {
      request_id: requestId, grant_id: grantId, capability: "entity.update",
      entity_type: state.workspace.entity, entity_id: state.entityId, command: "UpdateAttributes",
      attributes,
    },
  });
  state.busy = false;
  $("saveFormBtn").disabled = false;
  if (!execution.ok) {
    showFormError(execution.error);
    setResult({ error: execution.error, step: "form_update_failed" }, false);
    return;
  }
  setResult(execution.data, true);
  showToast(t("Saved {0} / {1}", state.workspace.entity, state.entityId));
  await loadEntity(true);
}

function showFormError(message) {
  const error = $("formError");
  error.textContent = t(message);
  error.classList.remove("hidden");
}

function riskClass(risk) {
  const code = String(risk || "").toUpperCase();
  if (code === "R0" || code === "R1" || code === "LOW") return "low";
  if (code === "R4" || code === "R5" || code === "HIGH") return "high";
  return "medium";
}

function formatValue(value) {
  if (value === null || value === undefined) return "—";
  if (typeof value === "object") return JSON.stringify(value);
  return value;
}

async function executeAction(action, button) {
  if (state.busy) return;
  state.busy = true;
  button.disabled = true;
  const grantId = id("ui-grant");
  const requestId = id("ui-request");
  const expires = new Date(Date.now() + 10 * 60 * 1000).toISOString();
  const capability = action.capability || "";
  setResult({ step: "issuing_grant", action: action.name, grant_id: grantId }, true);

  const grant = await api("/grants", {
    method: "POST",
    body: {
      grant_id: grantId,
      owner_id: "ui-owner",
      owner_kind: "human",
      capability,
      entity_type: state.workspace.entity,
      entity_id: state.entityId,
      permission: action.permission,
      risk: action.risk || "low",
      max_calls: 1,
      expires_at: expires,
    },
  });
  if (!grant.ok) {
    state.busy = false;
    button.disabled = false;
    setResult({ error: grant.error, step: "grant_failed" }, false);
    showToast(grant.error, true);
    return;
  }

  const execution = await api("/execute", {
    method: "POST",
    body: {
      request_id: requestId,
      grant_id: grantId,
      capability,
      entity_type: state.workspace.entity,
      entity_id: state.entityId,
      command: action.name,
    },
  });
  state.busy = false;
  button.disabled = false;
  if (!execution.ok) {
    setResult({ error: execution.error, step: "execute_failed", grant_id: grantId }, false);
    showToast(execution.error, true);
    return;
  }
  setResult(execution.data, true);
  showToast(t("Executed {0}", action.name));
  await loadEntity(true);
  if (!$("auditTab").classList.contains("hidden")) await loadAudit();
}

function resetResult() {
  const box = $("resultBox");
  box.textContent = t("No execution result yet");
  box.className = "result-box";
}

function setResult(value, ok) {
  const box = $("resultBox");
  box.textContent = JSON.stringify(value, null, 2);
  box.className = "result-box " + (ok ? "ok" : "err");
}

async function loadAudit() {
  const body = $("auditBody");
  body.replaceChildren();
  const result = await api("/audit?limit=50");
  if (!result.ok) {
    showToast(result.error, true);
    return;
  }
  const entries = (result.data && result.data.entries) || [];
  if (!entries.length) {
    const tr = document.createElement("tr");
    const td = node("td", "", "No audit entries");
    td.colSpan = 6;
    tr.appendChild(td);
    body.appendChild(tr);
    return;
  }
  for (const entry of entries.slice().reverse()) {
    const tr = document.createElement("tr");
    const at = entry.at || entry.At || "";
    const actor = entry.actor_id || entry.ActorID || "";
    const action = entry.action || entry.Action || "";
    const subject = entry.subject || entry.Subject || "";
    const outcome = entry.result || entry.Result || "";
    tr.appendChild(node("td", "", at ? new Date(at).toLocaleString() : "—"));
    tr.appendChild(node("td", "", actor || "—"));
    tr.appendChild(node("td", "", action || "—"));
    tr.appendChild(node("td", "", subject || "—"));
    const outcomeCell = node("td", String(outcome).startsWith("success") ? "result-ok" : "result-bad", outcome || "—");
    tr.appendChild(outcomeCell);
    const hash = entry.hash || entry.Hash || "";
    tr.appendChild(node("td", "hash", hash ? String(hash).slice(0, 12) + "…" : "—"));
    body.appendChild(tr);
  }
}

async function rawApi(path, options = {}) {
  const method = options.method || "GET";
  const headers = { "Accept": "application/json" };
  if (state.session) {
    if (method !== "GET" && method !== "HEAD") headers["X-CSRF-Token"] = state.csrf;
  } else if (state.token) {
    headers["Authorization"] = `Bearer ${state.token}`;
  }
  if (options.body !== undefined) headers["Content-Type"] = "application/json";
  let response;
  try {
    response = await fetch(path, {
      method,
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      credentials: "same-origin",
    });
  } catch {
    return { ok: false, status: 0, error: "Network unreachable" };
  }
  let data = null;
  const text = await response.text();
  if (text) {
    try { data = JSON.parse(text); } catch { data = { raw: text }; }
  }
  if (!response.ok) {
    return { ok: false, status: response.status, error: (data && (data.error || data.raw)) || `HTTP ${response.status}`, data };
  }
  return { ok: true, status: response.status, data };
}

async function initAuth() {
  let config = null;
  try {
    const response = await fetch("/auth/config", { credentials: "same-origin" });
    if (response.ok) config = await response.json();
  } catch { /* ignore */ }
  if (config && config.enabled) {
    $("ssoPanel").classList.remove("hidden");
  }
  const session = await rawApi("/auth/session");
  if (session.ok && session.data && session.data.tenant_id) {
    state.session = true;
    state.tenant = session.data.tenant_id;
    state.actor = session.data.actor_id;
    state.csrf = session.data.csrf;
    state.permissions = session.data.permissions || [];
    $("tenantInput").value = state.tenant;
    $("tenantInput").readOnly = true;
    $("tokenInput").classList.add("hidden");
    $("logoutBtn").classList.remove("hidden");
    setConnection(t("SSO session · {0}", session.data.actor_id || "user"), "ok");
    await connect();
    return;
  }
  if (state.tenant) $("tenantInput").value = state.tenant;
  if (state.token) $("tokenInput").value = state.token;
  if (state.tenant && state.token) await connect();
}

async function probeCommercial() {
  const billing = await api("/billing");
  if (billing.ok) renderBilling(billing.data);
  const platform = await rawApi("/v1/platform/overview");
  if (platform.ok) {
    $("platformTabButton").classList.remove("hidden");
    renderOverview(platform.data);
    await loadPlatformData();
  }
}

function renderBilling(data) {
  const sub = data.subscription || {};
  const usage = data.usage || {};
  const plan = $("billingPlan");
  plan.replaceChildren();
  plan.appendChild(node("div", "plan-name", sub.plan_name || sub.plan_code || "—"));
  plan.appendChild(node("div", "muted", t("{0} · {1} · ${2}/month", sub.plan_code || "", sub.status || "", ((sub.monthly_price_cents || 0) / 100).toFixed(2))));
  $("billingPeriod").textContent = sub.period_start ? `${formatDate(sub.period_start)} → ${formatDate(sub.period_end)}` : "—";
  const quota = Number(sub.execution_quota || 0);
  const used = Number(usage.executions || 0);
  const pct = quota < 0 ? 0 : Math.min(100, quota ? Math.round((used / quota) * 100) : 0);
  const fill = $("quotaFill");
  fill.style.width = `${quota < 0 ? 100 : pct}%`;
  fill.className = "quota-fill" + (pct >= 95 ? " danger" : pct >= 80 ? " warn" : "");
  $("quotaLabel").textContent = quota < 0
    ? t("This month: {0} executions · unlimited plan", used)
    : t("This month: {0} / {1} executions ({2}%)", used, quota, pct);
  const body = $("usageBody");
  body.replaceChildren();
  for (const [label, value] of [["Command executions", usage.executions], ["Grants issued", usage.grants], ["Provider calls", usage.provider_calls], ["API requests", usage.api_requests]]) {
    const tr = document.createElement("tr");
    tr.appendChild(node("td", "key", label));
    tr.appendChild(node("td", "val", Number(value || 0).toLocaleString()));
    body.appendChild(tr);
  }
  loadInvoices();
}

async function loadInvoices() {
  const result = await api("/invoices?limit=20");
  const body = $("invoiceBody");
  body.replaceChildren();
  if (!result.ok) return;
  const invoices = result.data.invoices || [];
  if (!invoices.length) {
    const tr = document.createElement("tr");
    const td = node("td", "", "No invoices");
    td.colSpan = 6;
    tr.appendChild(td);
    body.appendChild(tr);
    return;
  }
  for (const inv of invoices) {
    const tr = document.createElement("tr");
    tr.appendChild(node("td", "", `${formatDate(inv.period_start)} → ${formatDate(inv.period_end)}`));
    tr.appendChild(node("td", "", formatMoney(inv.amount_cents, inv.currency)));
    tr.appendChild(node("td", "status-" + inv.status, inv.status));
    tr.appendChild(node("td", "", inv.due_at ? formatDate(inv.due_at) : "—"));
    tr.appendChild(node("td", "", inv.description || "—"));
    const action = document.createElement("td");
    if (inv.status === "open" && Number(inv.amount_cents || 0) > 0) {
      const pay = node("button", "secondary small", "Pay online");
      pay.addEventListener("click", async () => {
        pay.disabled = true;
        const result = await api("/billing/checkout", { method: "POST", body: { invoice_id: inv.invoice_id } });
        pay.disabled = false;
        if (!result.ok) { showToast(result.error, true); return; }
        const url = String(result.data.checkout_url || "");
        if (!/^https?:\/\//i.test(url)) { showToast("Invalid checkout link", true); return; }
        window.location.assign(url);
      });
      action.appendChild(pay);
    }
    tr.appendChild(action);
    body.appendChild(tr);
  }
}

function renderOverview(overview) {
  const grid = $("platformOverview");
  grid.replaceChildren();
  const cards = [
    ["Tenants", overview.tenants],
    ["Active tenants", overview.active_tenants],
    ["MRR", formatMoney(overview.mrr_cents, "USD")],
    ["Executions this month", Number(overview.executions_this_month || 0).toLocaleString()],
    ["Pending jobs", overview.provider_jobs_pending],
    ["Failed jobs", overview.provider_jobs_failed],
  ];
  for (const [label, value] of cards) {
    const card = node("div", "overview-card");
    card.appendChild(node("div", "label", label));
    card.appendChild(node("div", "value", value ?? 0));
    grid.appendChild(card);
  }
}

async function loadPlatformData() {
  const overview = await rawApi("/v1/platform/overview");
  if (overview.ok) renderOverview(overview.data);
  const plans = await rawApi("/v1/platform/plans");
  if (plans.ok) {
    state.plans = plans.data.plans || [];
    const select = $("newTenantPlan");
    select.replaceChildren();
    for (const plan of state.plans) {
      const option = node("option", "", plan.name);
      option.value = plan.plan_code;
      select.appendChild(option);
    }
  }
  const tenants = await rawApi("/v1/platform/tenants");
  if (tenants.ok) renderTenants(tenants.data.tenants || []);
  const invoices = await rawApi("/v1/platform/invoices");
  if (invoices.ok) renderPlatformInvoices(invoices.data.invoices || []);
  const jobs = await rawApi("/v1/platform/provider-jobs?limit=50");
  if (jobs.ok) renderProviderJobs(jobs.data.jobs || []);
}

function renderTenants(tenants) {
  const body = $("tenantBody");
  body.replaceChildren();
  for (const tenant of tenants) {
    const tr = document.createElement("tr");
    tr.appendChild(node("td", "", `${tenant.name || tenant.tenant_id}\n${tenant.tenant_id}`));
    const planCell = document.createElement("td");
    const select = node("select", "mini-select");
    for (const plan of state.plans) {
      const option = node("option", "", plan.name);
      option.value = plan.plan_code;
      option.selected = plan.plan_code === tenant.plan_code;
      select.appendChild(option);
    }
    planCell.appendChild(select);
    tr.appendChild(planCell);
    tr.appendChild(node("td", "status-" + tenant.status, tenant.status));
    const actions = document.createElement("td");
    actions.className = "table-actions";
    const change = node("button", "secondary small", "Change plan");
    change.addEventListener("click", async () => {
      const result = await rawApi(`/v1/platform/tenants/${encodeURIComponent(tenant.tenant_id)}/plan`, { method: "PATCH", body: { plan_code: select.value } });
      if (!result.ok) { showToast(result.error, true); return; }
      showToast(t("Plan updated for {0}", tenant.tenant_id));
      await loadPlatformData();
    });
    const suspend = node("button", "ghost small", tenant.status === "active" ? "Suspend" : "Enable");
    suspend.addEventListener("click", async () => {
      const status = tenant.status === "active" ? "suspended" : "active";
      const result = await rawApi(`/v1/platform/tenants/${encodeURIComponent(tenant.tenant_id)}/status`, { method: "PATCH", body: { status } });
      if (!result.ok) { showToast(result.error, true); return; }
      await loadPlatformData();
    });
    actions.appendChild(change);
    actions.appendChild(suspend);
    tr.appendChild(actions);
    body.appendChild(tr);
  }
}

function renderPlatformInvoices(invoices) {
  const body = $("platformInvoiceBody");
  body.replaceChildren();
  if (!invoices.length) {
    const tr = document.createElement("tr");
    const td = node("td", "", "No platform invoices");
    td.colSpan = 4;
    tr.appendChild(td);
    body.appendChild(tr);
    return;
  }
  for (const inv of invoices) {
    const tr = document.createElement("tr");
    tr.appendChild(node("td", "", `${inv.tenant_id}\n${formatDate(inv.period_start)}`));
    tr.appendChild(node("td", "", formatMoney(inv.amount_cents, inv.currency)));
    tr.appendChild(node("td", "status-" + inv.status, inv.status));
    const actions = document.createElement("td");
    actions.className = "table-actions";
    if (inv.status === "open") {
      const pay = node("button", "secondary small", "Mark paid");
      pay.addEventListener("click", async () => {
        const result = await rawApi(`/v1/platform/invoices/${encodeURIComponent(inv.invoice_id)}/pay?tenant=${encodeURIComponent(inv.tenant_id)}`, { method: "POST", body: {} });
        if (!result.ok) { showToast(result.error, true); return; }
        await loadPlatformData();
      });
      const voidBtn = node("button", "ghost small", "Void");
      voidBtn.addEventListener("click", async () => {
        const result = await rawApi(`/v1/platform/invoices/${encodeURIComponent(inv.invoice_id)}/void?tenant=${encodeURIComponent(inv.tenant_id)}`, { method: "POST", body: {} });
        if (!result.ok) { showToast(result.error, true); return; }
        await loadPlatformData();
      });
      actions.appendChild(pay);
      actions.appendChild(voidBtn);
    }
    tr.appendChild(actions);
    body.appendChild(tr);
  }
}

function renderProviderJobs(jobs) {
  const body = $("providerJobBody");
  body.replaceChildren();
  if (!jobs.length) {
    const tr = document.createElement("tr");
    const td = node("td", "", "No provider jobs");
    td.colSpan = 7;
    tr.appendChild(td);
    body.appendChild(tr);
    return;
  }
  for (const job of jobs.slice(0, 50)) {
    const tr = document.createElement("tr");
    tr.appendChild(node("td", "", job.tenant_id));
    tr.appendChild(node("td", "hash", String(job.job_id || "").slice(0, 16)));
    tr.appendChild(node("td", "", job.capability));
    tr.appendChild(node("td", "status-" + job.status, job.status));
    tr.appendChild(node("td", "", `${job.attempts}/${job.max_attempts}`));
    tr.appendChild(node("td", "", job.last_error || "—"));
    const actions = document.createElement("td");
    if (job.status === "failed") {
      const retry = node("button", "secondary small", "Retry");
      retry.addEventListener("click", async () => {
        const result = await rawApi(`/v1/platform/provider-jobs/${encodeURIComponent(job.job_id)}/retry`, { method: "POST", body: { tenant_id: job.tenant_id } });
        if (!result.ok) { showToast(result.error, true); return; }
        await loadPlatformData();
      });
      actions.appendChild(retry);
    }
    tr.appendChild(actions);
    body.appendChild(tr);
  }
}

async function createTenant() {
  const tenantId = $("newTenantId").value.trim();
  const name = $("newTenantName").value.trim() || tenantId;
  const plan = $("newTenantPlan").value || "free";
  if (!tenantId) { showToast("Enter a tenant ID", true); return; }
  const result = await rawApi("/v1/platform/tenants", { method: "POST", body: { tenant_id: tenantId, name, plan_code: plan } });
  if (!result.ok) { showToast(result.error, true); return; }
  showToast(t("Tenant provisioned: {0}", tenantId));
  $("newTenantId").value = "";
  $("newTenantName").value = "";
  await loadPlatformData();
}

function formatDate(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return String(value).slice(0, 10);
  return date.toLocaleDateString();
}

function formatMoney(cents, currency) {
  return `${(Number(cents || 0) / 100).toFixed(2)} ${currency || "USD"}`;
}

async function createEntity() {
  const type = $("createEntityType").value;
  const entityId = $("createEntityId").value.trim();
  const raw = $("createAttrs").value.trim();
  const error = $("createError");
  error.classList.add("hidden");
  if (!type || !entityId) {
    error.textContent = t("Entity type and ID are required");
    error.classList.remove("hidden");
    return;
  }
  let attributes = {};
  try {
    attributes = raw ? JSON.parse(raw) : {};
  } catch {
    error.textContent = t("Attributes must be valid JSON");
    error.classList.remove("hidden");
    return;
  }
  const result = await api("/entities", { method: "POST", body: { entity_type: type, id: entityId, attributes } });
  if (!result.ok) {
    error.textContent = t(result.error);
    error.classList.remove("hidden");
    return;
  }
  showToast(t("Created {0} / {1}", type, entityId));
  state.entityId = entityId;
  const ws = state.model.workspaces.find((w) => w.entity === type);
  if (ws) {
    selectWorkspace(ws);
    $("entityInput").value = entityId;
    await loadEntity();
  }
  switchTab("work");
}

function switchTab(name) {
  for (const tab of document.querySelectorAll(".tab")) {
    tab.classList.toggle("active", tab.dataset.tab === name);
  }
  for (const panel of ["work", "audit", "create", "billing", "full", "platform"]) {
    $(panel + "Tab").classList.toggle("hidden", panel !== name);
  }
  if (name === "audit") loadAudit();
  if (name === "billing") probeBilling();
  if (name === "full") loadFullData();
  if (name === "platform") loadPlatformData();
}

async function probeBilling() {
  const result = await api("/billing");
  if (result.ok) renderBilling(result.data);
  else showToast(result.error, true);
}

function statusChip(value) {
  const text = String(value || "—").toLowerCase();
  const kind = /^(active|completed|published|allow|allowed|ok)$/.test(text) ? "ok" : (/^(draft|gray|pending|ready|running|proposed)$/.test(text) ? "warn" : (/(failed|denied|blocked|rolled_back|disabled)/.test(text) ? "bad" : ""));
  return node("span", "status-chip " + kind, value || "—");
}

function tableCell(row, content, className) {
  const cell = document.createElement("td");
  if (className) cell.className = className;
  if (content instanceof Node) cell.appendChild(content);
  else cell.textContent = content === undefined || content === null ? "—" : t(String(content));
  row.appendChild(cell);
  return cell;
}

function renderFullOverview(counts) {
  const grid = $("fullOverview");
  grid.replaceChildren();
  const cards = [
    ["Model releases", counts.releases, "Publish / gray / rollback"],
    ["Operating tasks", counts.tasks, "Goals · activities · outcomes"],
    ["Capability gaps", counts.gaps, t("{0} capabilities", counts.capabilities)],
    ["Data contracts", counts.contracts, t("{0} connectors", counts.connectors)],
    ["Agent Run", counts.agents, t("{0} runs", counts.runs)],
    ["Governance policies", counts.policies, t("{0} risks", counts.risks)],
  ];
  for (const [label, value, note] of cards) {
    const card = node("div", "overview-card");
    card.appendChild(node("div", "ov-label", label));
    card.appendChild(node("div", "ov-value", value));
    card.appendChild(node("div", "ov-note", note));
    grid.appendChild(card);
  }
}

const workspaceKinds = [
  ["executive", "Executive", "Goals, operating outcomes, and risk overview"],
  ["manager", "Manager", "Activities, tasks, resources, and blockers"],
  ["employee", "Employee", "Personal to-dos, forms, and actions"],
  ["agent", "Agent", "Agent runs, tools, and proposals"],
  ["capability", "Capability", "Supply, demand, quality, and gaps"],
  ["model_studio", "Model Studio", "Model packages, releases, rollout, and rollback"],
  ["operations", "Operations", "Integrations, sync, jobs, and alerts"],
  ["governance", "Governance", "Policies, approvals, trust, and delegation"],
];

function renderWorkspaceKinds(workspaces) {
  const grid = $("workspaceKinds");
  grid.replaceChildren();
  for (const [kind, label, desc] of workspaceKinds) {
    const matched = (workspaces || []).filter((ws) => (ws.kind || "") === kind);
    const card = node("div", "kind-card");
    card.appendChild(node("strong", "", label));
    card.appendChild(node("span", "", desc));
    card.appendChild(node("div", "kind-count", matched.length ? t("{0} workspaces", matched.length) : "No workspace bound"));
    if (matched.length) {
      card.classList.add("clickable");
      card.title = t("Open workspace");
      card.addEventListener("click", () => openWorkspaceKind(kind));
    }
    grid.appendChild(card);
  }
}

function renderReleases(releases) {
  const body = $("releaseBody");
  body.replaceChildren();
  if (!releases || !releases.length) {
    const row = document.createElement("tr");
    const cell = tableCell(row, "No model releases", "meta");
    cell.colSpan = 4;
    body.appendChild(row);
    return;
  }
  for (const rel of releases) {
    const row = document.createElement("tr");
    tableCell(row, rel.version);
    tableCell(row, statusChip(rel.release_status || rel.status));
    tableCell(row, `${rel.rollout_percent || 0}%`);
    const actions = document.createElement("td");
    const wrap = node("div", "inline-form");
    const add = (labelText, action, disabled) => {
      const btn = node("button", "mini-btn", labelText);
      btn.disabled = Boolean(disabled);
      btn.addEventListener("click", () => releaseAction(rel.version, action));
      wrap.appendChild(btn);
    };
    add("Publish", "publish", rel.release_status !== "draft" && rel.release_status !== "published");
    add("Gray", "gray", !["published", "gray"].includes(rel.release_status));
    add("Activate", "activate", !["published", "gray"].includes(rel.release_status));
    add("Rollback", "rollback", rel.release_status !== "active");
    actions.appendChild(wrap);
    row.appendChild(actions);
    body.appendChild(row);
  }
}

async function releaseAction(version, action) {
  let body = {};
  if (action === "gray") {
    const raw = window.prompt(t("Rollout percentage (1-99)"), "10");
    if (!raw) return;
    body = { percent: Number(raw) };
  }
  const result = await api(`/model-releases/${encodeURIComponent(version)}/${action}`, { method: "POST", body });
  if (!result.ok) {
    showToast(result.error, true);
    return;
  }
  showToast(t("Version {0} · {1} succeeded", version, action));
  await loadFullData();
}

function renderOperating(snapshot) {
  const body = $("operatingBody");
  body.replaceChildren();
  const tasks = (snapshot && snapshot.tasks) || [];
  const outcomes = (snapshot && snapshot.outcomes) || {};
  const outcomeKeys = Object.keys(outcomes);
  const outcome = outcomeKeys.length ? outcomes[outcomeKeys[0]] : null;
  setText("operatingSummary", outcome
    ? t("{0}/{1} complete · goal {2}", outcome.completed, outcome.total, outcome.goal_met ? t("met") : t("not met"))
    : "No plan yet");
  if (!tasks.length) {
    const row = document.createElement("tr");
    const cell = tableCell(row, "No operating tasks", "meta");
    cell.colSpan = 5;
    body.appendChild(row);
    return;
  }
  for (const task of tasks) {
    const row = document.createElement("tr");
    tableCell(row, task.name || task.id);
    tableCell(row, task.capability || "—");
    tableCell(row, statusChip(task.status));
    tableCell(row, task.priority || 0);
    const actions = document.createElement("td");
    const wrap = node("div", "inline-form");
    const complete = node("button", "mini-btn", "Complete");
    complete.disabled = task.status === "completed";
    complete.addEventListener("click", async () => {
      const result = await api(`/operating/tasks/${encodeURIComponent(task.id)}`, { method: "PATCH", body: { status: "completed" } });
      if (!result.ok) showToast(result.error, true);
      else { showToast(t("Task {0} completed", task.id)); await loadFullData(); }
    });
    const dispatch = node("button", "mini-btn", "Dispatch");
    dispatch.disabled = task.status === "completed" || task.status === "assigned";
    dispatch.addEventListener("click", async () => {
      const result = await api(`/operating/tasks/${encodeURIComponent(task.id)}/dispatch`, { method: "POST", body: { request_id: id("dispatch") } });
      if (!result.ok) showToast(result.error, true);
      else { showToast(t("Task {0} dispatched", task.id)); await loadFullData(); }
    });
    wrap.appendChild(complete);
    wrap.appendChild(dispatch);
    actions.appendChild(wrap);
    row.appendChild(actions);
    body.appendChild(row);
  }
}

function renderCapabilities(map) {
  const body = $("capabilityBody");
  body.replaceChildren();
  const scores = (map && map.scores) || [];
  setText("capabilitySummary", map
    ? t("{0} supply / {1} demand · {2} gaps", map.total_supply, map.total_demand, map.gaps)
    : "No capability map yet");
  if (!scores.length) {
    const row = document.createElement("tr");
    const cell = tableCell(row, "No capability definitions", "meta");
    cell.colSpan = 5;
    body.appendChild(row);
    return;
  }
  for (const score of scores) {
    const row = document.createElement("tr");
    tableCell(row, score.capability);
    tableCell(row, `${score.supply} / ${score.demand}`);
    tableCell(row, `${score.coverage}%`);
    tableCell(row, score.gap);
    tableCell(row, statusChip(score.priority));
    body.appendChild(row);
  }
}

function renderData(contracts, connectors, runs) {
  const body = $("dataBody");
  body.replaceChildren();
  const items = [];
  for (const contract of contracts || []) items.push([t("Contract · {0}", contract.name), contract.system_of_record, contract.classification]);
  for (const connector of connectors || []) items.push([t("Connector · {0}", connector.name), connector.kind, connector.enabled ? "enabled" : "disabled"]);
  if (!items.length) {
    const row = document.createElement("tr");
    const cell = tableCell(row, "No data contracts or connectors", "meta");
    cell.colSpan = 3;
    body.appendChild(row);
  } else {
    for (const [name, kind, status] of items) {
      const row = document.createElement("tr");
      tableCell(row, name);
      tableCell(row, kind);
      tableCell(row, statusChip(status));
      body.appendChild(row);
    }
  }
  const count = (runs || []).length;
  setText("dataRuns", count
    ? t("{0} recent syncs · {1} {2} records", count, runs[0].status || "unknown", runs[0].records || 0)
    : "No sync runs");
}

function renderAgents(agents, runs) {
  const body = $("agentBody");
  body.replaceChildren();
  const list = [];
  for (const run of runs || []) list.push([`${run.agent_id} · ${run.run_id}`, run.goal, run.status, (run.steps || []).length, run.cost_cents || 0]);
  for (const agent of agents || []) if (!list.length) list.push([agent.agent_id, agent.name, agent.enabled ? "enabled" : "disabled", t("{0} step limit", agent.max_steps), t("Budget {0}", agent.budget_cents)]);
  setText("agentSummary", t("{0} agents · {1} runs", (agents || []).length, (runs || []).length));
  if (!list.length) {
    const row = document.createElement("tr");
    const cell = tableCell(row, "No agent configuration", "meta");
    cell.colSpan = 5;
    body.appendChild(row);
    return;
  }
  for (const [name, goal, status, steps, cost] of list) {
    const row = document.createElement("tr");
    tableCell(row, name);
    tableCell(row, goal);
    tableCell(row, statusChip(status));
    tableCell(row, steps);
    tableCell(row, cost);
    body.appendChild(row);
  }
}

function renderGovernance(policies, risks) {
  const body = $("governanceBody");
  body.replaceChildren();
  const rows = [];
  for (const policy of policies || []) rows.push([t("Policy · {0}", policy.name), policy.effect, "enabled"]);
  for (const risk of risks || []) rows.push([t("Risk · {0}", risk.title), risk.level, risk.status]);
  if (!rows.length) {
    const row = document.createElement("tr");
    const cell = tableCell(row, "No policies or risks", "meta");
    cell.colSpan = 3;
    body.appendChild(row);
  } else {
    for (const [name, effect, status] of rows) {
      const row = document.createElement("tr");
      tableCell(row, name);
      tableCell(row, effect);
      tableCell(row, statusChip(status));
      body.appendChild(row);
    }
  }
  setText("policySummary", t("{0} policies · {1} risks · PDP active", (policies || []).length, (risks || []).length));
}

function renderRoleSchemas(schemas) {
  const body = $("roleSchemaBody");
  body.replaceChildren();
  if (!schemas.length) {
    const row = document.createElement("tr");
    const cell = tableCell(row, "No role schemas yet. Save one above.", "meta");
    cell.colSpan = 5;
    body.appendChild(row);
    return;
  }
  for (const schema of schemas) {
    const row = document.createElement("tr");
    tableCell(row, schema.entity_type);
    tableCell(row, schema.role);
    tableCell(row, (schema.fields || []).join(", ") || "All");
    tableCell(row, (schema.hidden_fields || []).join(", ") || "—");
    tableCell(row, (schema.actions || []).join(", ") || "—");
    body.appendChild(row);
  }
}

function csvList(id) {
  const value = $(id).value.trim();
  return value ? value.split(",").map((item) => item.trim()).filter(Boolean) : [];
}

async function saveRoleSchema() {
  const entity = $("roleSchemaEntity").value.trim();
  const role = $("roleSchemaRole").value.trim();
  if (!entity || !role) {
    showToast("Entity type and role are required", true);
    return;
  }
  const result = await api("/experience/role-schemas", {
    method: "POST",
    body: {
      entity_type: entity,
      role,
      fields: csvList("roleSchemaFields"),
      hidden_fields: csvList("roleSchemaHidden"),
      actions: csvList("roleSchemaActions"),
    },
  });
  if (!result.ok) {
    showToast(result.error || "Failed to save role schema", true);
    return;
  }
  showToast(t("Saved {0}/{1}", entity, role));
  await loadFullData();
}

async function safeApi(path) {
  const result = await api(path);
  return result.ok ? result.data : null;
}

async function loadFullData() {
  if (!state.tenant) return;
  $("refreshFullBtn").disabled = true;
  const [releaseData, operating, capabilityMap, contractData, connectorData, syncData, agentData, runData, policyData, riskData, roleData] = await Promise.all([
    safeApi("/model-releases"), safeApi("/operating"), safeApi("/capabilities/map"),
    safeApi("/data/contracts"), safeApi("/data/connectors"), safeApi("/data/sync-runs"),
    safeApi("/agents"), safeApi("/agent-runs"), safeApi("/policies"), safeApi("/risks"),
    safeApi("/experience/role-schemas"),
  ]);
  const releases = (releaseData && releaseData.releases) || [];
  const tasks = (operating && operating.tasks) || [];
  const scores = (capabilityMap && capabilityMap.scores) || [];
  renderFullOverview({
    releases: releases.length, tasks: tasks.length, gaps: (capabilityMap && capabilityMap.gaps) || 0,
    capabilities: scores.length, contracts: ((contractData && contractData.contracts) || []).length,
    connectors: ((connectorData && connectorData.connectors) || []).length,
    agents: ((agentData && agentData.agents) || []).length, runs: ((runData && runData.runs) || []).length,
    policies: ((policyData && policyData.policies) || []).length, risks: ((riskData && riskData.risks) || []).length,
  });
  renderWorkspaceKinds(state.model ? state.model.workspaces : []);
  renderReleases(releases);
  renderOperating(operating);
  renderCapabilities(capabilityMap);
  renderData(contractData && contractData.contracts, connectorData && connectorData.connectors, syncData && syncData.runs);
  renderAgents(agentData && agentData.agents, runData && runData.runs);
  renderGovernance(policyData && policyData.policies, riskData && riskData.risks);
  renderRoleSchemas((roleData && roleData.role_schemas) || []);
  $("refreshFullBtn").disabled = false;
}

function bind() {
  applyStaticI18n();
  $("langEn").addEventListener("click", () => setLanguage("en"));
  $("langZh").addEventListener("click", () => setLanguage("zh"));
  $("connectBtn").addEventListener("click", connect);
  $("ssoBtn").addEventListener("click", startSSO);
  $("logoutBtn").addEventListener("click", logout);
  $("loadEntityBtn").addEventListener("click", loadEntity);
  $("entityInput").addEventListener("keydown", (event) => { if (event.key === "Enter") loadEntity(); });
  $("refreshAuditBtn").addEventListener("click", loadAudit);
  $("createEntityBtn").addEventListener("click", createEntity);
  $("clearResultBtn").addEventListener("click", resetResult);
  $("saveFormBtn").addEventListener("click", saveWorkspaceForm);
  $("reloadFormBtn").addEventListener("click", () => loadEntity(true));
  $("refreshBillingBtn").addEventListener("click", probeBilling);
  $("refreshPlatformBtn").addEventListener("click", loadPlatformData);
  $("refreshJobsBtn").addEventListener("click", loadPlatformData);
  $("refreshFullBtn").addEventListener("click", loadFullData);
  $("refreshDataBtn").addEventListener("click", loadFullData);
  $("refreshGovernanceBtn").addEventListener("click", loadFullData);
  $("refreshRoleSchemaBtn").addEventListener("click", loadFullData);
  $("saveRoleSchemaBtn").addEventListener("click", saveRoleSchema);
  $("createTenantBtn").addEventListener("click", createTenant);
  for (const tab of document.querySelectorAll(".tab")) {
    tab.addEventListener("click", () => switchTab(tab.dataset.tab));
  }
  initAuth();
  handleCheckoutReturn();
}

function handleCheckoutReturn() {
  const status = new URLSearchParams(window.location.search).get("checkout");
  if (!status) return;
  if (status === "success") {
    showToast("Payment completed. Invoice status may lag a few seconds.");
    setTimeout(() => { if (state.tenant) switchTab("billing"); }, 1500);
  } else if (status === "cancel") {
    showToast("Payment canceled", true);
  }
  const url = new URL(window.location.href);
  url.searchParams.delete("checkout");
  window.history.replaceState({}, "", url.pathname + url.search + url.hash);
}

async function startSSO() {
  const tenant = $("tenantInput").value.trim();
  if (!tenant) {
    showToast("Enter a tenant ID first", true);
    return;
  }
  sessionStorage.setItem("eoi.tenant", tenant);
  window.location.href = `/auth/oidc/start?tenant=${encodeURIComponent(tenant)}&return=${encodeURIComponent("/ui/")}`;
}

async function logout() {
  const result = await rawApi("/auth/logout", { method: "POST", body: {} });
  if (!result.ok) {
    showToast(result.error, true);
    return;
  }
  sessionStorage.clear();
  window.location.href = "/ui/";
}

document.addEventListener("DOMContentLoaded", bind);


