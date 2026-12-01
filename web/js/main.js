import { get as apiGet, post as apiPost } from "./api.js";
import { closeModal, icon, openModal, toast } from "./dom.js";
import { asOf, esc, short, toArray } from "./format.js";
import { getLang, setLang, t, toggleLang } from "./i18n.js";
import { caseHash, navigate, parseRoute, startRouter } from "./router.js";
import { store } from "./store.js";
import { bindGraph } from "./charts.js";
import { renderAuthGate, renderFatal, renderShell } from "./views/shell.js";
import { renderOverview } from "./views/overview.js";
import { renderCase } from "./views/case.js";
import { renderAtlas } from "./views/atlas.js";
import { renderGovernance } from "./views/governance.js";

let currentRoute = parseRoute();
let routeBusy = false;
let intentDraft = "";
let renderQueued = false;

setLang(getLang());
document.documentElement.lang = getLang();
store.state.ui.lang = getLang();

function bootMarkup() {
  return `<div id="app" class="app" data-boot="true">
    <div class="boot-screen" role="status" aria-live="polite">
      <div class="boot-mark" aria-hidden="true"><span></span><span></span><span></span></div>
      <p class="boot-title">EOI</p>
      <p class="boot-copy">${esc(t("boot.opening"))}</p>
    </div>
  </div>`;
}

function render() {
  if (renderQueued) return;
  renderQueued = true;
  queueMicrotask(() => {
    renderQueued = false;
    const route = currentRoute;
    const state = store.state;
    const app = document.getElementById("app");
    if (!app) return;
    let content = "";
    if (state.ui.bootError) {
      content = renderFatal(state);
    } else if (!state.model) {
      content = renderAuthGate(state);
    } else if (route.name === "case") {
      content = renderCase(state);
    } else if (route.name === "atlas") {
      content = renderAtlas(state);
    } else if (route.name === "governance") {
      content = renderGovernance(state);
    } else {
      content = renderOverview(state);
    }
    app.outerHTML = renderShell(state, route, content);
    const input = document.querySelector("[data-intent-input]");
    if (input) input.value = intentDraft;
    const graph = document.querySelector("[data-graph]");
    if (graph) {
      bindGraph(graph, (id) => {
        store.selectRelated(id);
      });
    }
    window.requestAnimationFrame(() => {
      document.querySelectorAll(".graph-wrap").forEach((wrap) => {
        if (wrap.scrollWidth <= wrap.clientWidth + 4) return;
        wrap.scrollLeft = Math.round((wrap.scrollWidth - wrap.clientWidth) / 2);
      });
    });
  });
}

store.subscribe(() => {
  if (!routeBusy) render();
});

async function handleRoute(route) {
  currentRoute = route;
  const state = store.state;
  window.scrollTo(0, 0);
  if (!state.model) {
    render();
    return;
  }
  routeBusy = true;
  try {
    if (route.name === "case") {
      const sameCase = state.case.id === `${route.entityType}:${route.entityId}`
        && state.case.workspaceId === (route.workspaceId || state.case.workspaceId);
      if (!sameCase) {
        await store.loadCase({
          entityType: route.entityType,
          entityId: route.entityId,
          workspaceId: route.workspaceId,
          lens: route.lens
        });
      } else if (state.case.lens !== route.lens) {
        store.patchCase({ lens: route.lens });
      }
      if (!state.case.id && state.workspaceId) {
        await store.loadOverview();
      }
      if (route.lens === "evolve" && !state.atlas.diff && state.releases.length > 1) {
        await store.loadAtlas();
      }
    } else if (route.name === "atlas") {
      if (!state.atlas.diff && state.releases.length > 1) await store.loadAtlas();
    } else if (route.name === "governance") {
      if (!state.governance.audit.length) await store.loadGovernance();
    } else {
      if (!state.overview.cases.length) await store.loadOverview();
    }
  } finally {
    routeBusy = false;
    render();
  }
}

function openCase(entityType, entityId, workspaceId = "") {
  if (!entityType || !entityId) return;
  const ws = workspaceId || (store.state.workspaces.find((item) => item.entity === entityType) || {}).id || "";
  navigate(caseHash({ entityType, entityId, workspaceId: ws, lens: currentLensForType(entityType) }));
}

function currentLensForType(entityType) {
  if (store.state.case.entityType === entityType && store.state.case.lens) return store.state.case.lens;
  return "understand";
}

function switchLens(lens) {
  const c = store.state.case;
  if (!c.id) {
    toast(t("empty.noEntity.copy"), "error");
    return;
  }
  navigate(caseHash({ entityType: c.entityType, entityId: c.entityId, workspaceId: c.workspaceId, lens }));
}

async function connectFromForm(form) {
  const data = new FormData(form);
  const tenant = String(data.get("tenant") || "").trim();
  const token = String(data.get("token") || "").trim();
  if (!tenant || !token) return;
  store.patchAuth({ busy: true, error: "" });
  const ok = await store.connect({ tenant, token });
  if (!ok) {
    toast(store.state.auth.error || t("auth.error"), "error");
    return;
  }
  toast(t("toast.loaded", { id: store.state.model.id }));
  navigate("#/overview", { replace: true });
  await handleRoute(parseRoute());
}

function resolveIntent(value) {
  const query = String(value || "").trim();
  const lower = query.toLowerCase();
  const state = store.state;
  const c = state.case;
  const lensKeywords = [
    ["understand", ["understand", "why", "true", "理解", "为什么", "真相"]],
    ["define", ["define", "definition", "rule", "boundary", "定义", "规则", "边界"]],
    ["organize", ["organize", "plan", "goal", "capability", "组织", "目标", "能力", "计划"]],
    ["execute", ["execute", "run", "blocking", "执行", "阻塞", "运行"]],
    ["evaluate", ["evaluate", "outcome", "variance", "评估", "结果", "偏差"]],
    ["evolve", ["evolve", "change", "model", "演进", "改变", "模型"]]
  ];
  let lens = "";
  for (const [id, words] of lensKeywords) {
    if (words.some((word) => lower.includes(word))) { lens = id; break; }
  }
  const cases = toArray(state.overview.cases);
  const exact = cases.find((item) => lower.includes(String(item.entityId).toLowerCase()));
  const byType = cases.find((item) => lower.includes(String(item.entityType).toLowerCase()));
  if (lower.includes("atlas") || lower.includes("模型图谱") || lower.includes("model atlas")) {
    return { kind: "atlas", primitive: "Understand", target: "Model atlas", confidence: 0.92, assumption: "The compiled package is the intended object." };
  }
  if (lower.includes("governance") || lower.includes("audit") || lower.includes("治理") || lower.includes("审计") || lower.includes("grant")) {
    return { kind: "governance", primitive: "Control", target: "Governance ledger", confidence: 0.9, assumption: "Authority and evidence are the intended context." };
  }
  if (exact) {
    return {
      kind: "case", entityType: exact.entityType, entityId: exact.entityId, workspaceId: exact.workspaceId,
      lens: lens || "understand", primitive: lensPrimitive(lens), target: `${exact.entityType} ${exact.entityId}`,
      confidence: 0.94, assumption: "The entity identifier resolves to the current tenant."
    };
  }
  if (byType) {
    return {
      kind: "case", entityType: byType.entityType, entityId: byType.entityId, workspaceId: byType.workspaceId,
      lens: lens || "understand", primitive: lensPrimitive(lens), target: `${byType.entityType} ${byType.entityId}`,
      confidence: 0.76, assumption: "The first visible entity of this type stands for the collection."
    };
  }
  if (c.id && lens) {
    return {
      kind: "case", entityType: c.entityType, entityId: c.entityId, workspaceId: c.workspaceId,
      lens, primitive: lensPrimitive(lens), target: c.id, confidence: 0.68,
      assumption: "The current case is the intended context."
    };
  }
  return { kind: "none", primitive: lensPrimitive(lens), target: t("intent.noMatch"), confidence: 0.18, assumption: "No model target matched." };
}

function lensPrimitive(lens) {
  return ({
    understand: "Understand", define: "Define", organize: "Compose",
    execute: "Act", evaluate: "Evaluate", evolve: "Evolve"
  })[lens] || "Understand";
}

function intentPreviewHtml(value) {
  const intent = resolveIntent(value);
  const chips = [
    `${t("intent.primitive")}: <strong>${esc(intent.primitive)}</strong>`,
    `${t("intent.target")}: <strong>${esc(intent.target)}</strong>`,
    `${t("intent.confidence")}: <strong>${esc(Math.round(intent.confidence * 100))}%</strong>`,
    `${t("intent.assumption")}: ${esc(intent.assumption)}`
  ];
  return chips.map((chip) => `<span class="chip">${chip}</span>`).join("");
}

function submitIntent(value) {
  const intent = resolveIntent(value);
  if (intent.kind === "atlas") { navigate("#/atlas"); return; }
  if (intent.kind === "governance") { navigate("#/governance"); return; }
  if (intent.kind === "case") {
    navigate(caseHash({ entityType: intent.entityType, entityId: intent.entityId, workspaceId: intent.workspaceId, lens: intent.lens }));
    return;
  }
  toast(t("intent.noMatch"), "error");
}

function applyIntentExample(kind) {
  const input = document.querySelector("[data-intent-input]");
  if (!input) return;
  const examples = {
    blocking: t("intent.example1"),
    define: t("intent.example2"),
    evaluate: t("intent.example3"),
    evolve: t("intent.example4")
  };
  intentDraft = examples[kind] || "";
  input.value = intentDraft;
  const preview = document.querySelector("[data-intent-preview]");
  if (preview) preview.innerHTML = intentPreviewHtml(intentDraft);
  input.focus();
}

document.addEventListener("input", (event) => {
  const input = event.target.closest("[data-intent-input]");
  if (!input) return;
  intentDraft = input.value;
  const preview = document.querySelector("[data-intent-preview]");
  if (preview) preview.innerHTML = intentPreviewHtml(intentDraft);
});

document.addEventListener("submit", async (event) => {
  const login = event.target.closest("[data-login-form]");
  if (login) {
    event.preventDefault();
    await connectFromForm(login);
    return;
  }
  const intentForm = event.target.closest("[data-intent-form]");
  if (intentForm) {
    event.preventDefault();
    const data = new FormData(intentForm);
    submitIntent(String(data.get("intent") || ""));
  }
});

document.addEventListener("change", async (event) => {
  const select = event.target.closest("[data-workspace-switch]");
  if (!select) return;
  const workspaceId = select.value;
  const workspace = store.state.workspaces.find((item) => item.id === workspaceId);
  if (!workspace) return;
  store.patch({ workspaceId });
  const result = await apiGet(`/entities?entity_type=${encodeURIComponent(workspace.entity)}&limit=1`).catch(() => null);
  const first = result && result.entities && result.entities[0];
  if (first) {
    openCase(workspace.entity, first.id || first.ID, workspaceId);
  } else {
    currentRoute = { name: "overview", raw: "#/overview" };
    navigate("#/overview", { replace: true });
    render();
  }
});

document.addEventListener("click", async (event) => {
  const nav = event.target.closest("[data-nav]");
  if (nav) {
    event.preventDefault();
    if (nav.dataset.needsCase) {
      toast(t("empty.noEntity.copy"), "error");
      return;
    }
    navigate(nav.dataset.nav);
    return;
  }
  const open = event.target.closest("[data-open-case]");
  if (open) {
    event.preventDefault();
    openCase(open.dataset.openCase, open.dataset.entityId, open.dataset.workspaceId);
    return;
  }
  const lens = event.target.closest("[data-lens]");
  if (lens) {
    event.preventDefault();
    switchLens(lens.dataset.lens);
    return;
  }
  const example = event.target.closest("[data-intent-example]");
  if (example) {
    event.preventDefault();
    applyIntentExample(example.dataset.intentExample);
    return;
  }
  const atlasEntity = event.target.closest("[data-atlas-entity]");
  if (atlasEntity) {
    event.preventDefault();
    const type = atlasEntity.dataset.atlasEntity;
    const workspace = store.state.workspaces.find((item) => item.entity === type);
    store.patch({ workspaceId: workspace ? workspace.id : store.state.workspaceId });
    await store.loadCase({ entityType: type, workspaceId: workspace ? workspace.id : "", lens: "define" });
    if (store.state.case.id) {
      navigate(caseHash({ entityType: store.state.case.entityType, entityId: store.state.case.entityId, workspaceId: store.state.case.workspaceId, lens: "define" }));
    } else {
      openNewEntityModal(type);
    }
    return;
  }
  const claimAction = event.target.closest("[data-claim-action]");
  if (claimAction) {
    event.preventDefault();
    const id = claimAction.dataset.claimId;
    const action = claimAction.dataset.claimAction;
    if (action === "challenge") openClaimModal(id);
    if (action === "confirm") { store.annotateClaim(id, "confirmed", ""); toast(t("claims.confirmed")); }
    if (action === "reject") { store.annotateClaim(id, "rejected", ""); toast(t("claims.rejected")); }
    return;
  }
  const evidence = event.target.closest("[data-evidence-id]");
  if (evidence) {
    event.preventDefault();
    openEvidenceModal(evidence.dataset.evidenceId);
    return;
  }
  const related = event.target.closest("[data-related-id]");
  if (related) {
    event.preventDefault();
    store.selectRelated(related.dataset.relatedId);
    return;
  }
  const session = event.target.closest("[data-session-id]");
  if (session) {
    event.preventDefault();
    await openSessionModal(session.dataset.sessionId);
    return;
  }
  const action = event.target.closest("[data-action]");
  if (!action) return;
  event.preventDefault();
  switch (action.dataset.action) {
    case "language": {
      toggleLang();
      store.patch({ ui: { ...store.state.ui, lang: getLang() } });
      render();
      break;
    }
    case "logout": {
      store.clearAuth();
      navigate("#/overview", { replace: true });
      render();
      break;
    }
    case "retry": {
      store.patch({ ui: { ...store.state.ui, bootError: "" } });
      await store.bootstrap();
      render();
      break;
    }
    case "toggle-inspector": {
      const grid = document.querySelector(".case-grid");
      if (grid) grid.classList.toggle("show-inspector");
      break;
    }
    case "close-inspector": {
      const grid = document.querySelector(".case-grid");
      if (grid) grid.classList.remove("show-inspector");
      break;
    }
    case "toggle-spine": {
      const grid = document.querySelector(".case-grid");
      if (grid) grid.classList.toggle("show-spine");
      break;
    }
    case "refresh-case": {
      await store.refreshCase();
      toast(t("toast.caseLoaded", { id: store.state.case.id }));
      break;
    }
    case "refresh-atlas": {
      await store.loadAtlas();
      break;
    }
    case "refresh-governance": {
      await store.loadGovernance();
      break;
    }
    case "new-entity": {
      openNewEntityModal();
      break;
    }
    case "open-evidence": {
      openEvidenceModal("");
      break;
    }
    case "record-decision": {
      openDecisionModal(action.dataset.command || store.state.case.id, action.dataset.risk || "");
      break;
    }
    case "request-authorization": {
      openAuthorizationModal(action.dataset.command, action.dataset.capability, action.dataset.risk, action.dataset.permission);
      break;
    }
    case "execute-command": {
      openExecuteModal(action.dataset.command, action.dataset.capability, action.dataset.risk);
      break;
    }
    case "verify-session": {
      openVerifyModal(action.dataset.session);
      break;
    }
    case "decide-approval": {
      try {
        await apiPost(`/approvals/${encodeURIComponent(action.dataset.approval)}/decide`, { approved: action.dataset.approved === "true" });
        toast(t("status.decided"));
        await store.loadGovernance();
      } catch (error) {
        toast(error.message || t("toast.network"), "bad");
      }
      break;
    }
    case "revoke-grant": {
      if (!window.confirm(t("execute.revokeConfirm"))) break;
      try {
        await apiPost(`/grants/${encodeURIComponent(action.dataset.grant)}/revoke`, { reason: "revoked from workbench" });
        toast(t("execute.revokeGrant"));
        await store.refreshCase();
      } catch (error) {
        toast(error.message || t("toast.network"), "bad");
      }
      break;
    }
    case "decide-proposal": {
      openProposalDecisionModal(action.dataset.proposal);
      break;
    }
    case "apply-proposal": {
      openApplyProposalModal(action.dataset.proposal);
      break;
    }
    case "review-draft": {
      openDraftModal();
      break;
    }
    case "discard-draft": {
      store.discardDraft();
      toast(t("case.change.discard"));
      break;
    }
    default:
      break;
  }
});

function openClaimModal(claimId) {
  const claim = toArray(store.state.case.claims).find((item) => item.id === claimId);
  if (!claim) return;
  openModal({
    title: t("modal.claimTitle"),
    eyebrow: t("claims.title"),
    body: `<div class="boundary-note">${esc(t("modal.claimCopy"))}</div>
      <form id="claim-form" class="form-grid">
        <div class="field span-2"><label>${esc(t("claims.title"))}</label><input class="input" value="${esc(claim.label || claim.id)}" readonly></div>
        <div class="field"><label for="claim-status">${esc(t("modal.claimStatus"))}</label>
          <select class="select" id="claim-status" name="status">
            <option value="contested">${esc(t("claims.contested"))}</option>
            <option value="confirmed">${esc(t("claims.confirmed_status"))}</option>
            <option value="rejected">${esc(t("claims.rejected_status"))}</option>
          </select>
        </div>
        <div class="field span-2"><label for="claim-note">${esc(t("modal.note"))}</label><textarea class="textarea" id="claim-note" name="note" placeholder="${esc(t("claims.notePlaceholder"))}"></textarea></div>
        <div class="field span-2"><div class="login-error hidden" data-form-error></div></div>
      </form>`,
    footer: `<span class="modal-note">${esc(t("claims.challenged"))}</span>
      <button class="btn btn-ghost" type="button" data-close="modal">${esc(t("modal.cancel"))}</button>
      <button class="btn btn-primary" type="submit" form="claim-form">${esc(t("claims.saveNote"))}</button>`,
    onMount(root) {
      const form = root.querySelector("#claim-form");
      form.addEventListener("submit", (event) => {
        event.preventDefault();
        const data = new FormData(form);
        store.annotateClaim(claimId, String(data.get("status") || "contested"), String(data.get("note") || ""));
        closeModal();
        toast(t("claims.challenged"));
      });
    }
  });
}

function openEvidenceModal(evidenceId) {
  const items = toArray(store.state.case.evidence);
  const selected = evidenceId ? items.filter((item) => item.id === evidenceId) : items;
  const body = selected.length ? selected.map((item) => `<div class="evidence-item">
    <div class="evidence-glyph">${icon("file")}</div>
    <div>
      <div class="evidence-title">${esc(item.title || item.id)}</div>
      <div class="evidence-meta">${esc(item.detail || "")}</div>
      <div class="evidence-meta">${esc(t("evidence.source"))}: ${esc(item.source || "—")} · ${esc(t("evidence.asOf"))} ${esc(asOf(item.asOf))}</div>
      <div class="evidence-meta">${esc(t("evidence.completeness"))}: ${esc(item.completeness || "—")}</div>
      ${item.chain ? `<div class="evidence-chain">${toArray(item.chain).map((node, index) => `${index ? `<span class="chain-arrow">→</span>` : ""}<span class="chain-node">${esc(node)}</span>`).join("")}</div>` : ""}
      <div class="divider"></div>
      <div class="inspector-label">${esc(t("evidence.what"))}</div>
      <div class="small">${esc(item.supports || "—")}</div>
      <div class="inspector-label mt-6">${esc(t("evidence.notProves"))}</div>
      <div class="small muted">${esc(item.notProves || "—")}</div>
    </div>
  </div>`).join("") : `<div class="empty-state"><div class="empty-title">${esc(t("evidence.empty"))}</div></div>`;
  openModal({
    title: t("evidence.drawer"),
    eyebrow: t("evidence.meta"),
    wide: true,
    body,
    footer: `<span class="modal-note">${esc(t("claims.meta"))}</span><button class="btn" type="button" data-close="modal">${esc(t("evidence.close"))}</button>`
  });
}

async function openSessionModal(sessionId) {
  const result = await apiGet(`/eep/sessions/${encodeURIComponent(sessionId)}`).then((data) => ({ ok: true, data })).catch((error) => ({ ok: false, error }));
  if (!result.ok) {
    toast(result.error.message || t("toast.network"), "error");
    return;
  }
  const s = result.data || {};
  const events = toArray(s.events);
  const evidence = toArray(s.evidence);
  openModal({
    title: `EEP · ${s.command || s.id}`,
    eyebrow: t("execute.sessions"),
    wide: true,
    body: `<div class="kv">
      <div class="kv-row"><span class="kv-key">ID</span><span class="kv-value mono">${esc(s.id)}</span></div>
      <div class="kv-row"><span class="kv-key">${esc(t("execute.command"))}</span><span class="kv-value">${esc(s.command || "—")}</span></div>
      <div class="kv-row"><span class="kv-key">Status</span><span class="kv-value">${esc(s.status || "—")} · ${esc(s.execution_status || "—")}</span></div>
      <div class="kv-row"><span class="kv-key">Grant</span><span class="kv-value mono">${esc(s.grant_id || "—")}</span></div>
      <div class="kv-row"><span class="kv-key">Actor</span><span class="kv-value">${esc(s.actor_id || "—")}</span></div>
      <div class="kv-row"><span class="kv-key">Verification</span><span class="kv-value">${esc(s.verification_status || "—")}</span></div>
    </div>
    <div class="divider"></div>
    <div class="inspector-label">${esc(t("governance.chain"))} · ${esc(events.length)}</div>
    <div class="stack-6">${events.length ? events.map((item) => `<div class="evidence-item"><div class="evidence-glyph">${icon("clock")}</div><div><div class="evidence-title">${esc(item.status || item.type || "event")}</div><div class="evidence-meta">${esc(item.actor_id || "")} · ${esc(asOf(item.at))}</div><div class="evidence-meta">${esc(item.reason || item.detail || "")}</div></div></div>`).join("") : `<p class="tiny muted">—</p>`}</div>
    <div class="inspector-label">${esc(t("evidence.title"))} · ${esc(evidence.length)}</div>
    <div class="stack-6">${evidence.length ? evidence.map((item) => `<div class="evidence-item"><div class="evidence-glyph">${icon("file")}</div><div><div class="evidence-title">${esc(item.kind || item.type || "evidence")}</div><div class="evidence-meta mono">${esc(item.digest || item.id || "")}</div></div></div>`).join("") : `<p class="tiny muted">—</p>`}</div>`,
    footer: `<button class="btn" type="button" data-close="modal">${esc(t("modal.close"))}</button>`
  });
}

function openNewEntityModal(selectedType = "") {
  const types = toArray(store.state.entityDefs);
  const type = selectedType || (store.state.case.entityType || (types[0] && types[0].name) || "");
  if (!types.length) {
    toast(t("empty.noModel"), "error");
    return;
  }
  const def = types.find((item) => item.name === type) || types[0];
  const fields = toArray(def.attributes);
  openModal({
    title: t("modal.newEntityTitle"),
    eyebrow: t("atlas.entities"),
    body: `<div class="boundary-note">${esc(t("modal.newEntityCopy"))}</div>
      <form id="entity-form" class="form-grid">
        <div class="field"><label for="entity-type">${esc(t("modal.entityType"))}</label><select class="select" id="entity-type" name="entity_type">${types.map((item) => `<option value="${esc(item.name)}" ${item.name === type ? "selected" : ""}>${esc(item.name)}</option>`).join("")}</select></div>
        <div class="field"><label for="entity-id">${esc(t("modal.entityId"))}</label><input class="input" id="entity-id" name="id" required autocomplete="off"></div>
        ${fields.length ? fields.map((field) => `<div class="field"><label for="attr-${esc(field.name)}">${esc(field.name)}${field.required ? ` · ${esc(t("modal.required"))}` : ""}</label><input class="input" id="attr-${esc(field.name)}" name="attr:${esc(field.name)}" ${field.required ? "required" : ""} data-field-type="${esc(field.type || "string")}"></div>`).join("") : `<div class="field span-2"><p class="tiny muted">No attributes are declared for this entity.</p></div>`}
        <div class="field span-2"><div class="login-error hidden" data-form-error></div></div>
      </form>`,
    footer: `<span class="modal-note">${esc(t("case.boundary"))}</span>
      <button class="btn btn-ghost" type="button" data-close="modal">${esc(t("modal.cancel"))}</button>
      <button class="btn btn-primary" type="submit" form="entity-form">${esc(t("modal.create"))}</button>`,
    onMount(root) {
      root.querySelector("#entity-type").addEventListener("change", (event) => {
        closeModal();
        openNewEntityModal(event.target.value);
      });
      const form = root.querySelector("#entity-form");
      form.addEventListener("submit", async (event) => {
        event.preventDefault();
        const data = new FormData(form);
        const attributes = {};
        for (const field of fields) {
          const raw = data.get(`attr:${field.name}`);
          if (raw === null || String(raw).trim() === "") continue;
          attributes[field.name] = coerceValue(raw, field.type);
        }
        const payload = {
          entity_type: String(data.get("entity_type") || type),
          id: String(data.get("id") || "").trim(),
          attributes
        };
        const button = root.querySelector(`[form="entity-form"]`);
        if (button) button.disabled = true;
        try {
          await apiPost("/entities", payload);
          closeModal();
          toast(t("modal.created"));
          const workspace = store.state.workspaces.find((item) => item.entity === payload.entity_type);
          await store.loadCase({ entityType: payload.entity_type, entityId: payload.id, workspaceId: workspace ? workspace.id : "", lens: "understand" });
          openCase(payload.entity_type, payload.id, workspace ? workspace.id : "");
        } catch (error) {
          showFormError(root, error.message || t("modal.createFailed"));
          if (button) button.disabled = false;
        }
      });
    }
  });
}

function coerceValue(raw, type) {
  const value = String(raw);
  if (["int", "integer", "number", "float", "decimal"].includes(String(type || "").toLowerCase())) {
    const number = Number(value);
    return Number.isFinite(number) ? number : value;
  }
  if (String(type || "").toLowerCase() === "boolean") return value === "true" || value === "1";
  return value;
}

function showFormError(root, message) {
  const box = root.querySelector("[data-form-error]");
  if (!box) { toast(message, "error"); return; }
  box.textContent = message;
  box.classList.remove("hidden");
}

function openDecisionModal(subject, risk = "") {
  const c = store.state.case;
  openModal({
    title: t("modal.decisionTitle"),
    eyebrow: t("execute.decision"),
    body: `<div class="boundary-note">${esc(t("modal.decisionCopy"))}</div>
      <form id="decision-form" class="form-grid">
        <div class="field span-2"><label for="decision-subject">${esc(t("modal.scope"))}</label><input class="input" id="decision-subject" name="subject" value="${esc(subject || c.id)}" readonly></div>
        <div class="field"><label for="decision-value">${esc(t("modal.decision"))}</label><select class="select" id="decision-value" name="decision"><option value="proceed">${esc(t("modal.approve"))}</option><option value="hold">${esc(t("status.pending"))}</option><option value="reject">${esc(t("modal.reject"))}</option></select></div>
        <div class="field"><label for="decision-risk">${esc(t("modal.risk"))}</label><input class="input" id="decision-risk" name="risk" value="${esc(risk)}" readonly></div>
        <div class="field span-2"><label for="decision-rationale">${esc(t("modal.rationale"))}</label><textarea class="textarea" id="decision-rationale" name="rationale" placeholder="${esc(t("modal.rationalePlaceholder"))}" required></textarea></div>
        <div class="field span-2"><div class="login-error hidden" data-form-error></div></div>
      </form>`,
    footer: `<span class="modal-note">${esc(t("execute.decisionOnly"))}</span>
      <button class="btn btn-ghost" type="button" data-close="modal">${esc(t("modal.cancel"))}</button>
      <button class="btn btn-primary" type="submit" form="decision-form">${esc(t("modal.record"))}</button>`,
    onMount(root) {
      root.querySelector("#decision-form").addEventListener("submit", (event) => {
        event.preventDefault();
        const data = new FormData(event.target);
        store.recordDecision({
          subject: String(data.get("subject") || ""),
          decision: String(data.get("decision") || ""),
          rationale: String(data.get("rationale") || ""),
          risk: String(data.get("risk") || "")
        });
        closeModal();
        toast(t("execute.decisionSaved"));
      });
    }
  });
}

function openAuthorizationModal(command, capability, risk, permission = "") {
  const c = store.state.case;
  const actor = store.state.auth.actor || "local";
  const canIssue = toArray(store.state.auth && store.state.auth.permissions).includes("grant.issue");
  const expires = new Date(Date.now() + 60 * 60 * 1000);
  const localExpiry = new Date(expires.getTime() - expires.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
  openModal({
    title: t("modal.authorizationTitle"),
    eyebrow: t("execute.authorization"),
    body: `<div class="boundary-note">${esc(t("modal.authorizationCopy"))}</div>
      <form id="authorization-form" class="form-grid">
        <div class="field"><label>${esc(t("execute.command"))}</label><input class="input" name="command" value="${esc(command || "—")}" readonly></div>
        <div class="field"><label>${esc(t("execute.capability"))}</label><input class="input" name="capability" value="${esc(capability || "—")}" readonly></div>
        <div class="field"><label>${esc(t("execute.permission"))}</label><input class="input" name="permission" value="${esc(permission || "—")}" readonly></div>
        <div class="field"><label>${esc(t("modal.risk"))}</label><input class="input" name="risk" value="${esc(risk || "—")}" readonly></div>
        <div class="field"><label for="auth-scope">${esc(t("modal.scope"))}</label><input class="input" id="auth-scope" name="scope" value="${esc(`${c.entityType}/${c.entityId}`)}" readonly></div>
        <div class="field"><label for="auth-limits">${esc(t("modal.limits"))}</label><input class="input" id="auth-limits" name="limits" type="number" min="1" step="1" value="1"></div>
        <div class="field"><label for="auth-expiry">${esc(t("modal.expiry"))}</label><input class="input" id="auth-expiry" name="expires_at" type="datetime-local" value="${esc(localExpiry)}"></div>
        <div class="field"><label for="auth-approvals">${esc(t("modal.approvals"))}</label><input class="input" id="auth-approvals" name="approval_ids" placeholder="AP-1, AP-2"></div>
        <div class="field"><label>${esc(t("modal.requester"))}</label><input class="input" value="${esc(actor)}" readonly></div>
        <div class="field span-2"><div class="login-error hidden" data-form-error></div></div>
      </form>`,
    footer: `<span class="modal-note">${esc(t("execute.requestOnly"))}</span>
      <button class="btn btn-ghost" type="button" data-close="modal">${esc(t("modal.cancel"))}</button>
      <button class="btn" type="submit" form="authorization-form">${esc(t("modal.request"))}</button>
      ${canIssue ? `<button class="btn btn-primary" type="button" data-issue-grant>${esc(t("execute.issueGrant"))}</button>` : ""}`,
    onMount(root) {
      const form = root.querySelector("#authorization-form");
      form.addEventListener("submit", (event) => {
        event.preventDefault();
        const data = new FormData(form);
        store.recordAuthorizationRequest({
          command: String(data.get("command") || ""),
          capability: String(data.get("capability") || ""),
          status: "requested",
          scope: String(data.get("scope") || ""),
          limits: String(data.get("limits") || ""),
          expiresAt: String(data.get("expires_at") || "")
        });
        closeModal();
        toast(t("execute.requestOnly"));
      });
      const issue = root.querySelector("[data-issue-grant]");
      if (issue) {
        issue.addEventListener("click", async () => {
          const data = new FormData(form);
          const grantId = `GR-${Date.now().toString(36).toUpperCase()}`;
          const expiresAt = data.get("expires_at") ? new Date(String(data.get("expires_at"))).toISOString() : new Date(Date.now() + 3600000).toISOString();
          const maxCalls = Math.max(1, Number(data.get("limits") || 1));
          const approvalIDs = String(data.get("approval_ids") || "").split(",").map((item) => item.trim()).filter(Boolean);
          issue.disabled = true;
          try {
            const issued = await apiPost("/grants", {
              grant_id: grantId,
              owner_id: actor,
              owner_kind: "human",
              actor_id: actor,
              actor_kind: "human",
              authorizer_id: actor,
              capability: String(data.get("capability") || ""),
              command: String(data.get("command") || ""),
              model_version: (c.entity && c.entity.model_version) || "",
              entity_type: c.entityType,
              entity_id: c.entityId,
              permission: String(data.get("permission") || ""),
              risk: String(data.get("risk") || ""),
              scope: { resource: String(data.get("scope") || `${c.entityType}/${c.entityId}`) },
              limits: { max_calls: maxCalls, max_risk: String(data.get("risk") || "") },
              approval_ids: approvalIDs,
              max_calls: maxCalls,
              expires_at: expiresAt
            });
            const issuedId = String((issued && (issued.grant_id || issued.id)) || grantId);
            store.recordAuthorizationRequest({
              command: String(data.get("command") || ""),
              capability: String(data.get("capability") || ""),
              grantId: issuedId,
              status: "granted",
              scope: String(data.get("scope") || ""),
              limits: String(data.get("limits") || ""),
              expiresAt
            });
            closeModal();
            toast(t("execute.grantIssued"));
            await store.refreshCase();
          } catch (error) {
            showFormError(root, `${t("execute.grantFailed")} ${error.message || ""}`);
            issue.disabled = false;
          }
        });
      }
    }
  });
}

function activeGrantFor(command) {
  const now = Date.now();
  const actor = store.state.auth.actor || "";
  return toArray(store.state.case.grants).find((grant) => {
    if (String(grant.command || "") !== String(command || "")) return false;
    if (actor && grant.actor_id && grant.actor_id !== actor) return false;
    if (grant.revoked_at) return false;
    if (grant.not_before && new Date(grant.not_before).getTime() > now) return false;
    if (grant.expires_at && new Date(grant.expires_at).getTime() <= now) return false;
    if (Number(grant.max_calls || 0) > 0 && Number(grant.used || 0) >= Number(grant.max_calls)) return false;
    return true;
  }) || null;
}

function openExecuteModal(command, capability, risk) {
  const c = store.state.case;
  const granted = activeGrantFor(command);
  const actor = store.state.auth.actor || "local";
  openModal({
    title: `${t("execute.execute")} · ${command || "—"}`,
    eyebrow: t("execute.execution"),
    body: `<div class="boundary-note rust">${esc(t("execute.needGrant"))}</div>
      <form id="execute-form" class="form-grid">
        <div class="field"><label>${esc(t("execute.command"))}</label><input class="input" value="${esc(command || "—")}" readonly></div>
        <div class="field"><label>${esc(t("execute.capability"))}</label><input class="input" value="${esc(capability || "—")}" readonly></div>
        <div class="field"><label>${esc(t("modal.risk"))}</label><input class="input" value="${esc(risk || "—")}" readonly></div>
        <div class="field"><label for="execute-grant">${esc(t("modal.grantId"))}</label><input class="input" id="execute-grant" name="grant_id" value="${esc(granted ? granted.id : "")}" placeholder="${esc(t("modal.grantIdPlaceholder"))}" required></div>
        <div class="field span-2"><div class="login-error hidden" data-form-error></div></div>
      </form>`,
    footer: `<span class="modal-note">${esc(t("execute.boundary"))}</span>
      <button class="btn btn-ghost" type="button" data-close="modal">${esc(t("modal.cancel"))}</button>
      <button class="btn btn-primary" type="submit" form="execute-form">${esc(t("modal.execute"))}</button>`,
    onMount(root) {
      root.querySelector("#execute-form").addEventListener("submit", async (event) => {
        event.preventDefault();
        const data = new FormData(event.target);
        const button = root.querySelector(`[form="execute-form"]`);
        if (button) button.disabled = true;
        try {
          const visible = c.view && c.view.values && typeof c.view.values === "object" ? c.view.values : {};
          const attributes = {};
          for (const [key, value] of Object.entries(visible)) {
            if (key !== "state") attributes[key] = value;
          }
          await apiPost("/execute", {
            request_id: `REQ-${Date.now().toString(36).toUpperCase()}`,
            requester_id: actor,
            grant_id: String(data.get("grant_id") || ""),
            capability: capability || "",
            entity_type: c.entityType,
            entity_id: c.entityId,
            command: command || "",
            attributes
          });
          closeModal();
          toast(t("execute.executed"));
          await store.refreshCase();
        } catch (error) {
          showFormError(root, `${t("execute.executionFailed")} ${error.message || ""}`);
          if (button) button.disabled = false;
        }
      });
    }
  });
}

function openVerifyModal(sessionID) {
  const session = toArray(store.state.case.sessions).find((item) => item.id === sessionID);
  openModal({
    title: t("modal.verifyTitle"),
    eyebrow: t("execute.verify"),
    body: `<div class="boundary-note">${esc(t("modal.verifyCopy"))}</div>
      <form id="verify-form" class="form-grid">
        <div class="field span-2"><label>${esc(t("execute.sessions"))}</label><input class="input" value="${esc(session ? (session.command || session.id) : sessionID)}" readonly></div>
        <div class="field"><label for="verify-result">${esc(t("modal.businessResult"))}</label><select class="select" id="verify-result" name="business_result"><option value="met">${esc(t("modal.met"))}</option><option value="not_met">${esc(t("modal.notMet"))}</option></select></div>
        <div class="field span-2"><label for="verify-note">${esc(t("modal.rationale"))}</label><textarea class="textarea" id="verify-note" name="note"></textarea></div>
        <div class="field span-2"><div class="login-error hidden" data-form-error></div></div>
      </form>`,
    footer: `<span class="modal-note">${esc(t("execute.boundary"))}</span>
      <button class="btn btn-ghost" type="button" data-close="modal">${esc(t("modal.cancel"))}</button>
      <button class="btn btn-primary" type="submit" form="verify-form">${esc(t("modal.record"))}</button>`,
    onMount(root) {
      root.querySelector("#verify-form").addEventListener("submit", async (event) => {
        event.preventDefault();
        const data = new FormData(event.target);
        try {
          await apiPost(`/eep/sessions/${encodeURIComponent(sessionID)}/verify`, {
            business_result: String(data.get("business_result") || "met"),
            note: String(data.get("note") || "")
          });
          closeModal();
          toast(t("execute.verify"));
          await store.refreshCase();
        } catch (error) {
          showFormError(root, error.message || t("toast.network"));
        }
      });
    }
  });
}

function findProposal(proposalId) {
  return [...toArray(store.state.case.proposals), ...toArray(store.state.atlas.proposals)]
    .find((item) => item.id === proposalId) || null;
}

function openProposalDecisionModal(proposalId) {
  const proposal = findProposal(proposalId);
  if (!proposal) return;
  openModal({
    title: t("modal.decisionTitle"),
    eyebrow: t("evolve.proposals"),
    body: `<div class="boundary-note">${esc(t("modal.decisionCopy"))}</div>
      <form id="proposal-form" class="form-grid">
        <div class="field span-2"><label>${esc(t("evolve.change"))}</label><input class="input" value="${esc(proposal.recommendation || proposal.id)}" readonly></div>
        <div class="field"><label for="proposal-decision">${esc(t("modal.decision"))}</label><select class="select" id="proposal-decision" name="decision"><option value="approved">${esc(t("modal.approve"))}</option><option value="rejected">${esc(t("modal.reject"))}</option></select></div>
        <div class="field"><label for="proposal-note">${esc(t("modal.rationale"))}</label><input class="input" id="proposal-note" name="note"></div>
        <div class="field span-2"><div class="login-error hidden" data-form-error></div></div>
      </form>`,
    footer: `<span class="modal-note">${esc(t("evolve.boundary"))}</span><button class="btn btn-ghost" type="button" data-close="modal">${esc(t("modal.cancel"))}</button><button class="btn btn-primary" type="submit" form="proposal-form">${esc(t("modal.record"))}</button>`,
    onMount(root) {
      root.querySelector("#proposal-form").addEventListener("submit", async (event) => {
        event.preventDefault();
        const data = new FormData(event.target);
        try {
          await apiPost(`/operating/model-change-proposals/${encodeURIComponent(proposalId)}/decide`, {
            decision: String(data.get("decision") || "approved"),
            details: { note: String(data.get("note") || "") }
          });
          closeModal();
          toast(t("execute.decisionSaved"));
          await store.loadAtlas();
        } catch (error) {
          showFormError(root, error.message || t("toast.network"));
        }
      });
    }
  });
}

function openApplyProposalModal(proposalId) {
  const proposal = findProposal(proposalId);
  if (!proposal) return;
  const candidate = proposal.patch || (proposal.details && proposal.details.patch) || null;
  if (!candidate || typeof candidate !== "object" || Array.isArray(candidate) || Object.keys(candidate).length === 0) {
    toast(t("evolve.patchMissing"), "bad");
    return;
  }
  openModal({
    title: t("evolve.change"),
    eyebrow: t("evolve.proposals"),
    body: `<div class="boundary-note rust">${esc(t("evolve.boundary"))}</div>
      <div class="tiny muted mb-6">${esc(t("evolve.patchReadonly"))}</div>
      <form id="apply-form" class="form-grid">
        <div class="field span-2"><label for="apply-patch">${esc(t("evolve.patch"))}</label><textarea class="textarea mono" id="apply-patch" name="patch" readonly required>${esc(JSON.stringify(candidate, null, 2))}</textarea></div>
        <div class="field span-2"><div class="login-error hidden" data-form-error></div></div>
      </form>`,
    footer: `<span class="modal-note">${esc(t("define.boundary"))}</span><button class="btn btn-ghost" type="button" data-close="modal">${esc(t("modal.cancel"))}</button><button class="btn btn-primary" type="submit" form="apply-form">${esc(t("evolve.change"))}</button>`,
    onMount(root) {
      root.querySelector("#apply-form").addEventListener("submit", async (event) => {
        event.preventDefault();
        const button = root.querySelector(`[form="apply-form"]`);
        if (button) button.disabled = true;
        try {
          await apiPost(`/operating/model-change-proposals/${encodeURIComponent(proposalId)}/apply`, { patch: candidate });
          closeModal();
          toast(t("evolve.change"));
          await store.loadAtlas();
        } catch (error) {
          showFormError(root, error.message || t("toast.network"));
          if (button) button.disabled = false;
        }
      });
    }
  });
}

function openDraftModal() {
  const draft = toArray(store.state.case.draft);
  openModal({
    title: t("modal.reviewTitle"),
    eyebrow: t("case.change"),
    body: `<div class="boundary-note">${esc(t("modal.reviewCopy"))}</div>
      ${draft.length ? `<div class="stack-6">${draft.map((item) => `<div class="evidence-item"><div class="evidence-glyph">${icon("layers")}</div><div><div class="evidence-title">${esc(item.kind || "draft")} · ${esc(item.id || item.subject || item.command || "")}</div><div class="evidence-meta">${esc(item.decision || item.status || "")} ${esc(item.rationale || item.scope || "")}</div><div class="evidence-meta mono">${esc(item.at || "")}</div></div></div>`).join("")}</div>` : `<p class="tiny muted">${esc(t("modal.draftEmpty"))}</p>`}`,
    footer: `<button class="btn" type="button" data-close="modal">${esc(t("modal.close"))}</button>`
  });
}

store.subscribe((state) => {
  if (state.auth.error && state.auth.ready && !state.model) {
    // The auth gate renders the error; no toast loop.
  }
});

async function boot() {
  const app = document.getElementById("app");
  if (app) app.outerHTML = bootMarkup();
  const ok = await store.bootstrap();
  if (!ok && store.state.auth.mode === "none") {
    // The gate is rendered by render().
  }
  if (store.state.model) {
    currentRoute = parseRoute();
  }
  render();
  startRouter((route) => {
    handleRoute(route);
  });
}

boot().catch((error) => {
  store.patch({ ui: { ...store.state.ui, bootError: error.message || String(error) } });
  render();
});
