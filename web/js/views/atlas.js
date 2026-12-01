import { asOf, esc, short, toArray } from "../format.js";
import { t } from "../i18n.js";
import { icon, emptyState } from "../dom.js";
import { capabilityMatrix, diffRows, riskProfile } from "../charts.js";
import { renderProposals } from "./lenses.js";

export function renderAtlas(state) {
  const pkg = state.pkg || {};
  const entities = toArray(pkg.entities);
  const commands = toArray(pkg.commands);
  const workspaces = toArray(pkg.workspaces);
  const rules = toArray(pkg.rules);
  const atlas = state.atlas || {};
  const capabilities = atlas.capabilities || (state.case && state.case.capabilities) || { scores: [] };
  return `<div class="view">
    <header class="page-header">
      <div class="page-header-copy">
        <div class="eyebrow">${esc(t("atlas.eyebrow"))}</div>
        <h1 class="display">${esc(t("atlas.title"))}</h1>
        <p class="lede">${esc(t("atlas.lede"))}</p>
      </div>
      <div class="header-actions">
        <button class="btn" type="button" data-action="refresh-atlas">${icon("refresh")} ${esc(t("governance.refresh"))}</button>
        <button class="btn" type="button" data-nav="#/governance">${icon("governance")} ${esc(t("nav.governance"))}</button>
      </div>
    </header>
    <div class="metric-row">
      ${metric(t("atlas.entities"), entities.length, state.model ? state.model.id : "—")}
      ${metric(t("atlas.commands"), commands.length, t("atlas.package"))}
      ${metric(t("atlas.workspaces"), workspaces.length, t("atlas.package"))}
      ${metric(t("atlas.rules"), rules.length, t("atlas.package"))}
    </div>
    <div class="lens-grid mt-14">
      <div class="stack">
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("atlas.entities"))}</div>
            <div class="panel-meta">${esc(t("atlas.entityCount", { n: entities.length }))}</div>
          </div>
          <div class="panel-body">
            ${entities.length ? `<div class="atlas-grid">${entities.map((entity) => `<button class="entity-card" type="button" data-atlas-entity="${esc(entity.name)}">
              <div class="entity-card-head"><span class="case-glyph">${esc(short(entity.name, 2).toUpperCase())}</span><span class="entity-card-name">${esc(entity.name)}</span></div>
              <div class="entity-card-meta">${esc(toArray(entity.states).length)} states · ${esc(toArray(entity.attributes).length)} attributes · initial ${esc(entity.initial || "—")}</div>
              <div class="entity-card-attrs">${toArray(entity.attributes).slice(0, 5).map((attribute) => `<span class="attr-pill">${esc(attribute.name)}</span>`).join("")}</div>
            </button>`).join("")}</div>` : emptyState({ mark: "atlas", title: t("atlas.noEntities") })}
          </div>
        </section>
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("atlas.riskProfile"))}</div>
            <div class="panel-meta">${esc(t("atlas.riskProfile.meta"))}</div>
          </div>
          <div class="panel-body">${riskProfile(commands)}</div>
        </section>
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("atlas.commands"))}</div>
            <div class="panel-meta">${esc(t("atlas.commandCount", { n: commands.length }))}</div>
          </div>
          <div class="panel-body tight">${commandTable(commands)}</div>
        </section>
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("atlas.capabilities"))}</div>
            <div class="panel-meta">${esc(t("organize.capabilities.meta"))}</div>
          </div>
          <div class="panel-body">${capabilityMatrix(capabilities.scores)}</div>
        </section>
      </div>
      <div class="stack">
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("atlas.workspaces"))}</div>
            <div class="panel-meta">${esc(t("atlas.workspaceCount", { n: workspaces.length }))}</div>
          </div>
          <div class="panel-body">${workspaceList(workspaces)}</div>
        </section>
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("atlas.releases"))}</div>
            <div class="panel-meta">${esc(t("evolve.releases.meta"))}</div>
          </div>
          <div class="panel-body">${releaseList(state.releases)}</div>
        </section>
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("evolve.diff"))}</div>
            <div class="panel-meta">${esc(t("evolve.diff.meta"))}</div>
          </div>
          <div class="panel-body">${atlas.diff ? diffRows(atlas.diff) : emptyState({ mark: "evolve", title: t("evolve.noDiff") })}</div>
        </section>
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("evolve.proposals"))}</div>
            <div class="panel-meta">${esc(t("evolve.proposals.meta"))}</div>
          </div>
          <div class="panel-body">${renderProposals(atlas.proposals, false, toArray(state.auth && state.auth.permissions).includes("operating.manage"))}</div>
        </section>
        <section class="panel">
          <div class="panel-head">
            <div class="panel-title">${esc(t("atlas.rules"))}</div>
            <div class="panel-meta">${esc(t("atlas.ruleCount", { n: rules.length }))}</div>
          </div>
          <div class="panel-body">${ruleList(rules)}</div>
        </section>
      </div>
    </div>
  </div>`;
}

function metric(label, value, sub) {
  return `<div class="metric"><div class="metric-label">${esc(label)}</div><div class="metric-value">${esc(value)}</div><div class="metric-sub">${esc(sub)}</div></div>`;
}

function commandTable(commands) {
  if (!commands.length) return emptyState({ mark: "execute", title: t("execute.noActions") });
  return `<table class="matrix-table">
    <thead><tr><th>${esc(t("execute.command"))}</th><th>${esc(t("case.entity"))}</th><th>${esc(t("execute.capability"))}</th><th>${esc(t("execute.permission"))}</th><th>${esc(t("execute.risk"))}</th></tr></thead>
    <tbody>${commands.slice(0, 40).map((command) => `<tr>
      <td class="matrix-name">${esc(command.name)}</td>
      <td class="matrix-code">${esc(command.entity)}</td>
      <td class="matrix-code">${esc(command.capability || "—")}</td>
      <td class="matrix-code">${esc(command.permission || "—")}</td>
      <td>${esc(command.risk || "—")}</td>
    </tr>`).join("")}</tbody>
  </table>`;
}

function workspaceList(workspaces) {
  if (!workspaces.length) return emptyState({ mark: "workspace", title: t("empty.noWorkspace") });
  return `<div class="stack-6">${workspaces.map((workspace) => `<div class="evidence-item">
    <div class="evidence-glyph">${icon("workspace")}</div>
    <div>
      <div class="evidence-title">${esc(workspace.name || workspace.id)}</div>
      <div class="evidence-meta">${esc(workspace.entity)} · ${esc(workspace.kind || "workspace")} · ${esc(toArray(workspace.roles).join(" / ") || "—")}</div>
      <div class="evidence-meta mono">${esc(toArray(workspace.fields).length)} fields · ${esc(workspace.id)}</div>
    </div>
  </div>`).join("")}</div>`;
}

function releaseList(releases) {
  const items = toArray(releases);
  if (!items.length) return emptyState({ mark: "evolve", title: t("evolve.noDiff") });
  return `<div class="release-list">${items.slice(0, 10).map((release) => `<div class="release-row">
    <span class="release-v">v${esc(release.version)}</span>
    <span><span class="release-meta">${esc(short(release.digest, 16))} · ${esc(release.status || "—")}</span><span class="release-meta">${esc(asOf(release.created_at))}</span></span>
    <span class="release-status">${esc(release.release_status || "")}</span>
  </div>`).join("")}</div>`;
}

function ruleList(rules) {
  if (!rules.length) return emptyState({ mark: "define", title: t("define.rules") });
  return `<div class="stack-6">${rules.slice(0, 10).map((rule) => `<div class="evidence-item">
    <div class="evidence-glyph">${icon("define")}</div>
    <div>
      <div class="evidence-title">${esc(rule.id || rule.name)}</div>
      <div class="evidence-meta">${esc(rule.entity || "")} ${esc(rule.command || "")} · ${esc(rule.kind || "")} · ${esc(rule.effect || "")}</div>
      <div class="evidence-meta mono">${esc(rule.expression || "")}</div>
    </div>
  </div>`).join("")}</div>`;
}
