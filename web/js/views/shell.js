import { esc, initials, short } from "../format.js";
import { t } from "../i18n.js";
import { icon } from "../dom.js";

const SPACES = [
  { id: "understand", icon: "understand", key: "nav.understand", sub: "nav.understand.sub" },
  { id: "define", icon: "define", key: "nav.define", sub: "nav.define.sub" },
  { id: "organize", icon: "organize", key: "nav.organize", sub: "nav.organize.sub" },
  { id: "execute", icon: "execute", key: "nav.execute", sub: "nav.execute.sub" },
  { id: "evaluate", icon: "evaluate", key: "nav.evaluate", sub: "nav.evaluate.sub" },
  { id: "evolve", icon: "evolve", key: "nav.evolve", sub: "nav.evolve.sub" }
];

export function renderShell(state, route, content) {
  const auth = state.auth;
  const caseState = state.case;
  const hasCase = Boolean(caseState && caseState.id);
  const activeLens = route.name === "case" && hasCase ? caseState.lens : "";
  const sidebar = `
    <aside class="sidebar" aria-label="${esc(t("nav.spaces"))}">
      <div class="brand">
        <div class="brand-mark">E</div>
        <div class="brand-copy">
          <div class="brand-name">EOI</div>
          <div class="brand-sub">${esc(t("brand.sub"))}</div>
        </div>
      </div>
      <nav class="nav-group main-nav">
        <button class="nav-item ${route.name === "overview" ? "active" : ""}" type="button" data-nav="#/overview">
          <span class="nav-icon">${icon("workspace")}</span>
          <span class="nav-text"><span class="nav-title">${esc(t("nav.workspace"))}</span><span class="nav-sub">${esc(t("nav.workspace.sub"))}</span></span>
        </button>
      </nav>
      <div class="nav-group">
        <div class="nav-label">${esc(t("nav.spaces"))}</div>
        ${SPACES.map((space, index) => `
          <button class="nav-item ${activeLens === space.id ? "active" : ""}" type="button"
            data-nav="${hasCase ? `#/case/${encodeURIComponent(caseState.entityType)}/${encodeURIComponent(caseState.entityId)}/${space.id}?ws=${encodeURIComponent(caseState.workspaceId)}` : "#/overview"}"
            ${!hasCase ? "data-needs-case='1'" : ""}>
            <span class="nav-icon">${icon(space.icon)}</span>
            <span class="nav-text"><span class="nav-title">${esc(t(space.key))}</span><span class="nav-sub">${esc(t(space.sub))}</span></span>
            <span class="nav-kbd">${String(index + 1).padStart(2, "0")}</span>
          </button>`).join("")}
      </div>
      <div class="nav-group">
        <div class="nav-label">${esc(t("nav.atlas"))}</div>
        <button class="nav-item ${route.name === "atlas" ? "active" : ""}" type="button" data-nav="#/atlas">
          <span class="nav-icon">${icon("atlas")}</span>
          <span class="nav-text"><span class="nav-title">${esc(t("nav.atlas"))}</span><span class="nav-sub">${esc(t("nav.atlas.sub"))}</span></span>
        </button>
        <button class="nav-item ${route.name === "governance" ? "active" : ""}" type="button" data-nav="#/governance">
          <span class="nav-icon">${icon("governance")}</span>
          <span class="nav-text"><span class="nav-title">${esc(t("nav.governance"))}</span><span class="nav-sub">${esc(t("nav.governance.sub"))}</span></span>
        </button>
      </div>
      <div class="sidebar-spacer"></div>
      <div class="sidebar-foot">
        ${state.model ? `<div class="model-pill" title="${esc(state.model.id)}">
          <span class="model-pill-dot"></span>
          <div class="model-pill-copy">
            <div class="model-pill-id">${esc(state.model.id)}</div>
            <div class="model-pill-meta">v${esc(state.model.version)} · ${esc(short(state.model.digest, 8))}</div>
          </div>
        </div>` : ""}
        <div class="side-actions">
          <button class="side-action" type="button" data-action="language">${esc(state.ui.lang === "zh" ? "EN" : "中文")}</button>
          <button class="side-action" type="button" data-action="logout">${esc(t("auth.signOut"))}</button>
        </div>
      </div>
    </aside>`;

  return `<div class="app" id="app">
    ${sidebar}
    <main class="main" id="main">
      ${renderTopbar(state, route)}
      ${renderIntent(state)}
      <div class="workbench">${content}</div>
      ${hasCase ? renderChangeStrip(caseState) : ""}
    </main>
  </div>`;
}

function renderTopbar(state, route) {
  const crumbs = [];
  crumbs.push(`<span>${esc(state.auth.tenant || "—")}</span>`);
  if (route.name === "case") {
    crumbs.push(`<span class="crumb-sep">/</span><strong class="crumb-type">${esc(state.case.entityType || route.entityType)}</strong>`);
    crumbs.push(`<span class="crumb-sep">/</span><span class="crumb-object">${esc(state.case.entityId || route.entityId)}</span>`);
    if (state.case.lens) crumbs.push(`<span class="crumb-sep">/</span><span>${esc(t(`lens.${state.case.lens}`))}</span>`);
  } else if (route.name === "atlas") {
    crumbs.push(`<span class="crumb-sep">/</span><strong>${esc(t("nav.atlas"))}</strong>`);
  } else if (route.name === "governance") {
    crumbs.push(`<span class="crumb-sep">/</span><strong>${esc(t("nav.governance"))}</strong>`);
  } else {
    crumbs.push(`<span class="crumb-sep">/</span><strong>${esc(t("nav.workspace"))}</strong>`);
  }
  const connected = Boolean(state.model);
  const mode = state.auth.mode === "session" ? t("auth.session") : state.auth.mode === "token" ? t("auth.tokenMode") : "";
  return `<header class="topbar">
    <div class="crumbs">${crumbs.join("")}</div>
    <div class="topbar-spacer"></div>
    <div class="top-actions">
      ${state.model ? `<span class="chip quiet" title="${esc(t("top.boundary"))}">${icon("lock")} ${esc(t("top.boundary"))}</span>` : ""}
      <span class="chip ${connected ? "good" : "warn"}"><span class="chip-dot"></span>${esc(connected ? t("top.connected") : t("top.disconnected"))}${mode ? ` · ${esc(mode)}` : ""}</span>
      <button class="icon-btn" type="button" data-action="toggle-inspector" title="${esc(t("top.inspector"))}" aria-label="${esc(t("top.inspector"))}">${icon("side")}</button>
      <button class="icon-btn" type="button" data-action="language" title="${esc(t("top.language"))}" aria-label="${esc(t("top.language"))}">${esc(state.ui.lang === "zh" ? "EN" : "中")}</button>
      <div class="avatar" title="${esc(state.auth.actor || state.auth.tenant || "EOI")}">${esc(initials(state.auth.actor || state.auth.tenant || "EOI"))}</div>
    </div>
  </header>`;
}

function renderIntent(state) {
  if (!state.model) return "";
  return `<section class="intent-wrap" aria-label="${esc(t("intent.placeholder"))}">
    <form class="intentbar" data-intent-form>
      <span class="intent-icon">${icon("search")}</span>
      <input class="intent-input" name="intent" type="text" autocomplete="off"
        placeholder="${esc(t("intent.placeholder"))}" aria-label="${esc(t("intent.placeholder"))}" data-intent-input>
      <button class="intent-submit" type="submit">${esc(t("intent.submit"))}</button>
      <div class="intent-preview" data-intent-preview></div>
    </form>
    <div class="quick-row">
      <button class="quick" type="button" data-intent-example="blocking">${esc(t("intent.example1"))}</button>
      <button class="quick" type="button" data-intent-example="define">${esc(t("intent.example2"))}</button>
      <button class="quick" type="button" data-intent-example="evaluate">${esc(t("intent.example3"))}</button>
      <button class="quick" type="button" data-intent-example="evolve">${esc(t("intent.example4"))}</button>
    </div>
  </section>`;
}

function renderChangeStrip(caseState) {
  const draft = Array.isArray(caseState.draft) ? caseState.draft : [];
  return `<div class="change-strip ${draft.length ? "" : "empty"}" data-change-strip>
    <span class="change-strip-label">${icon("layers")} ${esc(t("case.change"))} <span class="count">${draft.length}</span></span>
    <div class="change-items">
      ${draft.length ? draft.slice(0, 3).map((item) => `<span class="change-item"><strong>${esc(item.kind || "draft")}</strong> ${esc(short(item.id || item.subject || item.command || "", 20))}</span>`).join("") : `<span class="change-item">${esc(t("case.change.empty"))}</span>`}
    </div>
    <div class="change-actions">
      <button class="btn btn-sm" type="button" data-action="review-draft" ${draft.length ? "" : "disabled"}>${esc(t("case.change.review"))}</button>
      <button class="btn btn-sm btn-ghost" type="button" data-action="discard-draft" ${draft.length ? "" : "disabled"}>${esc(t("case.change.discard"))}</button>
    </div>
  </div>`;
}

export function renderAuthGate(state) {
  const auth = state.auth;
  return `<div class="view">
    <div class="auth-gate">
      <section class="login-card">
        <div class="login-mark">E</div>
        <h1 class="login-title">${esc(t("auth.title"))}</h1>
        <p class="login-copy">${esc(t("auth.copy"))}</p>
        ${auth.error ? `<div class="login-error">${esc(auth.error)}</div>` : ""}
        <form class="login-form" data-login-form>
          <div class="field">
            <label for="tenant">${esc(t("auth.tenant"))}</label>
            <input class="input" id="tenant" name="tenant" value="${esc(auth.tenant || "")}" autocomplete="organization" required>
          </div>
          <div class="field">
            <label for="token">${esc(t("auth.token"))}</label>
            <input class="input" id="token" name="token" type="password" value="${esc(auth.token || "")}" autocomplete="off" required>
          </div>
          <button class="btn btn-primary" type="submit" ${auth.busy ? "disabled" : ""}>${esc(auth.busy ? t("auth.connecting") : t("auth.connect"))}</button>
        </form>
        <p class="login-note">${esc(t("auth.note"))}</p>
        ${auth.ssoEnabled ? `<div class="sso-row"><a class="btn" href="/auth/oidc/start?return=/workspace/">${esc(t("auth.sso"))}</a></div>` : ""}
      </section>
    </div>
  </div>`;
}

export function renderFatal(state) {
  return `<div class="view">
    <div class="auth-gate">
      <section class="login-card">
        <div class="login-mark">!</div>
        <h1 class="login-title">${esc(t("error.title"))}</h1>
        <p class="login-copy">${esc(state.ui.bootError || state.auth.error || t("toast.noModel"))}</p>
        <div class="login-form">
          <button class="btn btn-primary" type="button" data-action="retry">${esc(t("error.retry"))}</button>
        </div>
      </section>
    </div>
  </div>`;
}
