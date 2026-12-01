import { asOf, esc, short, toArray } from "../format.js";
import { t } from "../i18n.js";
import { icon, emptyState } from "../dom.js";
import { renderLens } from "./lenses.js";

const LENSES = [
  ["understand", "lens.understand"],
  ["define", "lens.define"],
  ["organize", "lens.organize"],
  ["execute", "lens.execute"],
  ["evaluate", "lens.evaluate"],
  ["evolve", "lens.evolve"]
];

export function renderCase(state) {
  const c = state.case;
  if (c.loading) {
    return `<div class="view case-view">
      <div class="case-head"><div class="skeleton skeleton-line short"></div><div class="skeleton skeleton-line"></div></div>
      <div class="lens-grid"><div class="panel">${skeletonBlock()}</div><div class="panel">${skeletonBlock()}</div></div>
    </div>`;
  }
  if (!c.entity) {
    return `<div class="view case-view">
      ${emptyState({
        mark: "workspace",
        title: t("empty.noEntity"),
        copy: c.error || t("empty.noEntity.copy"),
        action: `<button class="btn btn-primary" type="button" data-action="new-entity">${icon("plus")} ${esc(t("overview.newEntity"))}</button>`
      })}
    </div>`;
  }
  const def = c.entityDef || {};
  return `<div class="view case-view">
    <header class="case-head">
      <div class="case-object">
        <div class="case-kicker">
          <span class="case-type">${esc(c.entityType)}</span>
          <span class="status explicit">${esc(c.entity.state || "—")}</span>
          <span class="tag">${esc(c.workspaceId)}</span>
        </div>
        <h1 class="case-title"><span class="id">${esc(c.entityId)}</span></h1>
        <div class="case-subline">${esc(c.view && c.view.role ? c.view.role : "—")} · ${esc(state.model ? `v${state.model.version}` : "—")} · ${esc(short(state.model ? state.model.digest : "", 12))} ${def.name ? `· ${esc(def.name)}` : ""}</div>
      </div>
      <div class="case-head-actions">
        <button class="btn btn-sm" type="button" data-action="open-evidence">${icon("file")} ${esc(t("case.openEvidence"))}</button>
        <button class="btn btn-sm" type="button" data-action="refresh-case">${icon("refresh")} ${esc(t("case.refresh"))}</button>
        <button class="btn btn-sm" type="button" data-action="new-entity">${icon("plus")} ${esc(t("case.newEntity"))}</button>
      </div>
    </header>
    <div class="case-grid">
      ${renderSpine(state)}
      <div class="canvas">
        <div class="lens-tabs" role="tablist" aria-label="${esc(t("nav.spaces"))}">
          ${LENSES.map(([id, key], index) => `<button class="lens-tab ${c.lens === id ? "active" : ""}" type="button" role="tab" aria-selected="${c.lens === id}" data-lens="${id}"><span class="num">${String(index + 1).padStart(2, "0")}</span>${esc(t(key))}</button>`).join("")}
        </div>
        ${renderLens(state)}
      </div>
      ${renderInspector(state)}
    </div>
  </div>`;
}

function renderSpine(state) {
  const c = state.case;
  const siblings = toArray(c.siblings);
  const related = toArray(c.related && c.related.nodes).filter((node) => !node.core);
  const sessions = toArray(c.sessions);
  return `<aside class="spine" aria-label="${esc(t("case.spine.objects"))}">
    <div class="spine-section">
      <div class="spine-heading">${esc(t("case.spine.objects"))}<span class="count">${siblings.length}</span></div>
      <div class="spine-list">
        ${siblings.length ? siblings.slice(0, 14).map((entity) => {
          const id = entity.id || entity.ID;
          const active = id === c.entityId;
          return `<button class="spine-item ${active ? "active" : ""}" type="button" data-open-case="${esc(c.entityType)}" data-entity-id="${esc(id)}" data-workspace-id="${esc(c.workspaceId)}">
            <span class="spine-glyph">${esc(short(c.entityType, 2).toUpperCase())}</span>
            <span><span class="spine-name">${esc(id)}</span><span class="spine-sub">${esc(entity.state || "—")}</span></span>
          </button>`;
        }).join("") : `<p class="tiny muted">${esc(t("empty.noEntity.copy"))}</p>`}
      </div>
      <div class="spine-create"><button class="btn btn-sm btn-ghost" type="button" data-action="new-entity">${icon("plus")} ${esc(t("case.newEntity"))}</button></div>
    </div>
    <div class="spine-section">
      <div class="spine-heading">${esc(t("case.spine.related"))}<span class="count">${related.length}</span></div>
      <div class="spine-list">
        ${related.length ? related.slice(0, 12).map((node) => `<button class="spine-item ${c.selectedRelated === node.id ? "active" : ""}" type="button" data-related-id="${esc(node.id)}">
          <span class="spine-glyph">${esc(short(node.kind, 2).toUpperCase())}</span>
          <span><span class="spine-name">${esc(node.label || node.id)}</span><span class="spine-sub">${esc(node.sub || node.kind)}</span></span>
        </button>`).join("") : `<p class="tiny muted">${esc(t("case.spine.empty"))}</p>`}
      </div>
    </div>
    <div class="spine-section">
      <div class="spine-heading">${esc(t("case.spine.events"))}<span class="count">${sessions.length}</span></div>
      <div class="spine-list">
        ${sessions.length ? sessions.slice(0, 6).map((session) => `<button class="spine-item" type="button" data-session-id="${esc(session.id)}">
          <span class="spine-glyph">${esc(short(session.status || "?", 2).toUpperCase())}</span>
          <span><span class="spine-name">${esc(session.command || session.capability || session.id)}</span><span class="spine-sub">${esc(session.status || "—")}</span></span>
        </button>`).join("") : `<p class="tiny muted">${esc(t("execute.noSessions"))}</p>`}
      </div>
    </div>
  </aside>`;
}

function renderInspector(state) {
  const c = state.case;
  const def = c.entityDef || {};
  const roles = toArray(state.auth.roles);
  const permissions = toArray(state.auth.permissions);
  const related = toArray(c.related && c.related.nodes).filter((node) => !node.core);
  const history = historyItems(state);
  return `<aside class="inspector" aria-label="${esc(t("case.inspector"))}">
    <div class="inspector-head">
      <div class="inspector-title">${esc(t("case.inspector"))}</div>
      <button class="icon-btn" type="button" data-action="close-inspector" aria-label="${esc(t("modal.close"))}">${icon("close")}</button>
    </div>
    <div class="inspector-body">
      <section class="inspector-section">
        <div class="inspector-label">${esc(t("case.inspector.identity"))}</div>
        <div class="kv">
          <div class="kv-row"><span class="kv-key">${esc(t("case.entity"))}</span><span class="kv-value mono">${esc(c.entityType)}</span></div>
          <div class="kv-row"><span class="kv-key">ID</span><span class="kv-value mono">${esc(c.entityId)}</span></div>
          <div class="kv-row"><span class="kv-key">${esc(t("case.state"))}</span><span class="kv-value">${esc(c.entity.state || "—")}</span></div>
          <div class="kv-row"><span class="kv-key">${esc(t("case.workspace"))}</span><span class="kv-value">${esc(c.workspaceId)}</span></div>
          <div class="kv-row"><span class="kv-key">${esc(t("case.role"))}</span><span class="kv-value">${esc(c.view && c.view.role ? c.view.role : "—")}</span></div>
        </div>
      </section>
      <section class="inspector-section">
        <div class="inspector-label">${esc(t("case.inspector.model"))}</div>
        <div class="kv">
          <div class="kv-row"><span class="kv-key">Package</span><span class="kv-value mono">${esc(state.model ? state.model.id : "—")}</span></div>
          <div class="kv-row"><span class="kv-key">Version</span><span class="kv-value mono">${esc(state.model ? `v${state.model.version}` : "—")}</span></div>
          <div class="kv-row"><span class="kv-key">Initial</span><span class="kv-value">${esc(def.initial || "—")}</span></div>
          <div class="kv-row"><span class="kv-key">${esc(t("define.attributes"))}</span><span class="kv-value">${esc(toArray(def.attributes).length)}</span></div>
          <div class="kv-row"><span class="kv-key">${esc(t("define.commands"))}</span><span class="kv-value">${esc(toArray(c.commands).length)}</span></div>
        </div>
      </section>
      <section class="inspector-section">
        <div class="inspector-label">${esc(t("case.inspector.relations"))}</div>
        <div class="tag-row">
          <span class="tag">${esc(t("graph.legend.entity"))} ${esc(1)}</span>
          <span class="tag">${esc(t("graph.legend.command"))} ${esc(toArray(c.commands).length)}</span>
          <span class="tag">${esc(t("evidence.title"))} ${esc(toArray(c.evidence).length)}</span>
          <span class="tag">${esc(t("claims.title"))} ${esc(toArray(c.claims).length)}</span>
        </div>
        ${related.length ? `<div class="kv">${related.slice(0, 4).map((node) => `<div class="kv-row"><span class="kv-key">${esc(node.kind)}</span><span class="kv-value mono">${esc(short(node.label || node.id, 18))}</span></div>`).join("")}</div>` : ""}
      </section>
      <section class="inspector-section">
        <div class="inspector-label">${esc(t("case.inspector.authority"))}</div>
        <div class="tag-row">
          ${roles.length ? roles.map((role) => `<span class="tag green">${esc(role)}</span>`).join("") : `<span class="tag">${esc(t("auth.tokenMode"))}</span>`}
          ${permissions.slice(0, 6).map((permission) => `<span class="tag">${esc(permission)}</span>`).join("")}
        </div>
        <p class="tiny muted">${esc(t("case.boundary"))}</p>
      </section>
      <section class="inspector-section">
        <div class="inspector-label">${esc(t("case.inspector.history"))}</div>
        ${history.length ? `<div class="history-list">${history.slice(0, 8).map((item) => `<div class="history-item">
          <span class="history-dot"></span>
          <span><span class="history-copy">${esc(item.text)}</span><span class="history-time">${esc(asOf(item.at))}</span></span>
        </div>`).join("")}</div>` : `<p class="tiny muted">${esc(t("case.inspector.noHistory"))}</p>`}
      </section>
    </div>
  </aside>`;
}

function historyItems(state) {
  const c = state.case;
  const local = toArray(c.annotations && c.annotations.history).map((item) => ({
    at: item.at,
    text: `${item.kind || "case"} · ${item.status || item.id || ""}`
  }));
  const sessions = toArray(c.sessions).map((session) => ({
    at: session.updated_at || session.created_at,
    text: `${session.command || session.id} · ${session.status || "—"}`
  }));
  const audit = toArray(c.audit).map((entry) => ({
    at: entry.at,
    text: `${entry.action || "audit"} · ${entry.subject || ""}`
  }));
  return [...local, ...sessions, ...audit].filter((item) => item.at).sort((a, b) => new Date(b.at) - new Date(a.at));
}

function skeletonBlock() {
  return `<div class="panel-body"><div class="skeleton skeleton-block"></div><div class="skeleton skeleton-line"></div><div class="skeleton skeleton-line short"></div></div>`;
}
