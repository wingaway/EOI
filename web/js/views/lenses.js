import {
  asOf, esc, fmtNumber, humanize, pct, short, toArray, toneForStatus
} from "../format.js";
import { statusLabel, t } from "../i18n.js";
import { icon, emptyState } from "../dom.js";
import {
  activityTimeline, authorityMatrix, capabilityMatrix, caseEventTimeline, claimDonut, diffRows, evidenceChain,
  metricBullet, relationGraph, riskProfile
} from "../charts.js";

export function renderLens(state) {
  const lens = state.case.lens || "understand";
  const renderers = {
    understand: renderUnderstand,
    define: renderDefine,
    organize: renderOrganize,
    execute: renderExecute,
    evaluate: renderEvaluate,
    evolve: renderEvolve
  };
  return (renderers[lens] || renderUnderstand)(state);
}

function panel(title, meta, body, action = "") {
  return `<section class="panel">
    <div class="panel-head">
      <div class="panel-title">${esc(title)}</div>
      ${meta ? `<div class="panel-meta">${esc(meta)}</div>` : ""}
      ${action}
    </div>
    <div class="panel-body">${body}</div>
  </section>`;
}

function lensIntro(state, titleKey, copyKey) {
  return `<div class="lens-intro">
    <div>
      <h3>${esc(t(titleKey))}</h3>
      <p>${esc(t(copyKey))}</p>
    </div>
  </div>`;
}

function renderUnderstand(state) {
  const c = state.case;
  return `${lensIntro(state, "lens.understand.title", "lens.understand.copy")}
    <div class="lens-grid wide">
      ${panel(t("graph.title"), t("graph.meta"), relationGraph(c.related, c.selectedRelated), "")}
    </div>
    <div class="lens-grid even mt-14">
      <div class="stack">
        ${panel(t("claims.title"), t("claims.composition.meta"), `${toArray(c.claims).length ? `<div class="chart-band">${claimDonut(c.claims)}</div><div class="divider"></div>` : ""}${renderClaims(c.claims)}`, "")}
        <div class="boundary-note">${esc(t("claims.meta"))}. ${esc(t("case.boundary"))}</div>
      </div>
      <div class="stack">
        ${panel(t("evidence.title"), t("evidence.meta"), renderEvidence(c.evidence), "")}
      </div>
    </div>`;
}

function renderClaims(claims) {
  const items = toArray(claims);
  if (!items.length) return emptyState({ mark: "file", title: t("claims.empty") });
  return `<div class="claim-list">${items.map((claim) => {
    const status = String(claim.status || "standard").toLowerCase();
    const labelKey = status === "confirmed" ? "claims.confirmed_status" : status === "rejected" ? "claims.rejected_status" : `claims.${status}`;
    const label = t(labelKey) === labelKey ? humanize(status) : t(labelKey);
    const annotation = claim.annotation;
    return `<div class="claim" data-claim-id="${esc(claim.id)}">
      <div class="claim-main">
        <div class="claim-label">${esc(claim.label || claim.id)} <span class="status ${esc(status)}">${esc(label)}</span></div>
        <div class="claim-value${typeof claim.value === "string" && claim.value.length > 24 ? " mono" : ""}">${renderValue(claim.value)}</div>
        <div class="claim-source">${esc(t("claims.source"))}: ${esc(claim.source || "—")} · ${esc(t("claims.asOf"))} ${esc(asOf(claim.asOf))}</div>
        ${annotation && annotation.note ? `<div class="boundary-note mt-6">${esc(annotation.note)}</div>` : ""}
      </div>
      <div class="claim-actions">
        <button class="icon-btn" type="button" title="${esc(t("claims.challenge"))}" aria-label="${esc(t("claims.challenge"))}" data-claim-action="challenge" data-claim-id="${esc(claim.id)}">${icon("alert")}</button>
        <button class="icon-btn" type="button" title="${esc(t("claims.confirm"))}" aria-label="${esc(t("claims.confirm"))}" data-claim-action="confirm" data-claim-id="${esc(claim.id)}">${icon("check")}</button>
        <button class="icon-btn" type="button" title="${esc(t("claims.reject"))}" aria-label="${esc(t("claims.reject"))}" data-claim-action="reject" data-claim-id="${esc(claim.id)}">${icon("x")}</button>
      </div>
    </div>`;
  }).join("")}</div>`;
}

function renderEvidence(evidence) {
  const items = toArray(evidence);
  if (!items.length) return emptyState({ mark: "file", title: t("evidence.empty") });
  return `<div class="evidence-list">${items.slice(0, 6).map((item) => `<div class="evidence-item">
    <div class="evidence-glyph">${icon("file")}</div>
    <div>
      <div class="evidence-title">${esc(item.title || item.id)}</div>
      <div class="evidence-meta">${esc(item.detail || "")}</div>
      <div class="evidence-meta">${esc(t("evidence.asOf"))} ${esc(asOf(item.asOf))} · ${esc(item.completeness || "")}</div>
      ${evidenceChain(item.chain)}
      <div class="row mt-6"><button class="tiny-link" type="button" data-evidence-id="${esc(item.id)}">${esc(t("evidence.open"))}</button></div>
    </div>
  </div>`).join("")}</div>`;
}

function renderValue(value) {
  if (value === null || value === undefined) return "—";
  if (typeof value === "object") return `<span class="mono">${esc(JSON.stringify(value))}</span>`;
  return esc(String(value));
}

function renderDefine(state) {
  const c = state.case;
  const def = c.entityDef || { attributes: [], states: [], initial: "" };
  const commands = toArray(c.commands);
  const rules = toArray(state.pkg && state.pkg.rules).filter((rule) => rule.entity === c.entityType || commands.some((command) => command.name === rule.command));
  const proposals = toArray(c.proposals);
  return `${lensIntro(state, "lens.define.title", "lens.define.copy")}
    <div class="lens-grid">
      <div class="stack">
        ${panel(t("define.definition"), t("define.definition.meta"), `
          <div class="kv">
            <div class="kv-row"><span class="kv-key">${esc(t("case.entity"))}</span><span class="kv-value mono">${esc(def.name || c.entityType)}</span></div>
            <div class="kv-row"><span class="kv-key">${esc(t("define.states"))}</span><span class="kv-value">${renderStates(def)}</span></div>
          </div>
          <div class="divider"></div>
          <div class="inspector-label">${esc(t("define.attributes"))}</div>
          ${renderAttributes(def.attributes)}
        `)}
        ${panel(t("define.commands"), `${commands.length}`, renderCommandDefinitions(commands))}
      </div>
      <div class="stack">
        ${panel(t("define.rules"), `${rules.length}`, renderRules(rules))}
        ${panel(t("define.proposals"), t("define.proposals.meta"), renderProposals(proposals, true))}
        <div class="boundary-note amber">${esc(t("define.boundary"))}</div>
      </div>
    </div>`;
}

function renderStates(def) {
  const states = toArray(def.states);
  if (!states.length) return `<span class="muted">${esc(def.initial || "—")}</span>`;
  return `<span class="tag-row">${states.map((state) => `<span class="tag ${state === def.initial ? "green" : ""}">${esc(state)}</span>`).join("")}</span>`;
}

function renderAttributes(attributes) {
  const items = toArray(attributes);
  if (!items.length) return `<p class="tiny muted">${esc(t("define.attributes"))}: —</p>`;
  return `<table class="matrix-table">
    <thead><tr><th>${esc(t("define.field"))}</th><th>Type</th><th>${esc(t("modal.required"))}</th></tr></thead>
    <tbody>${items.map((item) => `<tr><td class="matrix-name">${esc(item.name)}</td><td class="matrix-code">${esc(item.type || "—")}</td><td>${item.required ? "✓" : "—"}</td></tr>`).join("")}</tbody>
  </table>`;
}

function renderCommandDefinitions(commands) {
  if (!commands.length) return emptyState({ mark: "execute", title: t("execute.noActions") });
  return `<div class="stack-6">${commands.map((command) => `<div class="evidence-item">
    <div class="evidence-glyph">${icon("execute")}</div>
    <div>
      <div class="evidence-title">${esc(command.name)}</div>
      <div class="evidence-meta">${esc(command.capability || "—")} · ${esc(command.permission || "—")} · ${esc(command.risk || "—")}</div>
      <div class="evidence-chain">
        <span class="chain-node">${esc(toArray(command.from).join(" / ") || "—")}</span>
        <span class="chain-arrow">→</span>
        <span class="chain-node">${esc(command.to || "—")}</span>
      </div>
    </div>
  </div>`).join("")}</div>`;
}

function renderRules(rules) {
  if (!rules.length) return emptyState({ mark: "define", title: t("define.rules") });
  return `<div class="stack-6">${rules.map((rule) => `<div class="evidence-item">
    <div class="evidence-glyph">${icon("define")}</div>
    <div>
      <div class="evidence-title">${esc(rule.id || rule.name)}</div>
      <div class="evidence-meta">${esc(rule.kind || "")} · ${esc(rule.effect || "")} · ${esc(rule.message || "")}</div>
      <div class="evidence-meta mono">${esc(rule.expression || "")}</div>
    </div>
  </div>`).join("")}</div>`;
}

function renderOrganize(state) {
  const c = state.case;
  const operating = c.operating || {};
  const goals = toArray(operating.goals);
  const tasks = toArray(operating.tasks);
  const scores = toArray(c.capabilities && c.capabilities.scores);
  const caseCapabilities = new Set(toArray(c.commands).map((command) => command.capability).filter(Boolean));
  return `${lensIntro(state, "lens.organize.title", "lens.organize.copy")}
    <div class="lens-grid even">
      <div class="stack">
        ${panel(t("organize.goals"), t("organize.goals.meta"), renderGoals(goals, caseCapabilities))}
      </div>
      <div class="stack">
        ${panel(t("organize.activities"), t("organize.activities.meta"), renderTasks(tasks, c))}
      </div>
    </div>
    <div class="lens-grid wide mt-14">
      ${panel(t("organize.capabilities"), t("organize.capabilities.meta"), capabilityMatrix(scores))}
    </div>
    <div class="lens-grid wide mt-14">
      ${panel(t("organize.timeline"), t("organize.timeline.meta"), activityTimeline(tasks))}
    </div>`;
}

function renderGoals(goals, caseCapabilities) {
  if (!goals.length) return emptyState({ mark: "target", title: t("organize.noGoals") });
  return `<div class="stack-6">${goals.map((goal) => {
    const bound = caseCapabilities.has(goal.capability);
    return `<div class="evidence-item">
      <div class="evidence-glyph">${icon("target")}</div>
      <div>
        <div class="evidence-title">${esc(goal.name || goal.id)} ${bound ? `<span class="tag green">${esc(t("case.case"))}</span>` : ""}</div>
        <div class="evidence-meta">${esc(goal.owner || "—")} · ${esc(goal.metric || "—")} · ${esc(t("evaluate.target"))} ${esc(fmtNumber(goal.target))}</div>
        <div class="evidence-meta mono">${esc(goal.capability || "—")} · ${esc(goal.status || "—")}</div>
      </div>
    </div>`;
  }).join("")}</div>`;
}

function renderTasks(tasks, c) {
  const items = toArray(tasks);
  if (!items.length) return emptyState({ mark: "organize", title: t("organize.noTasks") });
  return `<div class="stack-6">${items.slice(0, 12).map((task) => {
    const input = task.input || {};
    const bound = input.entity_id === c.entityId || input.entity === c.entityId || input.entity_type === c.entityType;
    return `<div class="evidence-item">
      <div class="evidence-glyph">${icon("branch")}</div>
      <div>
        <div class="evidence-title">${esc(task.name || task.id)} ${bound ? `<span class="tag green">${esc(t("case.case"))}</span>` : ""}</div>
        <div class="evidence-meta">${esc(task.owner || "—")} · ${esc(task.capability || "—")} · ${esc(task.status || "—")}</div>
        <div class="evidence-meta mono">${esc(toArray(task.depends_on).join(" → ") || "—")}</div>
      </div>
    </div>`;
  }).join("")}</div>`;
}

function renderExecute(state) {
  const c = state.case;
  const actions = resolveActions(state);
  const entityState = c.entity && c.entity.state;
  const executable = actions.filter((action) => actionMatchesState(action, entityState));
  const riskRows = actions.map((action) => ({ ...action, available: actionMatchesState(action, entityState) }));
  const primary = executable[0] || null;
  const sessions = toArray(c.sessions);
  const latest = primary
    ? sessions.find((session) => session.command === primary.name || session.capability === primary.capability) || null
    : null;
  return `${lensIntro(state, "lens.execute.title", "lens.execute.copy")}
    <div class="stack">
      ${panel(t("execute.rail"), "", renderRail(state, primary, latest))}
      <div class="lens-grid">
        <div class="stack">
          ${panel(t("execute.riskProfile"), t("execute.riskProfile.meta"), riskProfile(riskRows))}
          ${panel(t("execute.actions"), t("execute.actions.meta"), renderActions(state, actions))}
        </div>
        <div class="stack">
          ${panel(t("execute.sessions"), t("execute.sessions.meta"), renderSessions(sessions))}
          <div class="boundary-note rust">${esc(t("execute.boundary"))}</div>
        </div>
      </div>
    </div>`;
}

function resolveActions(state) {
  const c = state.case;
  const byName = new Map();
  for (const command of toArray(c.commands)) byName.set(command.name, { ...command });
  for (const action of toArray(c.view && c.view.actions)) {
    byName.set(action.name, { ...(byName.get(action.name) || {}), ...action });
  }
  return [...byName.values()];
}

function renderRail(state, action, session) {
  const c = state.case;
  const command = action ? action.name : "";
  const decisions = toArray(c.decisions).filter((item) => command && item.subject === command);
  const requests = toArray(c.authorizationRequests).filter((item) => command && item.command === command);
  const granted = requests.find((item) => item.status === "granted");
  const requested = requests.find((item) => item.status === "requested");
  const proposalStatus = action ? (c.draft && c.draft.length ? "draft" : "proposed") : "blocked";
  const decisionStatus = decisions.length ? "decided" : session ? "recorded" : "open";
  const authorizationStatus = granted ? "granted" : session && session.grant_id ? "granted" : requested ? "requested" : "open";
  const executionStatus = session ? session.status : "open";
  const verificationStatus = session && session.verification_status ? session.verification_status : "open";
  const authorizationRef = granted ? granted.id : session && session.grant_id ? session.grant_id : "";
  return `<div class="status-rail">
    ${railStep(t("execute.proposal"), proposalStatus, action ? action.name : t("execute.noApplicableCommand"), railTone(proposalStatus))}
    ${railStep(t("execute.decision"), decisionStatus, decisions.length ? short(decisions[0].id, 12) : session ? short(session.id, 12) : t("execute.notExecuted"), railTone(decisionStatus))}
    ${railStep(t("execute.authorization"), authorizationStatus, authorizationRef ? short(authorizationRef, 12) : t("execute.needGrant"), railTone(authorizationStatus))}
    ${railStep(t("execute.execution"), executionStatus, session ? short(session.id, 12) : t("execute.notExecuted"), railTone(executionStatus))}
    ${railStep(t("execute.verification"), verificationStatus, session && session.business_result ? short(session.business_result, 16) : t("execute.noVerification"), railTone(verificationStatus))}
  </div>`;
}

function railTone(status) {
  const value = String(status || "").toLowerCase();
  if (["executed", "succeeded", "verified", "granted", "decided", "recorded"].includes(value)) return "done";
  if (["executing", "running", "requested", "proposed", "draft"].includes(value)) return "current";
  if (["failed", "rejected", "denied", "expired"].includes(value)) return "blocked";
  return "";
}

function railStep(label, status, sub, tone = "") {
  return `<div class="rail-step ${esc(tone)}">
    <div class="rail-label">${esc(label)}</div>
    <div class="rail-value">${esc(statusLabel(status))}</div>
    <div class="rail-sub">${esc(sub || "—")}</div>
  </div>`;
}

function actionMatchesState(action, state) {
  const from = toArray(action.from).map((value) => String(value).toLowerCase());
  if (!from.length) return true;
  return from.includes(String(state || "").toLowerCase());
}

function renderActions(state, actions) {
  if (!actions.length) return emptyState({ mark: "execute", title: t("execute.noActions") });
  const currentState = state.case.entity && state.case.entity.state ? state.case.entity.state : "—";
  return `<div class="stack-6">${actions.map((action) => {
    const capability = action.capability || "—";
    const risk = action.risk || "—";
    const permission = action.permission || "—";
    const allowed = actionMatchesState(action, state.case.entity && state.case.entity.state);
    return `<div class="evidence-item ${allowed ? "" : "is-blocked"}">
      <div class="evidence-glyph">${icon(action.risk === "high" ? "alert" : "execute")}</div>
      <div>
        <div class="evidence-title">${esc(action.name)} ${allowed ? "" : `<span class="tag rust">${esc(t("execute.stateBlocked"))}</span>`}</div>
        <div class="evidence-meta">${esc(t("execute.capability"))}: ${esc(capability)} · ${esc(t("execute.permission"))}: ${esc(permission)} · ${esc(t("execute.risk"))}: ${esc(risk)}</div>
        <div class="evidence-chain">
          <span class="chain-node">${esc(toArray(action.from).join(" / ") || "—")}</span>
          <span class="chain-arrow">→</span>
          <span class="chain-node">${esc(action.to || "—")}</span>
        </div>
        ${allowed
          ? `<div class="row mt-7">
              <button class="btn btn-sm btn-ghost" type="button" data-action="record-decision" data-command="${esc(action.name)}" data-capability="${esc(capability)}" data-risk="${esc(risk)}" data-permission="${esc(permission)}">${esc(t("execute.recordDecision"))}</button>
              <button class="btn btn-sm" type="button" data-action="request-authorization" data-command="${esc(action.name)}" data-capability="${esc(capability)}" data-risk="${esc(risk)}" data-permission="${esc(permission)}">${esc(t("execute.requestAuthorization"))}</button>
              <button class="btn btn-sm btn-primary" type="button" data-action="execute-command" data-command="${esc(action.name)}" data-capability="${esc(capability)}" data-risk="${esc(risk)}" data-permission="${esc(permission)}">${esc(t("execute.execute"))}</button>
            </div>
            <div class="tiny muted mt-5">${esc(t("execute.needGrant"))}</div>`
          : `<div class="tiny rust mt-7">${esc(t("execute.stateBlockedDetail"))} ${esc(t("execute.currentState"))}: ${esc(currentState)}.</div>`}
      </div>
    </div>`;
  }).join("")}</div>`;
}

function renderSessions(sessions) {
  const items = toArray(sessions);
  if (!items.length) return emptyState({ mark: "execute", title: t("execute.noSessions") });
  return `<div class="session-list">${items.slice(0, 8).map((session) => {
    const status = String(session.status || "unknown").toLowerCase();
    return `<div class="session-card">
      <div class="session-top">
        <span class="session-cmd">${esc(session.command || session.capability || "—")}</span>
        <span class="tag ${toneForStatus(status) === "good" ? "green" : toneForStatus(status) === "bad" ? "rust" : "amber"}">${esc(humanize(status))}</span>
        <span class="session-id">${esc(short(session.id, 14))}</span>
      </div>
      <div class="session-meta">${esc(session.actor_id || "—")} · ${esc(asOf(session.created_at))}</div>
      <div class="session-meta">${esc(session.execution_status || "")} ${session.business_result ? `· ${esc(session.business_result)}` : ""}</div>
      <div class="timeline-mini">
        ${["requested", "authorized", "running", "succeeded"].map((stage) => {
          const rank = ["requested", "authorized", "running", "succeeded", "failed", "cancelled", "rejected"].indexOf(status);
          const stageRank = ["requested", "authorized", "running", "succeeded"].indexOf(stage);
          const cls = status === "failed" || status === "rejected" ? "bad" : rank >= stageRank ? (rank === stageRank ? "current" : "done") : "";
          return `<span class="${cls}"></span>`;
        }).join("")}
      </div>
    </div>`;
  }).join("")}</div>`;
}

function renderEvaluate(state) {
  const c = state.case;
  const operating = c.operating || {};
  const outcomes = Object.values(operating.outcomes || {});
  const outcome = outcomes[0] || null;
  const sessions = toArray(c.sessions);
  const events = [
    ...sessions.map((session) => ({
      at: session.created_at || session.started_at || session.at,
      label: session.command || session.capability || session.id,
      kind: t("execute.sessions"),
      tone: toneForStatus(session.status) || "session"
    })),
    ...toArray(c.decisions).map((decision) => ({
      at: decision.at,
      label: decision.subject || decision.id,
      kind: t("execute.decision"),
      tone: "decision"
    })),
    ...toArray(c.evidence).map((evidence) => ({
      at: evidence.asOf || evidence.as_of,
      label: evidence.title || evidence.id,
      kind: t("evidence.title"),
      tone: "evidence"
    }))
  ].filter((event) => event.at);
  return `${lensIntro(state, "lens.evaluate.title", "lens.evaluate.copy")}
    <div class="lens-grid">
      <div class="stack">
        ${panel(t("evaluate.timeline"), t("evaluate.timeline.meta"), caseEventTimeline(events))}
        ${panel(t("evaluate.outcome"), t("evaluate.outcome.meta"), metricBullet(outcome))}
        ${panel(t("evaluate.sessions"), t("execute.sessions.meta"), renderSessions(sessions))}
      </div>
      <div class="stack">
        ${panel(t("evaluate.guardrails"), "", renderGuardrails(outcome))}
        ${panel(t("evaluate.attribution"), "", renderAttribution(outcome))}
        ${panel(t("evaluate.evidence"), "", renderEvidence(c.evidence))}
      </div>
    </div>`;
}

function renderGuardrails(outcome) {
  const items = toArray(outcome && outcome.guardrails);
  if (!items.length) return `<p class="tiny muted">${esc(t("evaluate.noOutcome"))}</p>`;
  return `<div class="stack-6">${items.map((item) => `<div class="evidence-item">
    <div class="evidence-glyph">${icon(item.passed ? "check" : "alert")}</div>
    <div><div class="evidence-title">${esc(item.name || item.id || "guardrail")}</div><div class="evidence-meta">${esc(item.detail || item.status || "")}</div></div>
  </div>`).join("")}</div>`;
}

function renderAttribution(outcome) {
  const items = toArray(outcome && outcome.attribution);
  if (!items.length) return `<p class="tiny muted">${esc(t("evaluate.noOutcome"))}</p>`;
  return `<div class="stack-6">${items.map((item) => `<div class="evidence-item">
    <div class="evidence-glyph">${icon("link")}</div>
    <div><div class="evidence-title">${esc(item.source || item.id || "—")}</div><div class="evidence-meta">${esc(item.weight ?? "")} ${esc(item.note || "")}</div></div>
  </div>`).join("")}</div>`;
}

function renderEvolve(state) {
  const c = state.case;
  const releases = toArray(c.releases).length ? c.releases : state.releases;
  const diff = state.atlas.diff || c.diff;
  return `${lensIntro(state, "lens.evolve.title", "lens.evolve.copy")}
    <div class="lens-grid">
      <div class="stack">
        ${panel(t("evolve.releases"), t("evolve.releases.meta"), renderReleases(releases))}
        ${panel(t("evolve.diff"), t("evolve.diff.meta"), diff ? diffRows(diff) : emptyState({ mark: "evolve", title: t("evolve.noDiff") }))}
      </div>
      <div class="stack">
        ${panel(t("evolve.proposals"), t("evolve.proposals.meta"), renderProposals(c.proposals, false))}
        <div class="boundary-note amber">${esc(t("evolve.boundary"))}</div>
      </div>
    </div>`;
}

function renderReleases(releases) {
  const items = toArray(releases);
  if (!items.length) return emptyState({ mark: "evolve", title: t("evolve.noDiff") });
  return `<div class="release-list">${items.slice(0, 8).map((release) => `<div class="release-row">
    <span class="release-v">v${esc(release.version || "—")}</span>
    <span>
      <span class="release-meta">${esc(short(release.digest, 16))} · ${esc(release.status || "—")}</span>
      <span class="release-meta">${esc(asOf(release.created_at))}</span>
    </span>
    <span class="release-status">${esc(release.release_status || "")}</span>
  </div>`).join("")}</div>`;
}

function renderProposals(proposals, compact) {
  const items = toArray(proposals);
  if (!items.length) return emptyState({ mark: "evolve", title: compact ? t("define.noProposals") : t("evolve.noProposals") });
  return `<div class="stack-6">${items.slice(0, 8).map((proposal) => `<div class="evidence-item">
    <div class="evidence-glyph">${icon("evolve")}</div>
    <div>
      <div class="evidence-title">${esc(proposal.metric || proposal.id)} · ${esc(proposal.status || "—")}</div>
      <div class="evidence-meta">${esc(t("evaluate.variance"))} ${esc(fmtNumber(proposal.variance))} · ${esc(t("evaluate.actual"))} ${esc(fmtNumber(proposal.actual))} / ${esc(t("evaluate.target"))} ${esc(fmtNumber(proposal.target))}</div>
      <div class="evidence-meta">${esc(proposal.recommendation || "")}</div>
      ${!compact ? `<div class="row mt-6">
        <button class="btn btn-sm" type="button" data-action="decide-proposal" data-proposal="${esc(proposal.id)}">${esc(t("execute.recordDecision"))}</button>
        <button class="btn btn-sm btn-ghost" type="button" data-action="apply-proposal" data-proposal="${esc(proposal.id)}" ${String(proposal.status) === "decided" ? "" : "disabled"}>${esc(t("evolve.change"))}</button>
      </div>` : ""}
    </div>
  </div>`).join("")}</div>`;
}
