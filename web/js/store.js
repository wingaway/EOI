import { authConfig, configureApi, get, post, safe, sessionInfo } from "./api.js";
import { asOf, short, toArray, unique } from "./format.js";
import { t } from "./i18n.js";

const TENANT_KEY = "eoi.workbench.tenant";
const TOKEN_KEY = "eoi.workbench.token";

const listeners = new Set();

function blankCase() {
  return {
    id: "", entityType: "", entityId: "", workspaceId: "", lens: "understand",
    entity: null, view: null, schema: null, siblings: [], commands: [], entityDef: null,
    claims: [], evidence: [], related: { nodes: [], edges: [] },
    operating: null, capabilities: null, sessions: [], lineage: null, audit: [],
    proposals: [], releases: [], diff: null, roleSchema: null,
    annotations: null, decisions: [], authorizationRequests: [], draft: [],
    selectedRelated: "", selectedClaim: "", loading: false, error: "", loadedAt: "",
    emptyReason: ""
  };
}

export const store = {
  state: {
    auth: {
      tenant: sessionStorage.getItem(TENANT_KEY) || "",
      token: sessionStorage.getItem(TOKEN_KEY) || "",
      session: false, csrf: "", actor: "", permissions: [], roles: [],
      mode: "none", error: "", ssoEnabled: false, busy: false, ready: false
    },
    model: null,
    pkg: null,
    release: null,
    releases: [],
    entityDefs: [],
    workspaces: [],
    workspaceId: "",
    view: "overview",
    case: blankCase(),
    atlas: { loading: false, error: "", diff: null, capabilities: null },
    governance: { loading: false, error: "", sessions: [], approvals: [], delegations: [], audit: [] },
    overview: { loading: false, error: "", cases: [], signals: [], metrics: {} },
    ui: { lang: "en", toastTone: "ok", detail: "normal", bootError: "" }
  },

  subscribe(fn) {
    listeners.add(fn);
    return () => listeners.delete(fn);
  },

  patch(partial) {
    Object.assign(this.state, partial);
    for (const fn of listeners) fn(this.state);
  },

  patchAuth(partial) {
    this.patch({ auth: { ...this.state.auth, ...partial } });
  },

  patchCase(partial) {
    this.patch({ case: { ...this.state.case, ...partial } });
  },

  onUnauthorized() {
    this.patchAuth({ error: t("toast.expired"), ready: false, mode: "none" });
  },

  setAuth({ tenant, token, session = false, csrf = "", actor = "", permissions = [], roles = [], mode = "token" }) {
    if (tenant) sessionStorage.setItem(TENANT_KEY, tenant);
    if (token) sessionStorage.setItem(TOKEN_KEY, token);
    this.patchAuth({ tenant, token, session, csrf, actor, permissions, roles, mode, error: "", ready: true });
  },

  clearAuth() {
    sessionStorage.removeItem(TENANT_KEY);
    sessionStorage.removeItem(TOKEN_KEY);
    this.patchAuth({
      tenant: "", token: "", session: false, csrf: "", actor: "",
      permissions: [], roles: [], mode: "none", ready: false, error: ""
    });
    this.patch({ model: null, pkg: null, release: null, releases: [], entityDefs: [], workspaces: [], workspaceId: "", case: blankCase() });
  },

  async bootstrap() {
    const config = await authConfig();
    if (config.ok && config.data) {
      this.patchAuth({ ssoEnabled: Boolean(config.data.enabled) });
    }
    const session = await sessionInfo();
    if (session.ok && session.data && session.data.tenant_id) {
      this.setAuth({
        tenant: session.data.tenant_id,
        token: "",
        session: true,
        csrf: session.data.csrf || "",
        actor: session.data.actor_id || "",
        permissions: session.data.permissions || [],
        roles: session.data.roles || [],
        mode: "session"
      });
      return this.connect({ session: true });
    }
    const tenant = this.state.auth.tenant;
    const token = this.state.auth.token;
    if (tenant && token) {
      return this.connect({ tenant, token });
    }
    this.patchAuth({ ready: true, mode: "none" });
    return false;
  },

  async connect({ tenant = "", token = "", session = false } = {}) {
    const auth = this.state.auth;
    const nextTenant = tenant || auth.tenant;
    const nextToken = token || auth.token;
    if (!nextTenant || (!session && !nextToken)) {
      this.patchAuth({ error: t("auth.error"), busy: false });
      return false;
    }
    this.patchAuth({ tenant: nextTenant, token: nextToken, session, busy: true, error: "" });
    try {
      const model = await get("/model");
      this.patch({ model });
      this.patchAuth({ ready: true, error: "" });
      sessionStorage.setItem(TENANT_KEY, nextTenant);
      if (nextToken) sessionStorage.setItem(TOKEN_KEY, nextToken);
      const [pkgResult, releasesResult] = await Promise.all([
        safe(get(`/model-releases/${encodeURIComponent(model.version)}`)),
        safe(get("/model-releases"))
      ]);
      const release = pkgResult.ok ? pkgResult.data : null;
      const pkg = release && release.package ? release.package : null;
      const releases = releasesResult.ok ? toArray(releasesResult.data.releases) : [];
      const entityDefs = pkg && Array.isArray(pkg.entities)
        ? pkg.entities
        : toArray(model.entities).map((entity) => ({ name: entity.name, initial: entity.initial, attributes: [], states: [] }));
      const workspaces = toArray(model.workspaces);
      const workspaceId = workspaces.some((ws) => ws.id === this.state.workspaceId)
        ? this.state.workspaceId
        : (workspaces[0] ? workspaces[0].id : "");
      this.patch({ pkg, release, releases, entityDefs, workspaces, workspaceId });
      await this.loadOverview();
      return true;
    } catch (error) {
      this.patchAuth({ busy: false, error: error.message || t("auth.error"), ready: true });
      return false;
    }
  },

  async loadOverview() {
    if (!this.state.model) return;
    this.patch({ overview: { ...this.state.overview, loading: true, error: "" } });
    const workspaces = this.state.workspaces;
    const types = unique(workspaces.map((ws) => ws.entity));
    const results = await Promise.all(types.slice(0, 6).map(async (entityType) => {
      const result = await safe(get(`/entities?entity_type=${encodeURIComponent(entityType)}&limit=40`));
      return { entityType, result };
    }));
    const cases = [];
    for (const { entityType, result } of results) {
      if (!result.ok) continue;
      for (const entity of toArray(result.data.entities)) {
        const workspace = workspaces.find((ws) => ws.entity === entityType);
        cases.push({
          entityType,
          entityId: entity.id || entity.ID || "",
          state: entity.state || "",
          workspaceId: workspace ? workspace.id : "",
          attributes: entity.attributes || {}
        });
      }
    }
    const [sessionsResult, capabilitiesResult, proposalsResult] = await Promise.all([
      safe(get("/eep/sessions")),
      safe(get("/capabilities/map")),
      safe(get("/operating/model-change-proposals"))
    ]);
    const sessions = sessionsResult.ok ? toArray(sessionsResult.data.sessions) : [];
    const capabilities = capabilitiesResult.ok ? capabilitiesResult.data : { scores: [], gaps: 0 };
    const proposals = proposalsResult.ok ? toArray(proposalsResult.data.proposals) : [];
    const signals = [];
    for (const score of toArray(capabilities.scores).filter((item) => Number(item.gap) > 0).slice(0, 4)) {
      signals.push({
        tone: score.priority === "critical" ? "bad" : "warn",
        icon: "branch",
        title: `${score.capability} · ${t("organize.gap")} ${score.gap}`,
        copy: score.recommendation || "",
        meta: score.priority || ""
      });
    }
    for (const session of sessions.filter((item) => ["waiting", "suspended", "failed"].includes(String(item.status).toLowerCase())).slice(0, 4)) {
      signals.push({
        tone: session.status === "failed" ? "bad" : "warn",
        icon: "execute",
        title: `${session.command || session.capability || "Execution"} · ${session.status}`,
        copy: `${session.entity_type || "—"} ${session.entity_id || ""}`,
        meta: short(session.id, 12)
      });
    }
    for (const proposal of proposals.filter((item) => String(item.status).toLowerCase() === "open").slice(0, 3)) {
      signals.push({
        tone: "warn",
        icon: "evolve",
        title: `Model change · ${proposal.metric || proposal.id}`,
        copy: proposal.recommendation || "",
        meta: proposal.status || ""
      });
    }
    const metrics = {
      objects: cases.length,
      commands: toArray(this.state.model.commands).length,
      workspaces: workspaces.length,
      releases: this.state.releases.length,
      sessions: sessions.length,
      gaps: Number(capabilities.gaps || 0)
    };
    this.patch({ overview: { loading: false, error: "", cases, signals, metrics } });
  },

  async loadCase({ entityType = "", entityId = "", workspaceId = "", lens = "" } = {}) {
    const model = this.state.model;
    if (!model) return false;
    const workspaces = this.state.workspaces;
    if (!workspaces.length) {
      this.patchCase({ ...blankCase(), error: t("empty.noWorkspace"), emptyReason: "workspace" });
      return false;
    }
    let workspace = workspaces.find((ws) => ws.id === workspaceId)
      || workspaces.find((ws) => ws.entity === entityType)
      || workspaces.find((ws) => ws.id === this.state.workspaceId)
      || workspaces[0];
    const type = entityType || workspace.entity;
    this.patch({ workspaceId: workspace.id });
    this.patchCase({ ...blankCase(), loading: true, workspaceId: workspace.id, entityType: type, lens: lens || this.state.case.lens || "understand" });

    let siblings = [];
    const siblingsResult = await safe(get(`/entities?entity_type=${encodeURIComponent(type)}&limit=100`));
    if (siblingsResult.ok) siblings = toArray(siblingsResult.data.entities);
    const resolvedId = entityId || (siblings[0] && (siblings[0].id || siblings[0].ID)) || "";
    if (!resolvedId) {
      this.patchCase({
        loading: false, siblings, commands: this.commandsFor(type), entityDef: this.entityDefFor(type),
        emptyReason: "entity", error: ""
      });
      return false;
    }

    const [entityResult, viewResult, schemaResult, operatingResult, capabilitiesResult, sessionsResult, lineageResult, auditResult, proposalsResult, releasesResult, roleSchemaResult] = await Promise.all([
      safe(get(`/entities/${encodeURIComponent(type)}/${encodeURIComponent(resolvedId)}`)),
      safe(get(`/workspaces/${encodeURIComponent(workspace.id)}?entity_id=${encodeURIComponent(resolvedId)}`)),
      safe(get(`/workspaces/${encodeURIComponent(workspace.id)}/schema`)),
      safe(get("/operating")),
      safe(get("/capabilities/map")),
      safe(get("/eep/sessions")),
      safe(get("/data/lineage")),
      safe(get("/audit?limit=40")),
      safe(get("/operating/model-change-proposals")),
      safe(get("/model-releases")),
      safe(get(`/experience/role-schemas/${encodeURIComponent(type)}/${encodeURIComponent((this.state.auth.roles || [])[0] || "operator")}`))
    ]);

    const entity = entityResult.ok ? entityResult.data : null;
    const view = viewResult.ok ? viewResult.data : null;
    const schema = schemaResult.ok ? schemaResult.data : null;
    const operating = operatingResult.ok ? operatingResult.data : null;
    const capabilities = capabilitiesResult.ok ? capabilitiesResult.data : null;
    const sessions = sessionsResult.ok ? toArray(sessionsResult.data.sessions) : [];
    const lineage = lineageResult.ok ? lineageResult.data : null;
    const audit = auditResult.ok ? toArray(auditResult.data.entries) : [];
    const proposals = proposalsResult.ok ? toArray(proposalsResult.data.proposals) : [];
    const releases = releasesResult.ok ? toArray(releasesResult.data.releases) : [];
    const roleSchema = roleSchemaResult.ok ? roleSchemaResult.data : null;
    const entityDef = this.entityDefFor(type);
    const commands = this.commandsFor(type);
    const annotations = loadAnnotations(this.state.auth.tenant, type, resolvedId);
    const base = {
      id: `${type}:${resolvedId}`,
      entityType: type,
      entityId: resolvedId,
      workspaceId: workspace.id,
      lens: lens || this.state.case.lens || "understand",
      entity, view, schema, siblings, entityDef, commands, operating, capabilities,
      sessions: sessions.filter((session) => session.entity_id === resolvedId || (!session.entity_id && session.entity_type === type)),
      lineage, audit, proposals, releases, diff: null, roleSchema,
      annotations, decisions: annotations.decisions, authorizationRequests: annotations.authRequests,
      draft: annotations.drafts, loading: false, error: entity ? "" : (entityResult.error || ""),
      loadedAt: new Date().toISOString(), emptyReason: entity ? "" : "entity",
      selectedRelated: "", selectedClaim: ""
    };
    const claims = deriveClaims(base, annotations);
    const evidence = deriveEvidence(base);
    const related = deriveRelations(base, claims, evidence);
    const withDerived = { ...base, claims, evidence, related };
    this.patchCase(withDerived);
    return Boolean(entity);
  },

  entityDefFor(type) {
    return this.state.entityDefs.find((entity) => entity.name === type) || null;
  },

  commandsFor(type) {
    if (this.state.pkg && Array.isArray(this.state.pkg.commands)) {
      return this.state.pkg.commands.filter((command) => command.entity === type);
    }
    return toArray(this.state.model && this.state.model.commands).filter((command) => command.entity === type);
  },

  selectLens(lens) {
    if (!this.state.case.id) return;
    this.patchCase({ lens });
  },

  selectRelated(id) {
    this.patchCase({ selectedRelated: id });
  },

  selectClaim(id) {
    this.patchCase({ selectedClaim: id });
  },

  annotateClaim(claimId, status, note = "") {
    const current = this.state.case;
    if (!current.id) return;
    const annotations = { ...(current.annotations || emptyAnnotations()) };
    annotations.claims = { ...(annotations.claims || {}) };
    annotations.claims[claimId] = {
      status,
      note,
      by: this.state.auth.actor || "local",
      at: new Date().toISOString()
    };
    const claims = deriveClaims(current, annotations);
    const evidence = deriveEvidence({ ...current, claims });
    annotations.history = [
      ...(annotations.history || []),
      { kind: "claim", id: claimId, status, note, at: new Date().toISOString() }
    ].slice(-80);
    saveAnnotations(this.state.auth.tenant, current.entityType, current.entityId, annotations);
    this.patchCase({ annotations, claims, evidence });
  },

  resetClaim(claimId) {
    const current = this.state.case;
    if (!current.id) return;
    const annotations = { ...(current.annotations || emptyAnnotations()) };
    annotations.claims = { ...(annotations.claims || {}) };
    delete annotations.claims[claimId];
    const claims = deriveClaims(current, annotations);
    this.patchCase({ annotations, claims });
    saveAnnotations(this.state.auth.tenant, current.entityType, current.entityId, annotations);
  },

  recordDecision({ subject, decision, rationale, risk = "" }) {
    const current = this.state.case;
    if (!current.id) return null;
    const annotations = { ...(current.annotations || emptyAnnotations()) };
    const record = {
      id: `DEC-${Date.now().toString(36).toUpperCase()}`,
      subject, decision, rationale, risk,
      actor: this.state.auth.actor || "local",
      at: new Date().toISOString(),
      kind: "decision"
    };
    annotations.decisions = [record, ...(annotations.decisions || [])].slice(0, 50);
    annotations.drafts = [record, ...(annotations.drafts || [])].slice(0, 50);
    annotations.history = [...(annotations.history || []), { kind: "decision", id: record.id, at: record.at }].slice(-80);
    saveAnnotations(this.state.auth.tenant, current.entityType, current.entityId, annotations);
    this.patchCase({ annotations, decisions: annotations.decisions, draft: annotations.drafts });
    return record;
  },

  recordAuthorizationRequest({ command, capability, grantId = "", scope = "", limits = "", expiresAt = "", status = "requested" }) {
    const current = this.state.case;
    if (!current.id) return null;
    const annotations = { ...(current.annotations || emptyAnnotations()) };
    const record = {
      id: grantId || `AUTH-${Date.now().toString(36).toUpperCase()}`,
      command, capability, scope, limits, expiresAt,
      status,
      actor: this.state.auth.actor || "local",
      at: new Date().toISOString(),
      kind: "authorization"
    };
    annotations.authRequests = [record, ...(annotations.authRequests || [])].slice(0, 50);
    annotations.drafts = [record, ...(annotations.drafts || [])].slice(0, 50);
    annotations.history = [...(annotations.history || []), { kind: "authorization", id: record.id, status, at: record.at }].slice(-80);
    saveAnnotations(this.state.auth.tenant, current.entityType, current.entityId, annotations);
    this.patchCase({ annotations, authorizationRequests: annotations.authRequests, draft: annotations.drafts });
    return record;
  },

  discardDraft() {
    const current = this.state.case;
    if (!current.id) return;
    const annotations = { ...(current.annotations || emptyAnnotations()) };
    annotations.drafts = [];
    saveAnnotations(this.state.auth.tenant, current.entityType, current.entityId, annotations);
    this.patchCase({ annotations, draft: [] });
  },

  async refreshCase() {
    const current = this.state.case;
    if (!current.id) return;
    return this.loadCase({
      entityType: current.entityType,
      entityId: current.entityId,
      workspaceId: current.workspaceId,
      lens: current.lens
    });
  },

  async loadAtlas() {
    if (!this.state.model) return;
    this.patch({ atlas: { ...this.state.atlas, loading: true, error: "" } });
    const releases = this.state.releases;
    const capabilitiesResult = await safe(get("/capabilities/map"));
    const capabilities = capabilitiesResult.ok ? capabilitiesResult.data : null;
    let diff = null;
    if (releases.length >= 2) {
      const base = releases[1] && releases[1].version;
      const next = releases[0] && releases[0].version;
      if (base && next && base !== next) {
        const result = await safe(get(`/model-diff?base=${encodeURIComponent(base)}&next=${encodeURIComponent(next)}`));
        if (result.ok) diff = result.data;
      }
    }
    this.patch({ atlas: { loading: false, error: "", diff, capabilities } });
  },

  async loadGovernance() {
    this.patch({ governance: { ...this.state.governance, loading: true, error: "" } });
    const [sessions, approvals, delegations, audit] = await Promise.all([
      safe(get("/eep/sessions")),
      safe(get("/approvals")),
      safe(get("/delegations")),
      safe(get("/audit?limit=80"))
    ]);
    this.patch({
      governance: {
        loading: false,
        error: "",
        sessions: sessions.ok ? toArray(sessions.data.sessions) : [],
        approvals: approvals.ok ? toArray(approvals.data.approvals) : [],
        delegations: delegations.ok ? toArray(delegations.data.delegations) : [],
        audit: audit.ok ? toArray(audit.data.entries) : []
      }
    });
  }
};

configureApi({
  auth: () => store.state.auth,
  unauthorized: () => store.onUnauthorized()
});

function emptyAnnotations() {
  return { claims: {}, decisions: [], authRequests: [], drafts: [], history: [] };
}

function storageKey(tenant, type, id) {
  return `eoi.workbench.case.${tenant}.${type}.${id}`;
}

function loadAnnotations(tenant, type, id) {
  try {
    const raw = localStorage.getItem(storageKey(tenant, type, id));
    if (!raw) return emptyAnnotations();
    const parsed = JSON.parse(raw);
    return {
      claims: parsed.claims || {},
      decisions: toArray(parsed.decisions),
      authRequests: toArray(parsed.authRequests),
      drafts: toArray(parsed.drafts),
      history: toArray(parsed.history)
    };
  } catch {
    return emptyAnnotations();
  }
}

function saveAnnotations(tenant, type, id, annotations) {
  try {
    localStorage.setItem(storageKey(tenant, type, id), JSON.stringify(annotations));
  } catch {
    // Storage is a local convenience, not the authority of record.
  }
}

function deriveClaims(data, annotations) {
  const entity = data.entity || {};
  const attributes = entity.attributes && typeof entity.attributes === "object" ? entity.attributes : {};
  const values = data.view && data.view.values && typeof data.view.values === "object" ? data.view.values : {};
  const fields = unique([...Object.keys(attributes), ...Object.keys(values)]);
  const claims = [];
  const loadedAt = data.loadedAt || new Date().toISOString();
  if (entity.state) {
    claims.push({
      id: "license.state",
      label: "Lifecycle state",
      value: entity.state,
      status: "explicit",
      source: "Runtime entity record",
      asOf: loadedAt,
      notProves: "That the transition into this state was authorized, or that the business outcome is verified."
    });
  }
  for (const field of fields.slice(0, 16)) {
    const value = field === "state" ? entity.state : (values[field] !== undefined ? values[field] : attributes[field]);
    if (value === undefined || value === null || value === "") continue;
    const isState = field === "state";
    claims.push({
      id: `attribute.${field}`,
      label: field,
      value,
      status: isState ? "explicit" : "observed",
      source: isState ? "Runtime entity record" : "Workspace projection",
      asOf: loadedAt,
      notProves: isState
        ? "That the current state is sufficient for the next command."
        : "That this value is complete, current, or causally responsible for an outcome."
    });
  }
  claims.push({
    id: "model.binding",
    label: "Model binding",
    value: `${data.entityType} @ ${store.state.model ? store.state.model.version : "—"}`,
    status: "standard",
    source: `Release ${store.state.model ? store.state.model.id : "—"}`,
    asOf: loadedAt,
    notProves: "That the active release is the only possible interpretation, or that the object conforms to every rule."
  });
  const outcome = caseOutcome(data);
  if (outcome) {
    claims.push({
      id: "outcome.variance",
      label: "Outcome variance",
      value: `${outcome.metric || "metric"}: ${outcome.actual ?? "—"} / ${outcome.target ?? "—"}`,
      status: "inferred",
      source: "Operating outcome evaluation",
      asOf: outcome.evaluated_at || loadedAt,
      notProves: "That this object caused the variance. Attribution requires a separate evidence chain."
    });
  }
  return claims.map((claim) => {
    const annotation = annotations && annotations.claims ? annotations.claims[claim.id] : null;
    if (!annotation) return claim;
    return { ...claim, status: annotation.status, note: annotation.note || "", annotation };
  });
}

function deriveEvidence(data) {
  const evidence = [];
  const loadedAt = data.loadedAt || new Date().toISOString();
  if (data.entity) {
    evidence.push({
      id: "entity.record",
      kind: "record",
      title: `${data.entityType} · ${data.entityId}`,
      detail: `State ${data.entity.state || "—"} · model ${data.entity.model_version || store.state.model?.version || "—"}`,
      asOf: loadedAt,
      source: "Runtime entity API",
      completeness: "Record fields returned by the server",
      chain: [data.entityType, data.entityId],
      supports: "The object exists and has the returned attributes.",
      notProves: "That the record is complete, that it caused an outcome, or that an action is authorized."
    });
  }
  if (data.view) {
    evidence.push({
      id: "workspace.projection",
      kind: "projection",
      title: `Workspace projection · ${data.workspaceId}`,
      detail: `${toArray(data.view.fields).length} fields · role ${data.view.role || "—"}`,
      asOf: loadedAt,
      source: "Model workspace API",
      completeness: "Fields allowed by the workspace contract",
      chain: [store.state.model?.version || "model", data.workspaceId, data.entityId],
      supports: "The current role can see these fields in this projection.",
      notProves: "That omitted fields are absent from the enterprise, or that the projection is the full object."
    });
  }
  if (store.state.release) {
    evidence.push({
      id: "model.release",
      kind: "release",
      title: `Release ${store.state.release.version}`,
      detail: `digest ${short(store.state.release.digest, 18)} · ${store.state.release.status || "—"}`,
      asOf: store.state.release.created_at || loadedAt,
      source: "Compiled model release",
      completeness: "Immutable package metadata",
      chain: ["package", store.state.release.version, store.state.release.digest],
      supports: "This is the model version that bounds the current projection.",
      notProves: "That the model is correct, or that the release was activated for every consumer."
    });
  }
  for (const session of toArray(data.sessions).slice(0, 4)) {
    evidence.push({
      id: `session.${session.id}`,
      kind: "session",
      title: `EEP ${session.command || session.capability || session.id}`,
      detail: `${session.status || "—"} · ${session.execution_status || ""} ${session.verification_status ? `· ${session.verification_status}` : ""}`,
      asOf: session.updated_at || session.created_at || loadedAt,
      source: "Execution protocol session",
      completeness: `${toArray(session.events).length} events · ${toArray(session.evidence).length} evidence items`,
      chain: ["session", session.id, session.grant_id || "no grant"],
      supports: "A request, execution or result was recorded under this session.",
      notProves: "That the business outcome occurred, or that the session was sufficient for the claimed result."
    });
  }
  for (const entry of toArray(data.audit).slice(0, 4)) {
    evidence.push({
      id: `audit.${entry.seq}`,
      kind: "audit",
      title: `Audit · ${entry.action || "event"}`,
      detail: `${entry.subject || "—"} · ${entry.result || "—"}`,
      asOf: entry.at || loadedAt,
      source: "Audit chain",
      completeness: `hash ${short(entry.hash, 12)}`,
      chain: [String(entry.seq), short(entry.prev_hash, 10), short(entry.hash, 10)],
      supports: "An audited action was recorded.",
      notProves: "That the recorded action produced the intended business outcome."
    });
  }
  if (data.lineage && toArray(data.lineage.nodes).length) {
    evidence.push({
      id: "data.lineage",
      kind: "lineage",
      title: "Data lineage",
      detail: `${toArray(data.lineage.nodes).length} nodes · ${toArray(data.lineage.edges).length} edges`,
      asOf: loadedAt,
      source: "Data catalog lineage",
      completeness: "Declared contract, connector and sync edges",
      chain: ["contract", "connector", "sync"],
      supports: "A declared path exists from a data contract to a connector or sync.",
      notProves: "That the data is complete, current, or semantically correct for this object."
    });
  }
  return evidence;
}

function deriveRelations(data, claims, evidence) {
  const nodes = [];
  const edges = [];
  const center = `entity:${data.entityType}:${data.entityId}`;
  nodes.push({ id: center, kind: "entity", label: data.entityId, sub: data.entityType, core: true });
  const capabilities = new Set();
  for (const command of toArray(data.commands).slice(0, 7)) {
    const id = `command:${command.name}`;
    nodes.push({ id, kind: "command", label: command.name, sub: command.capability || "command" });
    edges.push({ from: center, to: id, kind: "command" });
    if (command.capability) capabilities.add(command.capability);
  }
  const tasks = toArray(data.operating && data.operating.tasks).filter((task) => {
    const input = task.input || {};
    return input.entity_id === data.entityId || input.entity === data.entityId || input.entity_type === data.entityType;
  });
  for (const task of tasks.slice(0, 5)) {
    const id = `task:${task.id}`;
    nodes.push({ id, kind: "task", label: task.id, sub: task.status || "task" });
    edges.push({ from: center, to: id, kind: "work" });
  }
  for (const session of toArray(data.sessions).slice(0, 5)) {
    const id = `session:${session.id}`;
    nodes.push({ id, kind: "session", label: short(session.id, 8), sub: session.status || "session" });
    edges.push({ from: center, to: id, kind: "work" });
  }
  const goals = toArray(data.operating && data.operating.goals).filter((goal) => capabilities.has(goal.capability));
  for (const goal of goals.slice(0, 4)) {
    const id = `goal:${goal.id}`;
    nodes.push({ id, kind: "goal", label: goal.id, sub: goal.status || "goal" });
    edges.push({ from: center, to: id, kind: "work" });
  }
  for (const score of toArray(data.capabilities && data.capabilities.scores).filter((score) => capabilities.has(score.capability)).slice(0, 5)) {
    const id = `capability:${score.capability}`;
    nodes.push({ id, kind: "capability", label: score.capability, sub: `coverage ${score.coverage || 0}%` });
    edges.push({ from: center, to: id, kind: "command" });
  }
  for (const item of evidence.slice(0, 4)) {
    const id = `evidence:${item.id}`;
    nodes.push({ id, kind: "evidence", label: item.kind, sub: short(item.id, 10) });
    edges.push({ from: center, to: id, kind: "evidence" });
  }
  return { nodes: dedupeNodes(nodes), edges };
}

function dedupeNodes(nodes) {
  const seen = new Set();
  return nodes.filter((node) => {
    if (seen.has(node.id)) return false;
    seen.add(node.id);
    return true;
  });
}

function caseOutcome(data) {
  const outcomes = data.operating && data.operating.outcomes;
  if (!outcomes) return null;
  const values = Object.values(outcomes);
  return values.length ? values[0] : null;
}
