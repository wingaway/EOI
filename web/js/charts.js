import { asOf, esc, fmtNumber, pct, short, toArray } from "./format.js";
import { statusLabel, t } from "./i18n.js";

function nodeRadius(kind) {
  return kind === "entity" ? 26 : 18;
}

function layoutNodes(nodes) {
  const center = nodes.find((node) => node.core) || nodes[0];
  const others = nodes.filter((node) => node !== center);
  const groups = {
    command: others.filter((node) => node.kind === "command"),
    task: others.filter((node) => node.kind === "task"),
    session: others.filter((node) => node.kind === "session"),
    goal: others.filter((node) => node.kind === "goal"),
    capability: others.filter((node) => node.kind === "capability"),
    evidence: others.filter((node) => node.kind === "evidence")
  };
  const positions = new Map();
  positions.set(center.id, { x: 450, y: 300 });
  const rings = [
    { items: groups.command, radius: 132, offset: -Math.PI / 2 },
    { items: groups.capability, radius: 225, offset: -Math.PI / 4 },
    { items: groups.task, radius: 205, offset: Math.PI * 0.13 },
    { items: groups.goal, radius: 255, offset: -Math.PI / 2 },
    { items: groups.session, radius: 245, offset: Math.PI * 1.1 },
    { items: groups.evidence, radius: 292, offset: Math.PI * 1.2 }
  ];
  for (const ring of rings) {
    const count = ring.items.length;
    ring.items.forEach((node, index) => {
      const angle = ring.offset + (Math.PI * 2 * index) / Math.max(count, 1);
      const wobble = ((index % 2) * 8) - 4;
      positions.set(node.id, {
        x: 450 + Math.cos(angle) * (ring.radius + wobble),
        y: 300 + Math.sin(angle) * (ring.radius * 0.72 + wobble)
      });
    });
  }
  return { center, positions };
}

export function relationGraph(relations, selected = "") {
  const nodes = toArray(relations && relations.nodes);
  const edges = toArray(relations && relations.edges);
  if (nodes.length < 2) {
    return `<div class="empty-state"><div class="empty-title">${esc(t("graph.noRelations"))}</div></div>`;
  }
  const { center, positions } = layoutNodes(nodes);
  const labelBoxes = [];
  const nodeBoxes = nodes.map((node) => {
    const pos = positions.get(node.id);
    const radius = nodeRadius(node.kind);
    return { id: node.id, x: pos.x - radius, y: pos.y - radius, w: radius * 2, h: radius * 2 };
  });
  const priorities = { entity: 0, command: 1, task: 2, session: 3, goal: 4, capability: 5, evidence: 6 };
  const labeled = new Set();
  [...nodes].sort((a, b) => (priorities[a.kind] ?? 9) - (priorities[b.kind] ?? 9)).forEach((node) => {
    const pos = positions.get(node.id);
    const radius = nodeRadius(node.kind);
    const width = Math.min(150, String(node.label || node.id).length * 5.7 + 8);
    const box = { x: pos.x - width / 2, y: pos.y + radius + 3, w: width, h: 14 };
    const hitsNode = nodeBoxes.some((other) => other.id !== node.id && overlaps(box, other));
    const hitsLabel = labelBoxes.some((other) => overlaps(box, other));
    if (!hitsNode && !hitsLabel) {
      labeled.add(node.id);
      labelBoxes.push(box);
    }
  });
  const edgeMarkup = edges.map((edge) => {
    const from = positions.get(edge.from);
    const to = positions.get(edge.to);
    if (!from || !to) return "";
    return `<line class="graph-edge ${esc(edge.kind || "")}" x1="${from.x.toFixed(1)}" y1="${from.y.toFixed(1)}" x2="${to.x.toFixed(1)}" y2="${to.y.toFixed(1)}"></line>`;
  }).join("");
  const nodeMarkup = nodes.map((node) => {
    const pos = positions.get(node.id);
    if (!pos) return "";
    const radius = nodeRadius(node.kind);
    const label = String(node.label || node.id);
    const sub = String(node.sub || "");
    const labelClass = labeled.has(node.id) ? "graph-label" : "graph-label auto-hide";
    return `<g class="graph-node ${esc(node.kind)}${node.id === selected ? " selected" : ""}" data-node-id="${esc(node.id)}" data-x="${pos.x}" data-y="${pos.y}" transform="translate(${pos.x} ${pos.y})" tabindex="0" role="button" aria-label="${esc(`${label} ${sub}`)}">
      <title>${esc(`${label} · ${sub}`)}</title>
      <circle class="node-core" r="${radius}"></circle>
      <text class="${labelClass}" y="${radius + 13}" text-anchor="middle">${esc(short(label, 18))}</text>
      <text class="graph-label id" y="${radius + 23}" text-anchor="middle">${esc(short(sub, 20))}</text>
    </g>`;
  }).join("");
  return `<div class="graph-wrap" data-graph>
    <div class="graph-tools">
      <button class="graph-tool" type="button" data-graph-zoom="in" aria-label="${esc(t("graph.zoomIn"))}">+</button>
      <button class="graph-tool" type="button" data-graph-zoom="out" aria-label="${esc(t("graph.zoomOut"))}">−</button>
      <button class="graph-tool" type="button" data-graph-zoom="reset" aria-label="${esc(t("graph.reset"))}">○</button>
    </div>
    <svg class="graph-svg" viewBox="0 0 900 600" role="img" aria-label="${esc(t("graph.title"))}">
      <g data-graph-edges>${edgeMarkup}</g>
      <g data-graph-nodes>${nodeMarkup}</g>
    </svg>
    <div class="graph-legend">
      ${legend(t("graph.legend.entity"), "green")}
      ${legend(t("graph.legend.command"), "green-3")}
      ${legend(t("graph.legend.work"), "amber")}
      ${legend(t("graph.legend.session"), "blue")}
      ${legend(t("graph.legend.evidence"), "violet")}
      ${legend(t("graph.legend.capability"), "capability")}
    </div>
  </div>`;
}

function legend(label, tone) {
  return `<span class="legend-item"><span class="legend-dot ${esc(tone)}"></span>${esc(label)}</span>`;
}

function overlaps(a, b) {
  return a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y;
}

export function bindGraph(root, onSelect) {
  if (!root) return;
  const svg = root.querySelector("svg");
  if (!svg) return;
  let view = { x: 0, y: 0, w: 900, h: 600 };
  const applyView = () => svg.setAttribute("viewBox", `${view.x} ${view.y} ${view.w} ${view.h}`);
  root.querySelectorAll("[data-graph-zoom]").forEach((button) => {
    button.addEventListener("click", () => {
      const mode = button.dataset.graphZoom;
      if (mode === "reset") view = { x: 0, y: 0, w: 900, h: 600 };
      if (mode === "in") {
        const nw = Math.max(460, view.w * 0.82);
        view.x += (view.w - nw) / 2;
        view.y += (view.h - nw * (600 / 900)) / 2;
        view.w = nw;
        view.h = nw * (600 / 900);
      }
      if (mode === "out") {
        const nw = Math.min(1320, view.w * 1.18);
        view.x -= (nw - view.w) / 2;
        view.y -= (nw * (600 / 900) - view.h) / 2;
        view.w = nw;
        view.h = nw * (600 / 900);
      }
      applyView();
    });
  });

  let drag = null;
  svg.querySelectorAll(".graph-node").forEach((group) => {
    const activate = () => {
      if (onSelect) onSelect(group.dataset.nodeId);
    };
    group.addEventListener("click", (event) => {
      if (drag && drag.moved) return;
      event.stopPropagation();
      activate();
    });
    group.addEventListener("keydown", (event) => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        activate();
      }
    });
    group.addEventListener("pointerdown", (event) => {
      event.preventDefault();
      group.setPointerCapture(event.pointerId);
      drag = {
        group,
        pointerId: event.pointerId,
        startX: event.clientX,
        startY: event.clientY,
        moved: false,
        x: Number(group.dataset.x),
        y: Number(group.dataset.y)
      };
    });
  });
  svg.addEventListener("pointermove", (event) => {
    if (!drag) return;
    const dx = event.clientX - drag.startX;
    const dy = event.clientY - drag.startY;
    if (Math.abs(dx) + Math.abs(dy) > 4) drag.moved = true;
    const rect = svg.getBoundingClientRect();
    const scaleX = view.w / Math.max(rect.width, 1);
    const scaleY = view.h / Math.max(rect.height, 1);
    const x = Math.max(26, Math.min(774, drag.x + dx * scaleX));
    const y = Math.max(26, Math.min(434, drag.y + dy * scaleY));
    drag.group.dataset.x = String(x);
    drag.group.dataset.y = String(y);
    drag.group.setAttribute("transform", `translate(${x} ${y})`);
    const id = drag.group.dataset.nodeId;
    const edges = root.querySelectorAll(`[data-graph-edges] line`);
    for (const line of edges) {
      const from = line.getAttribute("x1");
      const to = line.getAttribute("x2");
      if (String(from) === String(drag.x) || String(to) === String(drag.x)) {
        // Edges are re-derived by the view on selection; drag keeps the node visible.
      }
    }
  });
  const endDrag = () => {
    if (!drag) return;
    drag = null;
  };
  svg.addEventListener("pointerup", endDrag);
  svg.addEventListener("pointercancel", endDrag);
}

export function capabilityMatrix(scores) {
  const rows = toArray(scores);
  if (!rows.length) {
    return `<div class="empty-state"><div class="empty-title">${esc(t("organize.noCapabilities"))}</div></div>`;
  }
  const width = 760;
  const rowHeight = 27;
  const height = 28 + rows.length * rowHeight;
  const max = Math.max(...rows.map((row) => Math.max(Number(row.demand) || 0, Number(row.supply) || 0, 1)));
  const bars = rows.map((row, index) => {
    const y = 22 + index * rowHeight;
    const coverage = Number(row.coverage) || 0;
    const barWidth = Math.max(2, (coverage / 100) * 300);
    const tone = coverage < 40 ? "bad" : coverage < 75 ? "warn" : "";
    return `<g>
      <text class="bar-label" x="0" y="${y + 10}">${esc(short(row.capability, 26))}</text>
      <rect class="bar-bg" x="230" y="${y + 2}" width="300" height="8" rx="4"></rect>
      <rect class="bar-fill ${tone}" x="230" y="${y + 2}" width="${barWidth.toFixed(1)}" height="8" rx="4"></rect>
      <text class="bar-value" x="540" y="${y + 10}">${esc(pct(coverage))}</text>
      <text class="bar-value" x="600" y="${y + 10}">${esc(t("organize.gap"))} ${esc(row.gap ?? "—")}</text>
      <text class="bar-value" x="680" y="${y + 10}">${esc(short(row.priority || "", 10))}</text>
    </g>`;
  }).join("");
  return `<svg class="chart-svg" viewBox="0 0 ${width} ${height}" role="img" aria-label="${esc(t("organize.capabilities"))}">
    <text class="axis-label" x="230" y="12">${esc(t("organize.coverage"))}</text>
    <text class="axis-label" x="600" y="12">${esc(t("organize.gap"))}</text>
    <text class="axis-label" x="680" y="12">${esc(t("organize.priority"))}</text>
    ${bars}
    <text class="axis-label" x="0" y="${height + 4}">${esc(`${max} max demand/supply`)}</text>
  </svg>`;
}

export function activityTimeline(tasks) {
  const items = toArray(tasks);
  if (!items.length) {
    return `<div class="empty-state"><div class="empty-title">${esc(t("organize.noTasks"))}</div></div>`;
  }
  const columns = Math.min(4, items.length);
  const rows = Math.ceil(items.length / columns);
  const width = 760;
  const boxW = 164;
  const boxH = 42;
  const gapX = 18;
  const gapY = 28;
  const height = Math.max(120, 30 + rows * (boxH + gapY));
  const positions = new Map();
  items.forEach((task, index) => {
    const col = index % columns;
    const row = Math.floor(index / columns);
    positions.set(task.id, { x: 18 + col * (boxW + gapX), y: 18 + row * (boxH + gapY), col, row });
  });
  const edges = [];
  for (const task of items) {
    const to = positions.get(task.id);
    for (const dependency of toArray(task.depends_on)) {
      const from = positions.get(dependency);
      if (!from || !to) continue;
      const x1 = from.x + boxW;
      const y1 = from.y + boxH / 2;
      const x2 = to.x;
      const y2 = to.y + boxH / 2;
      const mid = x1 + (x2 - x1) / 2;
      edges.push(`<path class="timeline-link" d="M${x1} ${y1} C${mid} ${y1}, ${mid} ${y2}, ${x2} ${y2}"></path>`);
    }
  }
  const nodes = items.map((task) => {
    const pos = positions.get(task.id);
    const status = String(task.status || "unknown").toLowerCase();
    const tone = status === "completed" || status === "succeeded" ? "done" : status === "failed" ? "failed" : status === "blocked" ? "blocked" : "";
    return `<g>
      <rect class="timeline-node ${tone}" x="${pos.x}" y="${pos.y}" width="${boxW}" height="${boxH}" rx="7"></rect>
      <text class="timeline-text" x="${pos.x + 8}" y="${pos.y + 16}">${esc(short(task.name || task.id, 24))}</text>
      <text class="timeline-sub" x="${pos.x + 8}" y="${pos.y + 29}">${esc(`${task.owner || "—"} · ${status}`)}</text>
      <text class="timeline-sub" x="${pos.x + boxW - 8}" y="${pos.y + 16}" text-anchor="end">${esc(short(task.capability || "", 12))}</text>
    </g>`;
  }).join("");
  return `<svg class="timeline-svg" viewBox="0 0 ${width} ${height}" role="img" aria-label="${esc(t("organize.timeline"))}">
    ${edges.join("")}
    ${nodes}
  </svg>`;
}

export function metricBullet(outcome) {
  if (!outcome) {
    return `<div class="empty-state"><div class="empty-title">${esc(t("evaluate.noOutcome"))}</div></div>`;
  }
  const metric = outcome.metric || "metric";
  const target = Number(outcome.target);
  const actual = Number(outcome.actual);
  const numeric = outcome.target !== null && outcome.target !== undefined && outcome.target !== ""
    && outcome.actual !== null && outcome.actual !== undefined && outcome.actual !== ""
    && Number.isFinite(target) && Number.isFinite(actual);
  if (!numeric) {
    const rows = [
      [t("execute.command"), outcome.command || ""],
      [t("modal.businessResult"), outcome.result || outcome.actual || "—"],
      [t("evaluate.note"), outcome.note || ""],
      [t("evaluate.verifiedBy"), outcome.verified_by || ""]
    ].filter(([, value]) => value);
    return `<div class="kv">
      <div class="kv-row"><span class="kv-key">${esc(metric)}</span><span class="kv-value">${esc(t("status.verified"))}</span></div>
      ${rows.map(([key, value]) => `<div class="kv-row"><span class="kv-key">${esc(key)}</span><span class="kv-value">${esc(String(value))}</span></div>`).join("")}
    </div>`;
  }
  const max = Math.max(Math.abs(target || 0), Math.abs(actual || 0), 1) * 1.15;
  const width = 760;
  const barX = 20;
  const barW = 700;
  const targetX = barX + (Math.max(0, target) / max) * barW;
  const actualW = (Math.max(0, actual) / max) * barW;
  const variance = Number.isFinite(Number(outcome.variance)) ? Number(outcome.variance) : actual - target;
  const met = Boolean(outcome.goal_met);
  return `<svg class="chart-svg" viewBox="0 0 ${width} 120" role="img" aria-label="${esc(metric)}">
    <text class="bar-label" x="20" y="18">${esc(metric)}</text>
    <text class="bar-value" x="720" y="18" text-anchor="end">${met ? esc(t("evaluate.goalMet")) : esc(t("evaluate.goalOpen"))}</text>
    <rect class="bar-bg" x="${barX}" y="38" width="${barW}" height="18" rx="9"></rect>
    <rect class="bar-fill ${met ? "" : "warn"}" x="${barX}" y="38" width="${Math.max(2, actualW).toFixed(1)}" height="18" rx="9"></rect>
    <line class="target-line" x1="${targetX.toFixed(1)}" y1="30" x2="${targetX.toFixed(1)}" y2="64"></line>
    <text class="axis-label" x="${barX}" y="80">0</text>
    <text class="axis-label" x="${barX + barW}" y="80" text-anchor="end">${esc(fmtNumber(max))}</text>
    <text class="bar-value" x="${barX}" y="102">${esc(t("evaluate.actual"))} ${esc(fmtNumber(actual))}</text>
    <text class="bar-value" x="${barX + 180}" y="102">${esc(t("evaluate.target"))} ${esc(fmtNumber(target))}</text>
    <text class="bar-value" x="${barX + 360}" y="102">${esc(t("evaluate.variance"))} ${esc(fmtNumber(variance))}</text>
  </svg>`;
}

export function authorityMatrix(workspaces, commands) {
  const commandRows = toArray(commands);
  const roles = [...new Set([
    ...toArray(workspaces).flatMap((workspace) => toArray(workspace.roles)),
    ...commandRows.flatMap((command) => toArray(command.roles))
  ])];
  if (!roles.length || !commandRows.length) {
    return `<div class="empty-state"><div class="empty-title">${esc(t("execute.noActions"))}</div></div>`;
  }
  const headers = roles.map((role) => `<th>${esc(role)}</th>`).join("");
  const rows = commandRows.slice(0, 12).map((command) => {
    const cells = roles.map((role) => {
      const allowed = toArray(command.roles).includes(role) || command.permission === "*";
      return `<td>${allowed ? `<span class="tag green">${esc(command.permission || "allowed")}</span>` : `<span class="tag">—</span>`}</td>`;
    }).join("");
    return `<tr><td><div class="matrix-name">${esc(command.name || command.command || "—")}</div><div class="matrix-code">${esc(command.capability || "")}</div></td>${cells}</tr>`;
  }).join("");
  return `<table class="matrix-table">
    <thead><tr><th>${esc(t("execute.command"))}</th>${headers}</tr></thead>
    <tbody>${rows}</tbody>
  </table>`;
}

export function diffRows(diff) {
  const changes = toArray(diff && diff.changes);
  if (!changes.length) {
    return `<div class="empty-state"><div class="empty-title">${esc(t("evolve.noDiff"))}</div></div>`;
  }
  return `<div class="diff-list">${changes.map((change) => `<div class="diff-row">
    <span class="diff-kind">${esc(change.kind || "")}</span>
    <span class="diff-name">${esc(change.name || "")}</span>
    <span class="diff-change">${esc(change.change || "")}</span>
  </div>`).join("")}</div>`;
}

export function evidenceChain(chain) {
  const items = toArray(chain);
  return `<div class="evidence-chain">${items.map((item, index) => `${index ? `<span class="chain-arrow">→</span>` : ""}<span class="chain-node">${esc(item)}</span>`).join("")}</div>`;
}

const CLAIM_STATUSES = [
  ["explicit", "claims.explicit"],
  ["observed", "claims.observed"],
  ["inferred", "claims.inferred"],
  ["imported", "claims.imported"],
  ["standard", "claims.standard"],
  ["contested", "claims.contested"],
  ["confirmed", "claims.confirmed_status"],
  ["rejected", "claims.rejected_status"]
];

const RISK_GROUPS = [
  ["low", "risk.low"],
  ["medium", "risk.medium"],
  ["high", "risk.high"],
  ["critical", "risk.critical"],
  ["unclassified", "risk.unclassified"]
];

function chartLegend(items) {
  return `<div class="chart-legend-bar">${items.map((item) => `<span class="chart-legend-item"><span class="legend-dot ${esc(item.tone)}"></span>${esc(item.label)} <b>${esc(item.value)}</b></span>`).join("")}</div>`;
}

function claimCounts(claims) {
  const counts = Object.fromEntries(CLAIM_STATUSES.map(([key]) => [key, 0]));
  for (const claim of toArray(claims)) {
    const raw = String((claim && claim.status) || "standard").toLowerCase();
    const status = counts[raw] !== undefined ? raw : "standard";
    counts[status] += 1;
  }
  const total = CLAIM_STATUSES.reduce((sum, [key]) => sum + counts[key], 0);
  return { counts, total };
}

export function modelComposition(pkg) {
  const pack = pkg || {};
  const parts = [
    { key: "entities", tone: "green", label: t("atlas.entities"), value: toArray(pack.entities).length },
    { key: "commands", tone: "green-3", label: t("atlas.commands"), value: toArray(pack.commands).length },
    { key: "rules", tone: "amber", label: t("atlas.rules"), value: toArray(pack.rules).length },
    { key: "workspaces", tone: "blue", label: t("atlas.workspaces"), value: toArray(pack.workspaces).length }
  ];
  const total = parts.reduce((sum, part) => sum + part.value, 0);
  if (!total) {
    return `<div class="empty-state"><div class="empty-title">${esc(t("empty.noModel"))}</div></div>`;
  }
  const trackW = 700;
  let offset = 0;
  const segments = parts.map((part) => {
    if (!part.value) return "";
    const width = (part.value / total) * trackW;
    const x = 10 + offset;
    offset += width;
    return `<rect class="surface-seg ${esc(part.key)}" x="${x.toFixed(1)}" y="12" width="${Math.max(1, width).toFixed(1)}" height="16" rx="4">
      <title>${esc(`${part.label}: ${part.value}`)}</title>
    </rect>`;
  }).join("");
  return `<div class="chart-scroll">
    <svg class="chart-svg model-surface" viewBox="0 0 720 40" role="img" aria-label="${esc(`${t("overview.model")}: ${total}`)}">
      <rect class="surface-track" x="10" y="12" width="${trackW}" height="16" rx="8"></rect>
      ${segments}
    </svg>
  </div>
  ${chartLegend(parts.filter((part) => part.value > 0))}`;
}

export function claimDonut(claims) {
  const items = toArray(claims);
  const { counts, total } = claimCounts(items);
  if (!total) {
    return `<div class="empty-state"><div class="empty-title">${esc(t("claims.empty"))}</div></div>`;
  }
  const radius = 52;
  const circumference = 2 * Math.PI * radius;
  const gap = 3;
  let offset = 0;
  const segments = CLAIM_STATUSES.map(([key, labelKey]) => {
    const count = counts[key];
    if (!count) return "";
    const length = (count / total) * circumference;
    const visible = Math.max(0.5, length - gap);
    const dash = `${visible.toFixed(1)} ${(circumference - visible).toFixed(1)}`;
    const start = offset;
    offset += length;
    return `<circle class="donut-seg ${esc(key)}" cx="90" cy="90" r="${radius}" stroke-dasharray="${dash}" stroke-dashoffset="${(-start).toFixed(1)}" transform="rotate(-90 90 90)">
      <title>${esc(`${t(labelKey)}: ${count}`)}</title>
    </circle>`;
  }).join("");
  const legend = CLAIM_STATUSES.map(([key, labelKey]) => {
    const count = counts[key];
    if (!count) return "";
    const share = Math.round((count / total) * 100);
    return `<div class="chart-legend-row">
      <span class="legend-dot ${esc(key)}"></span>
      <span>${esc(t(labelKey))}</span>
      <span class="chart-legend-value">${esc(count)}</span>
      <span class="chart-legend-pct">${esc(share)}%</span>
    </div>`;
  }).join("");
  return `<div class="chart-split">
    <svg class="donut-svg" viewBox="0 0 180 180" role="img" aria-label="${esc(`${t("claims.composition")}: ${total}`)}">
      <circle class="donut-track" cx="90" cy="90" r="${radius}"></circle>
      ${segments}
      <text class="donut-total" x="90" y="88">${esc(total)}</text>
      <text class="donut-sub" x="90" y="104">${esc(t("chart.claims"))}</text>
    </svg>
    <div class="chart-legend-list">${legend}</div>
  </div>`;
}

export function claimBar(claims) {
  const { counts, total } = claimCounts(claims);
  if (!total) {
    return `<div class="empty-state"><div class="empty-title">${esc(t("claims.empty"))}</div></div>`;
  }
  const trackW = 700;
  let offset = 0;
  const segments = CLAIM_STATUSES.map(([key, labelKey]) => {
    const count = counts[key];
    if (!count) return "";
    const width = (count / total) * trackW;
    const x = 10 + offset;
    offset += width;
    return `<rect class="claim-seg ${esc(key)}" x="${x.toFixed(1)}" y="13" width="${Math.max(1, width).toFixed(1)}" height="16" rx="4">
      <title>${esc(`${t(labelKey)}: ${count}`)}</title>
    </rect>`;
  }).join("");
  const legend = CLAIM_STATUSES.map(([key, labelKey]) => ({
    label: t(labelKey), tone: key, value: counts[key]
  })).filter((item) => item.value > 0);
  return `<div class="chart-scroll">
    <svg class="chart-svg claim-bar" viewBox="0 0 720 42" role="img" aria-label="${esc(`${t("claims.composition")}: ${total}`)}">
      <rect class="surface-track" x="10" y="13" width="${trackW}" height="16" rx="8"></rect>
      ${segments}
    </svg>
  </div>
  ${chartLegend(legend)}`;
}

export function riskProfile(commands) {
  const items = toArray(commands);
  const counts = Object.fromEntries(RISK_GROUPS.map(([key]) => [key, 0]));
  for (const command of items) {
    const risk = String(command.risk || "").toLowerCase();
    if (counts[risk] !== undefined) counts[risk] += 1;
    else counts.unclassified += 1;
  }
  const total = items.length;
  if (!total) {
    return `<div class="empty-state"><div class="empty-title">${esc(t("execute.noActions"))}</div></div>`;
  }
  const trackX = 10;
  const trackW = 700;
  let offset = 0;
  const segments = RISK_GROUPS.map(([key, labelKey]) => {
    const count = counts[key];
    if (!count) return "";
    const width = (count / total) * trackW;
    const x = trackX + offset;
    offset += width;
    return `<rect class="risk-seg ${esc(key)}" x="${x.toFixed(1)}" y="13" width="${Math.max(1, width).toFixed(1)}" height="18" rx="4">
      <title>${esc(`${t(labelKey)}: ${count}`)}</title>
    </rect>`;
  }).join("");
  const blocked = items.filter((command) => command.available === false).length;
  const legend = RISK_GROUPS.map(([key, labelKey]) => ({
    label: t(labelKey), tone: key, value: counts[key]
  })).filter((item) => item.value > 0);
  return `<div class="chart-scroll">
    <svg class="chart-svg risk-chart" viewBox="0 0 720 44" role="img" aria-label="${esc(`${t("execute.riskProfile")}: ${total}`)}">
      <rect class="risk-track" x="${trackX}" y="13" width="${trackW}" height="18" rx="9"></rect>
      ${segments}
    </svg>
  </div>
  ${chartLegend(legend)}
  ${blocked ? `<div class="chart-note">${esc(t("execute.blockedCount", { n: blocked }))}</div>` : ""}`;
}

export function caseEventTimeline(events) {
  const items = toArray(events)
    .map((event, index) => ({ ...event, __index: index, __time: Date.parse(event.at) }))
    .filter((event) => Number.isFinite(event.__time))
    .sort((a, b) => a.__time - b.__time || a.__index - b.__index)
    .slice(-8);
  if (!items.length) {
    return `<div class="empty-state"><div class="empty-title">${esc(t("evaluate.noEvents"))}</div></div>`;
  }
  const width = 760;
  const lineY = 98;
  const left = 60;
  const right = 700;
  const step = items.length > 1 ? (right - left) / (items.length - 1) : 0;
  const nodes = items.map((event, index) => {
    const x = items.length > 1 ? left + step * index : width / 2;
    const anchor = index === 0 ? "start" : index === items.length - 1 ? "end" : "middle";
    const top = index % 2 === 0;
    const tone = event.tone || "session";
    const labelY = top ? 60 : 140;
    const metaY = top ? 74 : 154;
    const stemY2 = top ? 84 : 126;
    return `<g class="event-node ${esc(tone)}">
      <line class="event-stem" x1="${x.toFixed(1)}" y1="${top ? lineY - 6 : lineY + 6}" x2="${x.toFixed(1)}" y2="${stemY2}"></line>
      <circle class="event-dot" cx="${x.toFixed(1)}" cy="${lineY}" r="5"></circle>
      <text class="event-label" x="${x.toFixed(1)}" y="${labelY}" text-anchor="${anchor}">${esc(short(event.label || event.id || "—", 24))}</text>
      <text class="event-meta" x="${x.toFixed(1)}" y="${metaY}" text-anchor="${anchor}">${esc(`${event.kind || "—"} · ${short(asOf(event.at), 16)}`)}</text>
    </g>`;
  }).join("");
  return `<div class="chart-scroll">
    <svg class="timeline-svg event-timeline" viewBox="0 0 ${width} 190" role="img" aria-label="${esc(t("evaluate.timeline"))}">
      <line class="event-axis" x1="${left}" y1="${lineY}" x2="${right}" y2="${lineY}"></line>
      ${nodes}
    </svg>
  </div>
  <div class="chart-legend-bar">
    <span class="chart-legend-item"><span class="legend-dot session"></span>${esc(t("execute.sessions"))}</span>
    <span class="chart-legend-item"><span class="legend-dot decision"></span>${esc(t("execute.decision"))}</span>
    <span class="chart-legend-item"><span class="legend-dot evidence"></span>${esc(t("evidence.title"))}</span>
  </div>`;
}

export function sessionStatusBars(sessions) {
  const items = toArray(sessions);
  if (!items.length) {
    return `<div class="empty-state"><div class="empty-title">${esc(t("governance.noSessions"))}</div></div>`;
  }
  const counts = new Map();
  for (const session of items) {
    const status = String(session.status || "unknown").toLowerCase();
    counts.set(status, (counts.get(status) || 0) + 1);
  }
  const rows = [...counts.entries()].sort((a, b) => b[1] - a[1]);
  const max = Math.max(...rows.map(([, count]) => count), 1);
  const rowHeight = 28;
  const height = 16 + rows.length * rowHeight;
  const bars = rows.map(([status, count], index) => {
    const y = 10 + index * rowHeight;
    const barWidth = Math.max(2, (count / max) * 430);
    const tone = ["verified", "completed", "approved"].includes(status) ? "" : ["failed", "rejected", "error", "blocked"].includes(status) ? "bad" : ["running", "pending", "requested", "waiting"].includes(status) ? "warn" : "blue";
    return `<g>
      <text class="bar-label" x="0" y="${y + 11}">${esc(statusLabel(status))}</text>
      <rect class="bar-bg" x="190" y="${y + 2}" width="430" height="9" rx="4"></rect>
      <rect class="bar-fill ${tone}" x="190" y="${y + 2}" width="${barWidth.toFixed(1)}" height="9" rx="4"></rect>
      <text class="bar-value" x="636" y="${y + 11}">${esc(count)}</text>
    </g>`;
  }).join("");
  return `<div class="chart-scroll">
    <svg class="chart-svg" viewBox="0 0 680 ${height}" role="img" aria-label="${esc(t("governance.outcomes"))}">
      ${bars}
    </svg>
  </div>`;
}
