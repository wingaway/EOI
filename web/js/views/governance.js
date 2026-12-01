import { asOf, esc, short, toArray } from "../format.js";
import { t } from "../i18n.js";
import { icon, emptyState } from "../dom.js";
import { sessionStatusBars } from "../charts.js";

export function renderGovernance(state) {
  const g = state.governance;
  const canDecide = toArray(state.auth && state.auth.permissions).includes("governance.manage");
  return `<div class="view">
    <header class="page-header">
      <div class="page-header-copy">
        <div class="eyebrow">${esc(t("governance.eyebrow"))}</div>
        <h1 class="display">${esc(t("governance.title"))}</h1>
        <p class="lede">${esc(t("governance.lede"))}</p>
      </div>
      <div class="header-actions">
        <button class="btn" type="button" data-action="refresh-governance">${icon("refresh")} ${esc(t("governance.refresh"))}</button>
      </div>
    </header>
    <div class="metric-row">
      ${metric(t("governance.sessions"), g.sessions.length, t("execute.sessions.meta"))}
      ${metric(t("governance.approvals"), `${g.approvals.filter((item) => !item.approved).length} / ${g.approvals.length}`, t("status.pending"))}
      ${metric(t("governance.delegations"), g.delegations.length, t("case.inspector.authority"))}
      ${metric(t("governance.audit"), g.audit.length, t("governance.chain"))}
    </div>
    <div class="gov-grid mt-14">
      <section class="panel">
        <div class="panel-head"><div class="panel-title">${esc(t("governance.sessions"))}</div><div class="panel-meta">${esc(t("governance.outcomes.meta"))}</div></div>
        <div class="panel-body">
          ${g.sessions.length ? `<div class="chart-band"><div class="chart-heading">${esc(t("governance.outcomes"))}</div>${sessionStatusBars(g.sessions)}</div><div class="divider"></div>` : ""}
          ${sessionList(g.sessions)}
        </div>
      </section>
      <section class="panel">
        <div class="panel-head"><div class="panel-title">${esc(t("governance.approvals"))}</div><div class="panel-meta">${esc(t("governance.actor"))}</div></div>
        <div class="panel-body">${approvalList(g.approvals, canDecide)}</div>
      </section>
      <section class="panel">
        <div class="panel-head"><div class="panel-title">${esc(t("governance.delegations"))}</div><div class="panel-meta">${esc(t("case.inspector.authority"))}</div></div>
        <div class="panel-body">${delegationList(g.delegations)}</div>
      </section>
      <section class="panel">
        <div class="panel-head"><div class="panel-title">${esc(t("governance.audit"))}</div><div class="panel-meta">${esc(t("governance.chain"))}</div></div>
        <div class="panel-body tight">${auditTable(g.audit)}</div>
      </section>
    </div>
  </div>`;
}

function metric(label, value, sub) {
  return `<div class="metric"><div class="metric-label">${esc(label)}</div><div class="metric-value">${esc(value)}</div><div class="metric-sub">${esc(sub)}</div></div>`;
}

function sessionList(sessions) {
  const items = toArray(sessions);
  if (!items.length) return emptyState({ mark: "execute", title: t("governance.noSessions") });
  return `<div class="session-list">${items.slice(0, 12).map((session) => {
    const verified = session.verification_status === "verified";
    const failed = ["failed", "rejected"].includes(String(session.status));
    const executionTone = failed ? "rust" : ["requested", "authorized", "running", "succeeded"].includes(String(session.status)) ? "blue" : "";
    return `<div class="session-card">
    <div class="session-top">
      <span class="session-cmd">${esc(session.command || session.capability || "—")}</span>
      <span class="tag ${executionTone}">${esc(session.status || "—")}</span>
      <span class="tag ${verified ? "green" : ""}">${esc(session.verification_status || "unverified")}</span>
      <span class="session-id">${esc(short(session.id, 14))}</span>
    </div>
    <div class="session-meta">${esc(session.actor_id || "—")} · ${esc(session.grant_id ? `grant ${session.grant_id}` : "no grant")} · ${esc(asOf(session.created_at))}</div>
    <div class="session-meta">${esc(session.execution_status || "")} ${session.model_version ? `· model ${esc(session.model_version)}` : "· model unbound"}</div>
  </div>`;
  }).join("")}</div>`;
}

function approvalList(approvals, canDecide = false) {
  const items = toArray(approvals);
  if (!items.length) return emptyState({ mark: "governance", title: t("governance.noApprovals") });
  return `<div class="stack-6">${items.slice(0, 12).map((approval) => `<div class="evidence-item">
    <div class="evidence-glyph">${icon("check")}</div>
    <div>
      <div class="evidence-title">${esc(approval.subject || approval.id || "approval")}</div>
      <div class="evidence-meta">${esc(approval.permission || "")} · ${esc(approval.approver_id || "")} · ${approval.approved ? t("status.approved") : t("status.pending")}</div>
      ${approval.approved ? "" : canDecide ? `<div class="row mt-6">
        <button class="btn btn-sm" type="button" data-action="decide-approval" data-approval="${esc(approval.id)}" data-approved="true">${esc(t("modal.approve"))}</button>
        <button class="btn btn-sm btn-ghost" type="button" data-action="decide-approval" data-approval="${esc(approval.id)}" data-approved="false">${esc(t("modal.reject"))}</button>
      </div>` : `<div class="tiny muted mt-6">${esc(t("governance.actor"))}</div>`}
    </div>
  </div>`).join("")}</div>`;
}

function delegationList(delegations) {
  const items = toArray(delegations);
  if (!items.length) return emptyState({ mark: "link", title: t("governance.noDelegations") });
  return `<div class="stack-6">${items.slice(0, 12).map((delegation) => `<div class="evidence-item">
    <div class="evidence-glyph">${icon("link")}</div>
    <div>
      <div class="evidence-title">${esc(delegation.id || "delegation")}</div>
      <div class="evidence-meta">${esc(delegation.from_id || delegation.delegator_id || "—")} → ${esc(delegation.to_id || delegation.delegate_id || "—")} · ${esc(delegation.permission || "")}</div>
    </div>
  </div>`).join("")}</div>`;
}

function auditTable(entries) {
  const items = toArray(entries);
  if (!items.length) return `<div class="panel-body">${emptyState({ mark: "file", title: t("governance.noAudit") })}</div>`;
  return `<table class="matrix-table">
    <thead><tr><th>#</th><th>${esc(t("governance.actor"))}</th><th>${esc(t("governance.action"))}</th><th>${esc(t("governance.result"))}</th><th>${esc(t("governance.chain"))}</th></tr></thead>
    <tbody>${items.slice(0, 30).map((entry) => `<tr>
      <td class="matrix-code">${esc(entry.seq ?? "—")}</td>
      <td>${esc(entry.actor_id || "—")}</td>
      <td><div class="matrix-name">${esc(entry.action || "—")}</div><div class="matrix-code">${esc(entry.subject || "")}</div></td>
      <td>${esc(entry.result || "—")}</td>
      <td class="matrix-code">${esc(short(entry.hash, 10))}</td>
    </tr>`).join("")}</tbody>
  </table>`;
}
