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
  const roleSchemas = toArray(c.roleSchemas).filter((schema) => schema.entity_type === c.entityType);
  const matrixCommands = commands.map((command) => ({
    ...command,
    roles: roleSchemas.filter((schema) => toArray(schema.actions).includes(command.name)).map((schema) => schema.role)
  }));
  const workspace = toArray(state.workspaces).find((item) => item.id === c.workspaceId) || { roles: [] };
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
        ${panel(t("define.authority"), t("define.authority.meta"), authorityMatrix([workspace], matrixCommands))}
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
  const caseCapabilities = new Set(toArray(c.commands).map((command) => command.capability).filter(Boolean));
  const goals = toArray(operating.goals).filter((goal) => caseCapabilities.has(goal.capability));
  const tasks = toArray(operating.tasks).filter((task) => taskTouchesCase(task, c));
  const scores = toArray(c.capabilities && c.capabilities.scores).filter((score) => caseCapabilities.has(score.capability));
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

function taskTouchesCase(task, c) {
  const input = task.input || {};
  if (input.entity_type && input.entity_type !== c.entityType) return false;
  return input.entity_id === c.entityId
    || input.entity === c.entityId
    || (input.entity_type === c.entityType && !input.entity_id && !input.entity);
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
    const bound = taskTouchesCase(task, c);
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
    ? sessions.find((session) => session.command === primary.name) || null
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
          ${panel(t("execute.sessions"), t("execute.sessions.meta"), renderSessions(sessions, toArray(state.auth && state.auth.permissions).includes("execution.verify"), (state.auth && state.auth.actor) || ""))}
          <div class="boundary-note rust">${esc(t("execute.boundary"))}</div>
        </div>
      </div>
    </div>`;
}

function resolveActions(state) {
  const c = state.case;
  const allowed = new Map();
  for (const action of toArray(c.view && c.view.actions)) allowed.set(action.name, { ...action });
  return toArray(c.commands)
    .filter((command) => allowed.has(command.name))
    .map((command) => ({ ...command, ...allowed.get(command.name) }));
}

function activeGrant(c, command, actor = "") {
  const now = Date.now();
  return toArray(c.grants).find((grant) => {
    if (String(grant.command || "") !== String(command || "")) return false;
    if (actor && grant.actor_id && grant.actor_id !== actor) return false;
    if (grant.revoked_at) return false;
    if (grant.not_before && new Date(grant.not_before).getTime() > now) return false;
    if (grant.expires_at && new Date(grant.expires_at).getTime() <= now) return false;
    if (Number(grant.max_calls || 0) > 0 && Number(grant.used || 0) >= Number(grant.max_calls)) return false;
    return true;
  }) || null;
}

function renderRail(state, action, session) {
  const c = state.case;
  const command = action ? action.name : "";
  const decisions = toArray(c.decisions).filter((item) => command && item.subject === command);
  const requests = toArray(c.authorizationRequests).filter((item) => command && item.command === command);
  const grant = command ? activeGrant(c, command, (state.auth && state.auth.actor) || "") : null;
  const requested = requests.find((item) => item.status === "requested");
  const proposalStatus = action ? (c.draft && c.draft.length ? "draft" : "proposed") : "blocked";
  const decisionStatus = decisions.length ? "local" : "open";
  const authorizationStatus = grant ? "granted" : session && session.grant_id ? "stale" : requested ? "requested" : "open";
  const executionStatus = session ? session.status : "open";
  const verificationStatus = session && session.verification_status ? session.verification_status : "open";
  const authorizationRef = grant ? grant.id : session && session.grant_id ? session.grant_id : "";
  const actor = (state.auth && state.auth.actor) || "";
  const canRevoke = Boolean(grant) && toArray(state.auth && state.auth.permissions).includes("grant.issue")
    && [grant.issuer_id, grant.authorizer_id, grant.owner_id].filter(Boolean).includes(actor);
  return `<div class="status-rail">
    ${railStep(t("execute.proposal"), proposalStatus, action ? action.name : t("execute.noApplicableCommand"), railTone(proposalStatus))}
    ${railStep(t("execute.decision"), decisionStatus, decisions.length ? short(decisions[0].id, 12) : t("execute.notExecuted"), railTone(decisionStatus))}
    ${railStep(t("execute.authorization"), authorizationStatus, authorizationRef ? short(authorizationRef, 12) : t("execute.needGrant"), railTone(authorizationStatus))}
    ${railStep(t("execute.execution"), executionStatus, session ? short(session.id, 12) : t("execute.notExecuted"), railTone(executionStatus))}
    ${railStep(t("execute.verification"), verificationStatus, session && session.business_result ? short(session.business_result, 16) : t("execute.noVerification"), railTone(verificationStatus))}
  </div>
  ${canRevoke ? `<div class="row mt-6"><button class="btn btn-sm btn-ghost" type="button" data-action="revoke-grant" data-grant="${esc(grant.id)}">${esc(t("execute.revokeGrant"))}</button></div>` : ""}`;
}

function railTone(status) {
  const value = String(status || "").toLowerCase();
  if (["verified"].includes(value)) return "done";
  if (["executing", "running", "requested", "proposed", "draft", "local", "recorded", "succeeded", "granted"].includes(value)) return "current";
  if (["failed", "rejected", "denied", "expired", "stale", "blocked"].includes(value)) return "blocked";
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
  const permissions = toArray(state.auth && state.auth.permissions);
  const canRequest = permissions.includes("grant.issue") || permissions.includes("execution.request");
  const canExecute = permissions.includes("execution.request");
  return `<div class="stack-6">${actions.map((action) => {
    const capability = action.capability || "—";
    const risk = action.risk || "—";
    const permission = action.permission || "—";
    const allowed = actionMatchesState(action, state.case.entity && state.case.entity.state);
    return `<div class="evidence-item ${allowed ? "" : "is-blocked"}">
      <div class="evidence-glyph">${icon(["R3", "R4"].includes(action.risk) ? "alert" : "execute")}</div>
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
              ${canRequest ? `<button class="btn btn-sm" type="button" data-action="request-authorization" data-command="${esc(action.name)}" data-capability="${esc(capability)}" data-risk="${esc(risk)}" data-permission="${esc(permission)}">${esc(t("execute.requestAuthorization"))}</button>` : ""}
              ${canExecute ? `<button class="btn btn-sm btn-primary" type="button" data-action="execute-command" data-command="${esc(action.name)}" data-capability="${esc(capability)}" data-risk="${esc(risk)}" data-permission="${esc(permission)}">${esc(t("execute.execute"))}</button>` : ""}
            </div>
            <div class="tiny muted mt-5">${esc(t("execute.needGrant"))}</div>`
          : `<div class="tiny rust mt-7">${esc(t("execute.stateBlockedDetail"))} ${esc(t("execute.currentState"))}: ${esc(currentState)}.</div>`}
      </div>
    </div>`;
  }).join("")}</div>`;
}

function renderSessions(sessions, canVerify = false, actor = "") {
  const items = toArray(sessions);
  if (!items.length) return emptyState({ mark: "execute", title: t("execute.noSessions") });
  return `<div class="session-list">${items.slice(0, 8).map((session) => {
    const status = String(session.status || "unknown").toLowerCase();
    const verified = session.verification_status === "verified";
    const statusClass = status === "failed" || status === "rejected" ? "rust" : status === "waiting" || status === "suspended" ? "amber" : ["requested", "authorized", "running", "succeeded"].includes(status) ? "blue" : "";
    const independent = !actor || (session.actor_id !== actor && session.requester_id !== actor);
    const showVerify = canVerify && independent && status === "succeeded" && !verified;
    return `<div class="session-card">
      <div class="session-top">
        <span class="session-cmd">${esc(session.command || session.capability || "—")}</span>
        <span class="tag ${statusClass}">${esc(humanize(status))}</span>
        <span class="tag ${verified ? "green" : ""}">${esc(session.verification_status || "unverified")}</span>
        <span class="session-id">${esc(short(session.id, 14))}</span>
      </div>
      <div class="session-meta">${esc(session.actor_id || "—")} · ${esc(asOf(session.created_at))}</div>
      <div class="session-meta">${esc(session.execution_status || "")} ${session.business_result ? `· ${esc(session.business_result)}` : ""} ${session.model_version ? `· model ${esc(session.model_version)}` : "· model unbound"}</div>
      ${showVerify ? `<div class="row mt-6"><button class="btn btn-sm" type="button" data-action="verify-session" data-session="${esc(session.id)}">${esc(t("execute.verify"))}</button></div>` : ""}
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
  const outcome = c.outcome || null;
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
  const boundVersion = c.entity && c.entity.model_version;
  const releases = boundVersion ? [{ version: boundVersion, status: "entity-bound" }] : [];
  return `${lensIntro(state, "lens.evolve.title", "lens.evolve.copy")}
    <div class="lens-grid">
      <div class="stack">
        ${panel(t("evolve.releases"), t("evolve.releases.meta"), renderReleases(releases))}
        ${panel(t("evolve.diff"), t("evolve.diff.meta"), emptyState({ mark: "evolve", title: t("evolve.noDiff") }))}
      </div>
      <div class="stack">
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

export function renderProposals(proposals, compact, canManage = false) {
  const items = toArray(proposals);
  if (!items.length) return emptyState({ mark: "evolve", title: compact ? t("define.noProposals") : t("evolve.noProposals") });
  return `<div class="stack-6">${items.slice(0, 8).map((proposal) => {
    const patch = proposal.patch || (proposal.details && proposal.details.patch);
    const hasPatch = patch && typeof patch === "object" && Object.keys(patch).length > 0;
    const approved = String(proposal.status) === "approved";
    const applyTitle = approved && !hasPatch ? ` title="${esc(t("evolve.patchMissing"))}"` : "";
    return `<div class="evidence-item">
    <div class="evidence-glyph">${icon("evolve")}</div>
    <div>
      <div class="evidence-title">${esc(proposal.metric || proposal.id)} · ${esc(proposal.status || "—")}</div>
      <div class="evidence-meta">${esc(t("evaluate.variance"))} ${esc(fmtNumber(proposal.variance))} · ${esc(t("evaluate.actual"))} ${esc(fmtNumber(proposal.actual))} / ${esc(t("evaluate.target"))} ${esc(fmtNumber(proposal.target))}</div>
      <div class="evidence-meta">${esc(proposal.recommendation || "")}</div>
      ${!compact && canManage ? `<div class="row mt-6">
        <button class="btn btn-sm" type="button" data-action="decide-proposal" data-proposal="${esc(proposal.id)}">${esc(t("execute.recordDecision"))}</button>
        <button class="btn btn-sm btn-ghost" type="button" data-action="apply-proposal" data-proposal="${esc(proposal.id)}" ${approved && hasPatch ? "" : "disabled"}${applyTitle}>${esc(t("evolve.change"))}</button>
      </div>` : ""}
    </div>
  </div>`;
  }).join("")}</div>`;
}
