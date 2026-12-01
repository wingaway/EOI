import { asOf, esc, short, toArray } from "../format.js";
import { t } from "../i18n.js";
import { icon } from "../dom.js";

export function renderOverview(state) {
  const model = state.model;
  const overview = state.overview;
  const caseState = state.case;
  const claims = toArray(caseState.claims);
  const counts = countClaims(claims);
  const workspace = state.workspaces.find((item) => item.id === state.workspaceId);
  return `<div class="view">
    <header class="page-header">
      <div class="page-header-copy">
        <div class="eyebrow">${esc(t("overview.eyebrow"))}</div>
        <h1 class="display">${esc(t("overview.title"))}</h1>
        <p class="lede">${esc(t("overview.lede"))}</p>
      </div>
      <div class="header-actions">
        <button class="btn" type="button" data-action="new-entity">${icon("plus")} ${esc(t("overview.newEntity"))}</button>
        <button class="btn" type="button" data-nav="#/atlas">${icon("atlas")} ${esc(t("overview.openAtlas"))}</button>
      </div>
    </header>

    <div class="metric-row">
      ${metric(t("overview.metric.objects"), overview.metrics.objects ?? 0, workspace ? workspace.name : "—")}
      ${metric(t("overview.metric.commands"), overview.metrics.commands ?? 0, model ? model.id : "—")}
      ${metric(t("overview.metric.workspaces"), overview.metrics.workspaces ?? 0, t("overview.workspace"))}
      ${metric(t("overview.metric.releases"), overview.metrics.releases ?? 0, t("overview.model"))}
    </div>

    <div class="overview-grid mt-14">
      <div class="stack">
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("overview.cases"))}</div>
            <div class="panel-meta">${esc(t("overview.cases.meta"))}</div>
          </div>
          <div class="panel-body tight">
            ${overview.loading ? skeletonRows(3) : renderCases(state)}
          </div>
        </section>
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("overview.signals"))}</div>
            <div class="panel-meta">${esc(t("overview.signals.meta"))}</div>
          </div>
          <div class="panel-body">
            ${renderSignals(state)}
          </div>
        </section>
      </div>
      <div class="stack">
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("overview.model"))}</div>
            <div class="panel-meta">${esc(t("overview.model.meta"))}</div>
          </div>
          <div class="panel-body">
            ${renderModelCard(state)}
          </div>
        </section>
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("overview.epistemic"))}</div>
            <div class="panel-meta">${esc(t("overview.epistemic.meta"))}</div>
          </div>
          <div class="panel-body">
            ${renderEpistemic(state, counts)}
          </div>
        </section>
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("overview.workspace"))}</div>
            <div class="panel-meta">${esc(t("overview.switchWorkspace"))}</div>
          </div>
          <div class="panel-body">
            <select class="select" data-workspace-switch aria-label="${esc(t("overview.switchWorkspace"))}">
              ${state.workspaces.map((item) => `<option value="${esc(item.id)}" ${item.id === state.workspaceId ? "selected" : ""}>${esc(item.name)} · ${esc(item.entity)}</option>`).join("")}
            </select>
            <p class="tiny muted mt-7">${esc(t("case.boundary"))}</p>
          </div>
        </section>
      </div>
    </div>
  </div>`;
}

function metric(label, value, sub) {
  return `<div class="metric">
    <div class="metric-label">${esc(label)}</div>
    <div class="metric-value">${esc(value)}</div>
    <div class="metric-sub">${esc(sub)}</div>
  </div>`;
}

function renderCases(state) {
  const cases = toArray(state.overview.cases);
  if (!cases.length) {
    return `<div class="empty-state">
      <div class="empty-mark">${icon("workspace")}</div>
      <div class="empty-title">${esc(t("overview.noCases"))}</div>
      <p class="empty-copy">${esc(t("overview.noCases.copy"))}</p>
      <div class="empty-actions"><button class="btn btn-sm" type="button" data-action="new-entity">${esc(t("overview.newEntity"))}</button></div>
    </div>`;
  }
  return `<div class="case-list">${cases.slice(0, 16).map((item) => `
    <button class="case-row" type="button" data-open-case="${esc(item.entityType)}" data-entity-id="${esc(item.entityId)}" data-workspace-id="${esc(item.workspaceId)}">
      <span class="case-glyph">${esc(short(item.entityType, 3).toUpperCase())}</span>
      <span>
        <span class="case-name">${esc(item.entityId)}</span>
        <span class="case-sub">${esc(item.entityType)} · ${esc(item.workspaceId)}</span>
      </span>
      <span class="case-state">${esc(item.state || "—")}</span>
    </button>`).join("")}</div>`;
}

function renderSignals(state) {
  const signals = toArray(state.overview.signals);
  if (!signals.length) {
    return `<div class="empty-state">
      <div class="empty-mark">${icon("dot")}</div>
      <div class="empty-title">${esc(t("overview.signal.empty"))}</div>
    </div>`;
  }
  return `<div class="signal-list">${signals.slice(0, 8).map((signal) => `
    <div class="signal">
      <div class="signal-icon ${esc(signal.tone || "")}">${icon(signal.icon || "alert")}</div>
      <div>
        <div class="signal-title">${esc(signal.title || "")}</div>
        <div class="signal-copy">${esc(signal.copy || "")}</div>
      </div>
      <div class="signal-meta">${esc(signal.meta || "")}</div>
    </div>`).join("")}</div>`;
}

function renderModelCard(state) {
  const model = state.model;
  const release = state.release;
  if (!model) return "";
  return `<div class="kv">
    <div class="kv-row"><span class="kv-key">${esc(t("atlas.package"))}</span><span class="kv-value mono">${esc(model.id)}</span></div>
    <div class="kv-row"><span class="kv-key">${esc(t("atlas.version"))}</span><span class="kv-value mono">v${esc(model.version)}</span></div>
    <div class="kv-row"><span class="kv-key">${esc(t("atlas.digest"))}</span><span class="kv-value mono">${esc(short(model.digest, 20))}</span></div>
    <div class="kv-row"><span class="kv-key">${esc(t("overview.metric.releases"))}</span><span class="kv-value">${esc(state.releases.length)}</span></div>
    <div class="kv-row"><span class="kv-key">${esc(t("case.workspace"))}</span><span class="kv-value">${esc(state.workspaces.length)}</span></div>
    ${release ? `<div class="kv-row"><span class="kv-key">${esc(t("overview.model.release"))}</span><span class="kv-value">${esc(release.status || "—")} · ${esc(asOf(release.created_at))}</span></div>` : ""}
  </div>
  <div class="divider"></div>
  <div class="tag-row">
    <span class="tag green">${esc(toArray(state.pkg && state.pkg.entities).length)} entities</span>
    <span class="tag">${esc(toArray(state.pkg && state.pkg.commands).length)} commands</span>
    <span class="tag">${esc(toArray(state.pkg && state.pkg.rules).length)} rules</span>
  </div>`;
}

function renderEpistemic(state, counts) {
  const total = Object.values(counts).reduce((sum, value) => sum + value, 0);
  const hasCase = Boolean(state.case.id);
  const legend = [
    ["explicit", "claims.explicit"],
    ["observed", "claims.observed"],
    ["inferred", "claims.inferred"],
    ["imported", "claims.imported"],
    ["standard", "claims.standard"],
    ["contested", "claims.contested"]
  ];
  return `<div class="stack-10">
    <div class="metric-row">
      ${metric(t("overview.metric.claims"), hasCase ? total : "—", hasCase ? t("case.case") : t("overview.noCase"))}
      ${metric(t("overview.metric.evidence"), hasCase ? toArray(state.case.evidence).length : "—", hasCase ? t("case.case") : t("overview.noCase"))}
      ${metric(t("overview.metric.sessions"), hasCase ? toArray(state.case.sessions).length : "—", hasCase ? t("case.case") : t("overview.noCase"))}
      ${metric(t("overview.metric.gaps"), state.overview.metrics.gaps ?? 0, "capability")}
    </div>
    <div class="tag-row">${legend.map(([key, label]) => `<span class="tag">${badgeDot(key)} ${esc(t(label))} ${esc(counts[key] || 0)}</span>`).join("")}</div>
    <p class="tiny muted">${esc(t("intent.hint"))}</p>
  </div>`;
}

function badgeDot(key) {
  return `<span class="legend-dot ${esc(key)}" aria-hidden="true"></span>`;
}

function countClaims(claims) {
  const counts = { explicit: 0, observed: 0, inferred: 0, imported: 0, standard: 0, contested: 0, confirmed: 0, rejected: 0 };
  for (const claim of claims) {
    const status = String(claim.status || "").toLowerCase();
    if (counts[status] !== undefined) counts[status] += 1;
  }
  return counts;
}

function skeletonRows(count) {
  return `<div class="panel-body">${Array.from({ length: count }, () => `<div class="skeleton skeleton-line"></div>`).join("")}</div>`;
}
