/* EOI web interaction prototype.
   This file is intentionally dependency-free: it demonstrates interaction semantics,
   not production integration. Every business fact shown here is illustrative. */

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

const state = {
  lang: "en",
  space: "understand",
  decision: null,
  authorization: null,
  assessment: null,
  definitionProposal: null,
  release: null,
  drawer: null,
  toastTimer: null,
};

const enterprise = {
  enName: "Northstar Industrial Services",
  zhName: "北辰工业服务",
  enDescriptor: "Industrial equipment, installation and long-term maintenance.",
  zhDescriptor: "工业设备、安装与长期维护服务。",
  modelVersion: "1.4.0",
};

const staticZh = {
  "Skip to content": "跳到主要内容",
  "Interaction spaces": "交互空间",
  "Workspace": "工作入口",
  "My workspace": "我的工作",
  "Tasks, decisions, authorizations": "任务、决定、授权",
  "Understand": "理解",
  "What is happening, and why": "发生了什么，为什么",
  "Define": "定义",
  "Give meaning and boundary": "赋予含义与边界",
  "Organize": "组织",
  "Turn purpose into activity": "把目的转化为活动",
  "Execute": "执行",
  "Act within authority": "在权威边界内行动",
  "Evaluate": "评价",
  "Judge outcome and evidence": "判断结果与证据",
  "Evolve": "演进",
  "Change the model deliberately": "审慎地改变模型",
  "Connected model": "已连接模型",
  "A human interface to enterprise intelligence.": "人与企业智能之间的界面。",
  "Enterprise context": "企业上下文",
  "Model 1.4.0 · proof-bound": "模型 1.4.0 · 证明绑定",
  "Unified intent interface": "统一意图界面",
  "Responsive mode": "响应模式",
  "What would you like to understand or shape?": "你想理解或塑造什么？",
  "Describe an intent": "描述一个意图",
  "Describe a question, a goal, a change, or something you need to decide…": "描述一个问题、目标、变更，或你需要决定的事情……",
  "Interpret intent": "解析意图",
  "Try": "试试",
  "Why is cash conversion slowing?": "为什么现金转换在变慢？",
  "Define supplier risk as a capability": "把供应商风险定义为能力",
  "Reorganize customer development": "重组客户开发",
  "Evaluate the maintenance plan": "评价维护计划",
  "Live projection": "实时投影",
  "Capabilities": "能力",
  "Active objectives": "活跃目标",
  "Pending decisions": "待处理决定",
  "Epistemic ledger": "认知账本",
  "Explicit": "明确",
  "Observed": "观察",
  "Inferred": "推断",
  "Imported": "导入",
  "Standard": "标准",
  "Explain": "解释",
  "Sources in this view": "本视图来源",
  "Open": "打开",
  "Boundary reminder": "边界提醒",
  "A proposal is not a decision. A decision is not an authorization. An execution is not a verified outcome.": "建议不是决定。决定不是授权。执行不是已验证结果。",
  "Read the boundary": "阅读边界",
  "Prototype context · illustrative data, not a business record": "原型上下文 · 示意数据，不是业务记录",
  "Interaction specification · deterministic renderer": "交互规范 · 确定性渲染器",
  "Evidence and boundaries": "证据与边界",
  "Evidence": "证据",
  "Governed interaction": "受治理交互",
  "Decision": "决定",
  "Close evidence": "关闭证据",
  "Close dialog": "关闭对话框",
};

function L(en, zh) {
  return state.lang === "zh" ? zh : en;
}

function esc(value) {
  return String(value).replace(/[&<>"']/g, (character) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  }[character]));
}

function applyStaticTranslations() {
  $$("[data-i18n]").forEach((element) => {
    const source = element.dataset.i18n;
    element.textContent = state.lang === "zh" ? (staticZh[source] || source) : source;
  });
  $$("[data-i18n-placeholder]").forEach((element) => {
    const source = element.dataset.i18nPlaceholder;
    element.setAttribute("placeholder", state.lang === "zh" ? (staticZh[source] || source) : source);
  });
}

const statusLabelsZh = {
  Explicit: "明确",
  Observed: "观察",
  Inferred: "推断",
  Imported: "导入",
  Standard: "标准",
  Running: "进行中",
  Blocked: "受阻",
  Awaiting: "等待",
  Done: "完成",
  Pending: "待处理",
  Granted: "已授权",
};

function badge(kind, en, zh) {
  const label = state.lang === "zh" ? (zh === en ? (statusLabelsZh[en] || zh) : zh) : en;
  return `<span class="badge badge-${String(kind).toLowerCase()}">${esc(label)}</span>`;
}

function statusPill(kind, en, zh) {
  const label = state.lang === "zh" ? (zh === en ? (statusLabelsZh[en] || zh) : zh) : en;
  return `<span class="status-pill status-${String(kind).toLowerCase()}">${esc(label)}</span>`;
}

function metric(labelEn, labelZh, value, deltaEn, deltaZh, bad, statusKind, statusEn, statusZh, source) {
  return `
    <article class="metric-card">
      <span class="metric-label">${esc(L(labelEn, labelZh))}</span>
      <strong class="metric-value">${esc(value)}</strong>
      <span class="metric-delta ${bad ? "is-bad" : "is-good"}">${esc(L(deltaEn, deltaZh))}</span>
      <div class="metric-foot">
        ${badge(statusKind, statusEn, statusZh)}
        <span>${esc(source)}</span>
      </div>
    </article>
  `;
}

function panel(titleEn, titleZh, subEn, subZh, body, action = "") {
  return `
    <section class="panel">
      <div class="panel-head">
        <div>
          <h3 class="panel-title">${esc(L(titleEn, titleZh))}</h3>
          ${subEn ? `<span class="panel-sub">${esc(L(subEn, subZh))}</span>` : ""}
        </div>
        ${action}
      </div>
      ${body}
    </section>
  `;
}

function chartSvg() {
  const cash = [48, 51, 55, 61, 68, 74];
  const billing = [12, 13, 13, 15, 17, 19];
  const months = ["Jun", "Jul", "Aug", "Sep", "Oct", "Nov"];
  const width = 720;
  const height = 258;
  const pad = { left: 38, right: 12, top: 18, bottom: 30 };
  const max = 80;
  const x = (index) => pad.left + index * (width - pad.left - pad.right) / (months.length - 1);
  const y = (value) => height - pad.bottom - value / max * (height - pad.top - pad.bottom);
  const points = (values) => values.map((value, index) => `${index === 0 ? "M" : "L"}${x(index).toFixed(1)},${y(value).toFixed(1)}`).join(" ");
  const cashPath = points(cash);
  const billingPath = points(billing);
  const cashArea = `${cashPath} L${x(cash.length - 1).toFixed(1)},${height - pad.bottom} L${x(0).toFixed(1)},${height - pad.bottom} Z`;
  const grid = [0, 20, 40, 60, 80].map((value) => `
    <line class="chart-grid" x1="${pad.left}" y1="${y(value)}" x2="${width - pad.right}" y2="${y(value)}"></line>
    <text class="chart-axis" x="4" y="${y(value) + 3}">${value}d</text>
  `).join("");
  const labels = months.map((month, index) => `
    <text class="chart-axis" x="${x(index)}" y="${height - 8}" text-anchor="middle">${month}</text>
  `).join("");
  const cashDots = cash.map((value, index) => `
    <circle class="chart-dot" cx="${x(index)}" cy="${y(value)}" r="3" stroke="#a64a3c"></circle>
  `).join("");
  return `
    <div class="chart-wrap">
      <svg class="chart-svg" viewBox="0 0 ${width} ${height}" role="img"
           aria-label="${esc(L("Cash conversion cycle has risen while billing lag has increased.", "现金转换周期上升，同时开票滞后增加。"))}">
        <title>${esc(L("Cash conversion vs. billing lag, June to November 2026", "现金转换与开票滞后，2026 年 6 月至 11 月"))}</title>
        <defs>
          <linearGradient id="cashFill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0" stop-color="#a64a3c" stop-opacity="0.14"></stop>
            <stop offset="1" stop-color="#a64a3c" stop-opacity="0"></stop>
          </linearGradient>
        </defs>
        ${grid}
        <path class="chart-area" d="${cashArea}"></path>
        <path class="chart-line chart-line-cash" d="${cashPath}"></path>
        <path class="chart-line chart-line-billing" d="${billingPath}"></path>
        ${cashDots}
        ${labels}
      </svg>
      <div class="chart-legend">
        <span class="legend-item"><i class="legend-line"></i>${esc(L("Cash conversion cycle", "现金转换周期"))}</span>
        <span class="legend-item"><i class="legend-line is-dashed"></i>${esc(L("Billing lag after delivery", "交付后的开票滞后"))}</span>
        <span class="legend-item">${esc(L("Observed · ledger + delivery events", "观察 · 总账 + 交付事件"))}</span>
      </div>
    </div>
  `;
}

function proposalPanel() {
  const decisionLabel = state.decision === "recorded"
    ? L("Decision recorded", "决定已记录")
    : L("Record decision", "记录决定");
  const authorizationLabel = state.authorization === "requested"
    ? L("Authorization requested", "已请求授权")
    : L("Request authorization", "请求授权");
  return `
    <section class="proposal">
      <div class="proposal-head">
        <span class="eyebrow">${esc(L("Proposal · not decided", "建议 · 尚未决定"))}</span>
        ${badge("inferred", "Inferred option", "推断选项")}
      </div>
      <h3 class="proposal-title">${esc(L("Re-sequence the billing gate, not the sales target.", "重排开票关口，而不是销售目标。"))}</h3>
      <p class="proposal-copy">${esc(L(
        "Make milestone evidence a completion condition and start billing review at field sign-off. The proposal is expected to remove waiting time without adding headcount. It has not been decided, authorized, or executed.",
        "把里程碑证据作为完成条件，并在现场签收时启动开票复核。该建议预计减少等待时间，且不增加人员。它尚未被决定、授权或执行。"
      ))}</p>
      <div class="proposal-grid">
        <div class="proposal-col">
          <span>${esc(L("Expected effect", "预期效果"))}</span>
          <strong>${esc(L("−11 days", "−11 天"))}</strong>
        </div>
        <div class="proposal-col">
          <span>${esc(L("Constraint", "约束"))}</span>
          <strong>${esc(L("No added headcount", "不增加人员"))}</strong>
        </div>
        <div class="proposal-col">
          <span>${esc(L("Accountable parties", "责任主体"))}</span>
          <strong>${esc(L("Operations + Finance", "运营 + 财务"))}</strong>
        </div>
      </div>
      <div class="proposal-actions">
        <button class="secondary-button" type="button" data-action="decision">${esc(decisionLabel)}</button>
        <button class="ghost-button" type="button" data-action="authorization">${esc(authorizationLabel)}</button>
        <button class="ghost-button" type="button" data-open-drawer="cash">${esc(L("Inspect evidence", "检查证据"))}</button>
      </div>
      <p class="note" style="margin-top:14px;color:rgba(248,243,232,.58)">${esc(L(
        "A decision selects a course. A separate authorization is required before anyone can execute it.",
        "决定选择方向；任何人执行之前，都需要单独的授权。"
      ))}</p>
    </section>
  `;
}

function renderUnderstand() {
  return `
    <div class="space-head">
      <div>
        <div class="space-kicker">
          <span class="space-index">01 · ${esc(L("UNDERSTAND", "理解"))}</span>
          ${badge("inferred", "Inferred explanation", "推断解释")}
        </div>
        <h2 class="space-title">${esc(L("Cash is being absorbed by delivery, not by demand.", "现金被交付吸收，而不是被需求拖累。"))}</h2>
        <p class="space-lede">${esc(L(
          "Revenue has held steady for three quarters. The deterioration sits between delivery completion and billing: field teams finish work, but milestone evidence reaches finance late. This explanation is inferred; the ledger and delivery events are observed.",
          "收入已连续三个季度保持稳定。恶化发生在交付完成与开票之间：现场团队完成了工作，但里程碑证据到达财务太晚。这一解释是推断；总账和交付事件是观察。"
        ))}</p>
      </div>
      <div class="space-meta">
        <span class="space-meta-label">${esc(L("Confidence", "置信度"))}</span>
        <span class="space-meta-value">0.78</span>
        <span class="small-muted">${esc(L("2 contracts excluded", "排除 2 份合同"))}</span>
      </div>
    </div>

    <div class="metric-grid">
      ${metric("Cash conversion cycle", "现金转换周期", "74d", "+18d vs. Q2", "较 Q2 +18 天", true, "observed", "Observed", "Observed", "ledger + delivery")}
      ${metric("Billing lag", "开票滞后", "19d", "+7d vs. Q2", "较 Q2 +7 天", true, "observed", "Observed", "Observed", "delivery.events.v2")}
      ${metric("On-time delivery", "准时交付", "94%", "+1pt vs. Q2", "较 Q2 +1 个百分点", false, "observed", "Observed", "Observed", "field.ops.v4")}
    </div>

    ${panel(
      "Why the gap widened", "为什么缺口扩大",
      "Observed signal with an inferred causal chain", "观察信号与推断因果链",
      `${chartSvg()}
       <p class="note" style="margin-top:12px">${esc(L(
         "The chart shows association, not proof of cause. The causal claim below is held as an inference with stated uncertainty.",
         "图表展示关联，不证明因果。下面的因果判断作为带不确定性的推断保留。"
       ))}</p>`,
      `<button class="text-button" type="button" data-open-drawer="chart">${esc(L("View data", "查看数据"))}</button>`
    )}

    ${panel(
      "What changed", "发生了什么变化",
      "Three claims, each with its own epistemic status", "三个陈述，各自具有认知状态",
      `<ol class="causal-list">
        <li class="causal-item">
          <span class="causal-index">01</span>
          <div>
            <p class="causal-title">${esc(L("Delivery closes before evidence is complete.", "交付关闭早于证据完整。"))}</p>
            <p class="causal-copy">${esc(L(
              "Field sign-off is recorded as complete while commissioning photos and customer acceptance arrive 4–9 days later.",
              "现场签收被记录为完成，而调试照片和客户验收在 4–9 天后才到达。"
            ))}</p>
          </div>
          <div class="causal-tags">${badge("observed", "Observed", "观察")}${badge("inferred", "Inferred link", "推断关联")}</div>
        </li>
        <li class="causal-item">
          <span class="causal-index">02</span>
          <div>
            <p class="causal-title">${esc(L("Billing waits for milestone acceptance.", "开票等待里程碑验收。"))}</p>
            <p class="causal-copy">${esc(L(
              "Finance cannot release the invoice until the evidence package is complete. The rule is deliberate; the waiting time is not.",
              "证据包完整之前，财务无法释放发票。规则是刻意的；等待时间不是。"
            ))}</p>
          </div>
          <div class="causal-tags">${badge("explicit", "Explicit rule", "明确规则")}</div>
        </li>
        <li class="causal-item">
          <span class="causal-index">03</span>
          <div>
            <p class="causal-title">${esc(L("Collections absorb the delay.", "回款吸收了延迟。"))}</p>
            <p class="causal-copy">${esc(L(
              "The cash cycle extends by roughly the same interval as billing lag, after adjusting for two enterprise contracts.",
              "调整两份企业合同后，现金周期延长的区间与开票滞后大致相同。"
            ))}</p>
          </div>
          <div class="causal-tags">${badge("inferred", "Inferred", "推断")}</div>
        </li>
      </ol>`
    )}

    ${proposalPanel()}
  `;
}

function renderDefine() {
  const definitionState = state.definitionProposal
    ? badge("inferred", "Proposal created · confirmation required", "建议已创建 · 仍需确认")
    : badge("observed", "Candidate only", "仅为候选");
  return `
    <div class="space-head">
      <div>
        <div class="space-kicker">
          <span class="space-index">02 · ${esc(L("DEFINE", "定义"))}</span>
          ${badge("explicit", "Enterprise definition", "企业定义")}
        </div>
        <h2 class="space-title">${esc(L("A shared definition is a commitment, not a field.", "共同定义是一种承诺，不是一个字段。"))}</h2>
        <p class="space-lede">${esc(L(
          "ServiceContract is explicitly defined by the enterprise. Beside it, EOI has inferred a candidate capability from delivery and supplier events. The system can propose meaning; only the enterprise can accept it.",
          "ServiceContract 由企业明确定义。在它旁边，EOI 根据交付和供应商事件推断出一个候选能力。系统可以提出含义；只有企业可以接受它。"
        ))}</p>
      </div>
      <div class="space-meta">
        <span class="space-meta-label">${esc(L("Model", "模型"))}</span>
        <span class="space-meta-value">1.4.0</span>
        <span class="small-muted">${esc(L("Published definition", "已发布定义"))}</span>
      </div>
    </div>

    <div class="definition-layout">
      <section class="concept-card">
        <div class="concept-top">
          <div>
            <h3 class="concept-name">ServiceContract</h3>
            <span class="concept-id">structural.service_contract</span>
          </div>
          ${badge("explicit", "Explicit", "明确")}
        </div>
        <p class="concept-desc">${esc(L(
          "A long-running agreement to maintain installed equipment, including service levels, response windows and milestone billing.",
          "长期维护已安装设备的协议，包括服务级别、响应窗口和里程碑开票。"
        ))}</p>
        <table class="attribute-table">
          <thead><tr><th>${esc(L("Attribute", "属性"))}</th><th>${esc(L("Semantic type", "语义类型"))}</th><th>${esc(L("State", "状态"))}</th></tr></thead>
          <tbody>
            <tr><td>customer</td><td>Reference · Customer</td><td>${badge("explicit", "Confirmed", "已确认")}</td></tr>
            <tr><td>service_level</td><td>Enum · ServiceLevel</td><td>${badge("explicit", "Confirmed", "已确认")}</td></tr>
            <tr><td>milestone_billing</td><td>Boolean · BillingRule</td><td>${badge("explicit", "Confirmed", "已确认")}</td></tr>
            <tr><td>renewal_risk</td><td>Rating · Risk</td><td>${badge("inferred", "Inferred", "推断")}</td></tr>
          </tbody>
        </table>
      </section>

      <div class="candidate-list">
        <div class="candidate">
          <div class="candidate-head">
            <div>
              <h4 class="candidate-title">${esc(L("Supplier risk management", "供应商风险管理"))}</h4>
              <span class="candidate-copy">${esc(L("Candidate capability", "候选能力"))}</span>
            </div>
            ${definitionState}
          </div>
          <p class="candidate-copy">${esc(L(
            "Inferred from 14 late deliveries, 3 quality events and a repeated manual escalation pattern across two maintenance regions.",
            "根据 14 次延迟交付、3 次质量事件，以及两个维护区域重复出现的人工升级模式推断。"
          ))}</p>
          <div class="candidate-foot">
            <span class="confidence">${esc(L("confidence 0.64 · 18 Nov 2026", "置信度 0.64 · 2026-11-18"))}</span>
            <button class="text-button" type="button" data-action="definition">${esc(L("Review", "审查"))}</button>
          </div>
        </div>
        <div class="candidate">
          <div class="candidate-head">
            <div>
              <h4 class="candidate-title">${esc(L("Field service readiness", "现场服务就绪度"))}</h4>
              <span class="candidate-copy">${esc(L("Candidate objective", "候选目标"))}</span>
            </div>
            ${badge("standard", "Standard", "标准")}
          </div>
          <p class="candidate-copy">${esc(L(
            "A general service-operations concept. It has not been adopted into this enterprise model.",
            "一个通用的服务运营概念。尚未被采纳到该企业模型中。"
          ))}</p>
          <div class="candidate-foot">
            <span class="confidence">${esc(L("basis: EOI service pattern", "依据：EOI 服务模式"))}</span>
            <button class="text-button" type="button" data-action="adopt-standard">${esc(L("Consider", "考虑"))}</button>
          </div>
        </div>
      </div>
    </div>

    <section class="callout" style="margin-top:18px">
      <span class="callout-mark">i</span>
      <p>${esc(L(
        "System understanding is not enterprise acceptance. A definition becomes explicit only after the accountable owner confirms it, with scope and version recorded.",
        "系统理解不等于企业接受。只有在责任主体确认，并记录范围和版本之后，定义才成为明确事实。"
      ))}</p>
    </section>

    ${panel(
      "Definition boundary", "定义边界",
      "What may be inferred, and what must be confirmed", "什么可以推断，什么必须确认",
      `<table class="attribute-table">
        <thead><tr><th>${esc(L("Question", "问题"))}</th><th>${esc(L("System may", "系统可以"))}</th><th>${esc(L("Enterprise must", "企业必须"))}</th></tr></thead>
        <tbody>
          <tr><td>${esc(L("Does this capability exist?", "这项能力存在吗？"))}</td><td>${esc(L("Propose from evidence", "根据证据提出"))}</td><td>${esc(L("Confirm scope and owner", "确认范围与责任人"))}</td></tr>
          <tr><td>${esc(L("What does it include?", "它包含什么？"))}</td><td>${esc(L("Suggest a definition", "建议定义"))}</td><td>${esc(L("Accept a version", "接受一个版本"))}</td></tr>
          <tr><td>${esc(L("Who is accountable?", "谁负责？"))}</td><td>${esc(L("Identify candidates", "识别候选"))}</td><td>${esc(L("Assign accountability", "分配责任"))}</td></tr>
        </tbody>
      </table>`
    )}
  `;
}

function renderOrganize() {
  const lanes = [
    {
      name: L("Plan", "计划"),
      items: [
        { title: L("Quarterly demand review", "季度需求评审"), meta: L("Ops · weekly", "运营 · 每周"), status: "running", label: L("Running", "进行中") },
        { title: L("Capacity envelope", "产能边界"), meta: L("Inferred constraint", "推断约束"), status: "awaiting", label: L("Draft", "草稿") },
      ],
    },
    {
      name: L("Mobilize", "动员"),
      items: [
        { title: L("Site readiness check", "现场就绪检查"), meta: L("Field Ops · gate", "现场运营 · 关口"), status: "running", label: L("Running", "进行中") },
        { title: L("Parts reservation", "备件预留"), meta: L("Procurement", "采购"), status: "blocked", label: L("Blocked", "受阻") },
      ],
    },
    {
      name: L("Deliver", "交付"),
      items: [
        { title: L("Bearing replacement", "轴承更换"), meta: L("MO-2026-1187", "MO-2026-1187"), status: "running", label: L("Running", "进行中") },
        { title: L("Customer acceptance", "客户验收"), meta: L("Evidence required", "需要证据"), status: "awaiting", label: L("Awaiting", "等待") },
      ],
    },
    {
      name: L("Bill", "开票"),
      items: [
        { title: L("Milestone invoice", "里程碑发票"), meta: L("Finance · rule", "财务 · 规则"), status: "blocked", label: L("Blocked", "受阻") },
        { title: L("Evidence package", "证据包"), meta: L("4 of 6 artifacts", "6 项中的 4 项"), status: "awaiting", label: L("Incomplete", "不完整") },
      ],
    },
    {
      name: L("Collect", "回款"),
      items: [
        { title: L("Customer follow-up", "客户跟进"), meta: L("AR · 30 days", "应收 · 30 天"), status: "done", label: L("Scheduled", "已安排") },
      ],
    },
  ];
  return `
    <div class="space-head">
      <div>
        <div class="space-kicker">
          <span class="space-index">03 · ${esc(L("ORGANIZE", "组织"))}</span>
          ${badge("inferred", "Draft composition", "草稿组合")}
        </div>
        <h2 class="space-title">${esc(L("Purpose becomes real when capability, activity and responsibility line up.", "当能力、活动与责任对齐时，目的才成为现实。"))}</h2>
        <p class="space-lede">${esc(L(
          "This is a draft operating composition for one objective. It illustrates how an objective is connected to capabilities and activities; it does not commit the enterprise or change the production plan.",
          "这是一个目标的经营组合草稿。它展示目标如何连接能力与活动；它不构成企业承诺，也不改变生产计划。"
        ))}</p>
      </div>
      <div class="space-meta">
        <span class="space-meta-label">${esc(L("Objective", "目标"))}</span>
        <span class="space-meta-value">OBJ-014</span>
        <span class="small-muted">${esc(L("Draft · not approved", "草稿 · 未批准"))}</span>
      </div>
    </div>

    <section class="objective-card">
      <div>
        <span class="eyebrow">${esc(L("Active objective", "活跃目标"))}</span>
        <h3 class="objective-title">${esc(L("Reduce cash conversion to 55 days without increasing service cost.", "在不增加服务成本的前提下，把现金转换降至 55 天。"))}</h3>
        <p class="objective-copy">${esc(L("Owner: Chief Operating Officer · Horizon: 2 quarters · Constraint: service margin ≥ 22%", "责任人：首席运营官 · 周期：两个季度 · 约束：服务毛利率 ≥ 22%"))}</p>
      </div>
      <div class="objective-metric">
        <strong>74 → 55</strong>
        <span>${esc(L("days target", "天目标"))}</span>
      </div>
    </section>

    ${panel(
      "Capability composition", "能力组合",
      "Selected from the capability network; one gap is inferred", "从能力网络中选择；一个缺口是推断",
      `<div class="capability-cloud">
        <span class="capability-pill">${esc(L("Installed-base registry", "装机基础登记"))}</span>
        <span class="capability-pill">${esc(L("Field scheduling", "现场排程"))}</span>
        <span class="capability-pill">${esc(L("Maintenance execution", "维护执行"))}</span>
        <span class="capability-pill">${esc(L("Milestone billing", "里程碑开票"))}</span>
        <span class="capability-pill">${esc(L("Collections follow-up", "回款跟进"))}</span>
        <span class="capability-pill is-gap">${esc(L("Supplier risk management · gap", "供应商风险管理 · 缺口"))}</span>
      </div>
      <p class="note" style="margin-top:12px">${esc(L(
        "The gap is inferred from delivery exceptions. It is shown as a candidate dependency, not silently added to the model.",
        "缺口根据交付异常推断。它作为候选依赖显示，不会被静默加入模型。"
      ))}</p>`
    )}

    ${panel(
      "Activity lanes", "活动泳道",
      "A draft sequence, with gates and evidence obligations", "带关口与证据义务的草稿序列",
      `<div class="activity-lanes">
        ${lanes.map((lane) => `
          <div class="activity-lane">
            <div class="activity-lane-head"><span>${esc(lane.name)}</span><span>→</span></div>
            ${lane.items.map((item) => `
              <div class="activity-card ${item.status === "blocked" ? "is-gate" : ""}">
                <strong>${esc(item.title)}</strong>
                <span>${esc(item.meta)}</span>
                <div style="margin-top:7px">${statusPill(item.status, item.label, item.label)}</div>
              </div>
            `).join("")}
          </div>
        `).join("")}
      </div>
      <p class="note" style="margin-top:12px">${esc(L(
        "The billing gate is deliberate. Re-sequencing it is a proposal, not a local edit to this board.",
        "开票关口是刻意的。重排它是一项建议，不是对这块看板的局部编辑。"
      ))}</p>`
    )}

    <section class="panel">
      <div class="panel-head">
        <div>
          <h3 class="panel-title">${esc(L("Composition controls", "组合控制"))}</h3>
          <span class="panel-sub">${esc(L("Draft only · no operational commitment", "仅为草稿 · 无经营承诺"))}</span>
        </div>
      </div>
      <div class="proposal-actions" style="margin-top:0">
        <button class="primary-button" type="button" data-action="compose">${esc(L("Compose plan", "组合计划"))}</button>
        <button class="ghost-button" type="button" data-action="compare">${esc(L("Compare options", "比较选项"))}</button>
        <button class="ghost-button" type="button" data-open-drawer="organize">${esc(L("Open constraints", "打开约束"))}</button>
      </div>
    </section>
  `;
}

function renderExecute() {
  const rows = [
    { name: L("Mobilize bearing replacement", "动员轴承更换"), id: "MO-2026-1187", owner: L("Field Operations", "现场运营"), status: "running", label: L("Running", "进行中"), evidence: L("2 of 4 tasks", "4 项中的 2 项") },
    { name: L("Order replacement part", "订购替换备件"), id: "MO-2026-1191", owner: L("Procurement", "采购"), status: "awaiting", label: L("Awaiting authorization", "等待授权"), evidence: L("Grant required · R2", "需要授权 · R2") },
    { name: L("Issue milestone invoice", "开具里程碑发票"), id: "SC-2026-0042", owner: L("Finance", "财务"), status: "blocked", label: L("Blocked", "受阻"), evidence: L("Evidence incomplete", "证据不完整") },
    { name: L("Close maintenance visit", "关闭维护访问"), id: "MO-2026-1174", owner: L("Field Operations", "现场运营"), status: "done", label: L("Done · outcome pending", "已完成 · 结果待验证"), evidence: L("2 artifacts pending", "2 项证据待补") },
  ];
  const authorizationLabel = state.authorization === "requested"
    ? L("Authorization requested", "已请求授权")
    : L("Open authorization", "打开授权");
  return `
    <div class="space-head">
      <div>
        <div class="space-kicker">
          <span class="space-index">04 · ${esc(L("EXECUTE", "执行"))}</span>
          ${badge("observed", "Execution in progress", "执行进行中")}
        </div>
        <h2 class="space-title">${esc(L("Execution is a governed act, not a button state.", "执行是受治理的行为，不是按钮状态。"))}</h2>
        <p class="space-lede">${esc(L(
          "These rows are execution sessions, not completed business outcomes. One session is waiting for a grant; another has finished field work but still owes evidence. The interface must not collapse those distinctions.",
          "这些行是执行会话，不是已完成的业务结果。一个会话正在等待授权；另一个完成了现场工作，但仍欠证据。界面不得合并这些区别。"
        ))}</p>
      </div>
      <div class="space-meta">
        <span class="space-meta-label">${esc(L("Session", "会话"))}</span>
        <span class="space-meta-value">EX-221</span>
        <span class="small-muted">${esc(L("Live · illustrative", "实时 · 示意"))}</span>
      </div>
    </div>

    ${panel(
      "Active execution sessions", "活跃执行会话",
      "Status reflects execution, not business verification", "状态反映执行，不反映业务验证",
      `<div class="execution-table">
        ${rows.map((row) => `
          <div class="exec-row">
            <div>
              <div class="exec-name">${esc(row.name)}</div>
              <span class="exec-sub">${esc(row.id)}</span>
            </div>
            <div class="exec-meta">${esc(row.owner)}</div>
            <div class="exec-meta">${esc(row.evidence)}</div>
            <div>${statusPill(row.status, row.label, row.label)}</div>
          </div>
        `).join("")}
      </div>`
    )}

    <section class="authorization-card">
      <div class="panel-head" style="margin-bottom:0">
        <div>
          <span class="eyebrow">${esc(L("Grant request · not a decision", "授权请求 · 不是决定"))}</span>
          <h3>${esc(L("Approve purchase order PO-8841", "批准采购订单 PO-8841"))}</h3>
        </div>
        ${badge("inferred", "Pending", "待处理")}
      </div>
      <div class="authorization-grid">
        <div><span>${esc(L("Amount", "金额"))}</span><strong>SGD 8,400</strong></div>
        <div><span>${esc(L("Scope", "范围"))}</span><strong>${esc(L("One order", "单笔订单"))}</strong></div>
        <div><span>${esc(L("Expires", "到期"))}</span><strong>${esc(L("48 hours", "48 小时"))}</strong></div>
        <div><span>${esc(L("Separation", "职责分离"))}</span><strong>${esc(L("Requester ≠ approver", "请求人 ≠ 批准人"))}</strong></div>
      </div>
      <p class="note" style="margin-top:12px">${esc(L(
        "The UI can present this request. It cannot create the grant, override the limit, or mark the order as paid.",
        "UI 可以呈现请求，但不能创建授权、突破限额，或把订单标记为已付款。"
      ))}</p>
      <div class="proposal-actions">
        <button class="secondary-button" type="button" data-action="authorization">${esc(authorizationLabel)}</button>
        <button class="ghost-button" type="button" data-open-drawer="execution">${esc(L("Inspect session", "检查会话"))}</button>
      </div>
    </section>

    <section class="callout" style="margin-top:18px">
      <span class="callout-mark">i</span>
      <p>${esc(L(
        "A grant authorizes a bounded action. The execution session records what ran. Business evidence decides whether the outcome is real.",
        "授权允许一个有边界的行动。执行会话记录实际运行了什么。业务证据决定结果是否真实。"
      ))}</p>
    </section>
  `;
}

function renderEvaluate() {
  const assessmentLabel = state.assessment === "recorded"
    ? L("Assessment recorded", "评价已记录")
    : L("Record assessment", "记录评价");
  return `
    <div class="space-head">
      <div>
        <div class="space-kicker">
          <span class="space-index">05 · ${esc(L("EVALUATE", "评价"))}</span>
          ${badge("observed", "Verified outcome", "已验证结果")}
        </div>
        <h2 class="space-title">${esc(L("The target was not met. The reason is not the same as the result.", "目标未达成。原因不等于结果。"))}</h2>
        <p class="space-lede">${esc(L(
          "The maintenance plan targeted a 55-day cash conversion cycle. The observed result is 74 days, verified against ledger and delivery events. The causal explanation remains an inference; the assessment records both what happened and what is still uncertain.",
          "维护计划的目标是 55 天现金转换周期。观察结果为 74 天，已通过总账和交付事件验证。因果解释仍是推断；评价同时记录发生了什么，以及什么仍不确定。"
        ))}</p>
      </div>
      <div class="space-meta">
        <span class="space-meta-label">${esc(L("Outcome", "结果"))}</span>
        <span class="space-meta-value">${esc(L("Not met", "未达成"))}</span>
        <span class="small-muted">${esc(L("Verified 30 Nov", "11 月 30 日验证"))}</span>
      </div>
    </div>

    <div class="eval-grid">
      <div class="score-card">
        <span class="score-label">${esc(L("Target", "目标"))}</span>
        <strong class="score-value">55d</strong>
        <span class="score-target">${esc(L("Plan OBJ-014", "计划 OBJ-014"))}</span>
        <div class="bar-compare">
          <div class="bar-row"><span>${esc(L("Target", "目标"))}</span><div class="bar-track"><div class="bar-fill is-target" style="width:61%"></div></div><span>55</span></div>
          <div class="bar-row"><span>${esc(L("Actual", "实际"))}</span><div class="bar-track"><div class="bar-fill is-bad" style="width:82%"></div></div><span>74</span></div>
          <div class="bar-row"><span>${esc(L("Prior", "上期"))}</span><div class="bar-track"><div class="bar-fill" style="width:62%"></div></div><span>56</span></div>
        </div>
      </div>
      <div class="score-card">
        <span class="score-label">${esc(L("Actual", "实际"))}</span>
        <strong class="score-value">74d</strong>
        <span class="score-target">${esc(L("+19 days vs. target", "较目标 +19 天"))}</span>
        <p class="note" style="margin-top:16px">${esc(L(
          "Verified by ledger.ar.v1 and delivery.events.v2. Two contracts excluded from the comparison; the exclusion is recorded, not hidden.",
          "由 ledger.ar.v1 和 delivery.events.v2 验证。两份合同被排除在比较之外；排除已记录，未隐藏。"
        ))}</p>
      </div>
    </div>

    ${panel(
      "What the evidence supports", "证据支持什么",
      "Separating observed result from inferred cause", "分离观察结果与推断原因",
      `<table class="attribute-table">
        <thead><tr><th>${esc(L("Claim", "陈述"))}</th><th>${esc(L("Status", "状态"))}</th><th>${esc(L("Evidence", "证据"))}</th></tr></thead>
        <tbody>
          <tr><td>${esc(L("Cash conversion is 74 days.", "现金转换为 74 天。"))}</td><td>${badge("observed", "Observed", "观察")}</td><td>ledger + delivery</td></tr>
          <tr><td>${esc(L("Billing lag explains most of the gap.", "开票滞后解释了大部分缺口。"))}</td><td>${badge("inferred", "Inferred", "推断")}</td><td>analysis.cash.v3</td></tr>
          <tr><td>${esc(L("The target was not met.", "目标未达成。"))}</td><td>${badge("explicit", "Confirmed", "已确认")}</td><td>OBJ-014 + ledger</td></tr>
        </tbody>
      </table>
      <p class="note" style="margin-top:12px">${esc(L(
        "A recorded assessment is not a decision to change the plan. Re-planning requires a separate decision, and execution requires a grant.",
        "记录评价不是改变计划的决定。重新规划需要单独决定，执行需要授权。"
      ))}</p>`
    )}

    <section class="panel">
      <div class="panel-head">
        <div>
          <h3 class="panel-title">${esc(L("Assessment record", "评价记录"))}</h3>
          <span class="panel-sub">${esc(L("Accountable evaluation, not automatic model change", "责任评价，不是自动模型变更"))}</span>
        </div>
      </div>
      <div class="proposal-actions" style="margin-top:0">
        <button class="primary-button" type="button" data-action="assessment">${esc(assessmentLabel)}</button>
        <button class="ghost-button" type="button" data-action="compare">${esc(L("Compare plan", "比较计划"))}</button>
        <button class="ghost-button" type="button" data-open-drawer="evaluation">${esc(L("Open evidence", "打开证据"))}</button>
      </div>
    </section>
  `;
}

function renderEvolve() {
  const releaseLabel = state.release === "submitted"
    ? L("Submitted for approval", "已提交审批")
    : L("Review release", "审查发布");
  return `
    <div class="space-head">
      <div>
        <div class="space-kicker">
          <span class="space-index">06 · ${esc(L("EVOLVE", "演进"))}</span>
          ${badge("inferred", "Change proposal", "变更建议")}
        </div>
        <h2 class="space-title">${esc(L("Change the model deliberately, not implicitly.", "审慎地改变模型，而不是隐式改变。"))}</h2>
        <p class="space-lede">${esc(L(
          "A model change separates customer development from account care. It is presented as a change set with proof, impact and an approval path. The production model is not modified by this interface.",
          "一项模型变更把客户开发与客户维护分离。它以带证明、影响和审批路径的变更集呈现。该界面不会修改生产模型。"
        ))}</p>
      </div>
      <div class="space-meta">
        <span class="space-meta-label">${esc(L("Version", "版本"))}</span>
        <span class="space-meta-value">1.4.0 → 1.5.0</span>
        <span class="small-muted">${esc(L("Not published", "未发布"))}</span>
      </div>
    </div>

    <div class="change-flow">
      <div class="change-card">
        <span class="eyebrow">${esc(L("Change set", "变更集"))}</span>
        <strong>${esc(L("4 object changes", "4 项对象变更"))}</strong>
        <p>${esc(L("Two capabilities, one responsibility boundary, one activity definition.", "两个能力、一个责任边界、一个活动定义。"))}</p>
      </div>
      <div class="change-card">
        <span class="eyebrow">${esc(L("Proof", "证明"))}</span>
        <strong>${esc(L("Passed", "已通过"))}</strong>
        <p>${esc(L("Compiled and checked against the published model package.", "已编译，并针对已发布模型包检查。"))}</p>
      </div>
      <div class="change-card">
        <span class="eyebrow">${esc(L("Approval", "审批"))}</span>
        <strong>${esc(L("Pending", "待处理"))}</strong>
        <p>${esc(L("Commercial owner and operations owner must both review.", "商业责任人与运营责任人都必须审查。"))}</p>
      </div>
      <div class="change-card">
        <span class="eyebrow">${esc(L("Release", "发布"))}</span>
        <strong>${esc(L("Not published", "未发布"))}</strong>
        <p>${esc(L("Rollback remains available until the next production release.", "在下一次生产发布之前保留回滚。"))}</p>
      </div>
    </div>

    <div class="proof-strip" style="margin-top:14px">
      <span>${esc(L("Proof", "证明"))} <code>b103…65eb</code></span>
      <span>${esc(L("Compiled", "已编译"))} <code>eoi.enterprise@1.5.0</code></span>
      <span>${esc(L("Migration", "迁移"))} <code>additive</code></span>
      <span>${esc(L("Rollback", "回滚"))} <code>available</code></span>
    </div>

    ${panel(
      "What changes", "改变了什么",
      "A structural and accountability change, not a visual rename", "结构与责任变更，不是视觉重命名",
      `<table class="attribute-table">
        <thead><tr><th>${esc(L("Element", "元素"))}</th><th>${esc(L("From", "从"))}</th><th>${esc(L("To", "到"))}</th><th>${esc(L("Owner", "责任人"))}</th></tr></thead>
        <tbody>
          <tr><td>${esc(L("Customer capability", "客户能力"))}</td><td>${esc(L("Unified account ownership", "统一客户归属"))}</td><td>${esc(L("Development + care", "开发 + 维护"))}</td><td>${esc(L("Commercial", "商业"))}</td></tr>
          <tr><td>${esc(L("Account care activity", "客户维护活动"))}</td><td>${esc(L("Shared queue", "共享队列"))}</td><td>${esc(L("Named service owner", "指定服务责任人"))}</td><td>${esc(L("Operations", "运营"))}</td></tr>
          <tr><td>${esc(L("Handoff rule", "交接规则"))}</td><td>${esc(L("Implicit", "隐式"))}</td><td>${esc(L("Evidence-gated", "证据关口"))}</td><td>${esc(L("Both", "双方"))}</td></tr>
        </tbody>
      </table>`
    )}

    <section class="panel">
      <div class="panel-head">
        <div>
          <h3 class="panel-title">${esc(L("Release path", "发布路径"))}</h3>
          <span class="panel-sub">${esc(L("Proof-bound · reviewable · reversible", "证明绑定 · 可审查 · 可回滚"))}</span>
        </div>
        ${badge("inferred", "Awaiting approval", "等待审批")}
      </div>
      <div class="proposal-actions" style="margin-top:0">
        <button class="primary-button" type="button" data-action="release">${esc(releaseLabel)}</button>
        <button class="ghost-button" type="button" data-action="rollback">${esc(L("Rollback plan", "回滚计划"))}</button>
        <button class="ghost-button" type="button" data-open-drawer="evolve">${esc(L("Inspect proof", "检查证明"))}</button>
      </div>
      <p class="note" style="margin-top:12px">${esc(L(
        "The interaction layer can propose and present a change set. Publication belongs to the model compiler and the governed release path.",
        "交互层可以提出并呈现变更集。发布属于模型编译器和受治理的发布路径。"
      ))}</p>
    </section>
  `;
}

function renderWorkspace() {
  return `
    <div class="space-head">
      <div>
        <div class="space-kicker">
          <span class="space-index">00 · ${esc(L("MY WORKSPACE", "我的工作"))}</span>
          ${badge("explicit", "Personal context", "个人上下文")}
        </div>
        <h2 class="space-title">${esc(L("Your work is organized by responsibility, not by module.", "你的工作按责任组织，而不是按模块组织。"))}</h2>
        <p class="space-lede">${esc(L(
          "The workspace gathers what currently depends on you: decisions, authorization requests, model reviews and signals. Each item keeps its own nature and authority.",
          "工作入口汇集当前依赖你的事项：决定、授权请求、模型审查和信号。每一项都保持自己的性质与权威。"
        ))}</p>
      </div>
      <div class="space-meta">
        <span class="space-meta-label">${esc(L("Actor", "主体"))}</span>
        <span class="space-meta-value">${esc(L("Operations lead", "运营负责人"))}</span>
        <span class="small-muted">${esc(L("Participation varies by item", "参与方式因事项而异"))}</span>
      </div>
    </div>

    <div class="metric-grid">
      ${metric("Decisions", "决定", "2", "awaiting you", "等待你处理", false, "inferred", "Inferred", "Inferred", "responsibility")}
      ${metric("Authorizations", "授权", "1", "within 48h", "48 小时内", false, "observed", "Observed", "Observed", "grant service")}
      ${metric("Model reviews", "模型审查", "1", "proof passed", "证明已通过", false, "explicit", "Explicit", "Explicit", "compiler")}
    </div>

    ${panel(
      "Needs your attention", "需要你关注",
      "Different authority, different action", "不同权威，不同行动",
      `<div class="execution-table">
        <div class="exec-row">
          <div><div class="exec-name">${esc(L("Re-sequence billing gate", "重排开票关口"))}</div><span class="exec-sub">DEC-041 · ${esc(L("proposal", "建议"))}</span></div>
          <div class="exec-meta">${esc(L("Decision", "决定"))}</div>
          <div class="exec-meta">${esc(L("Operations + Finance", "运营 + 财务"))}</div>
          <div><button class="text-button" type="button" data-space="understand">${esc(L("Open", "打开"))}</button></div>
        </div>
        <div class="exec-row">
          <div><div class="exec-name">${esc(L("Purchase order PO-8841", "采购订单 PO-8841"))}</div><span class="exec-sub">AUTH-118 · ${esc(L("grant request", "授权请求"))}</span></div>
          <div class="exec-meta">${esc(L("Authorization", "授权"))}</div>
          <div class="exec-meta">SGD 8,400</div>
          <div><button class="text-button" type="button" data-space="execute">${esc(L("Open", "打开"))}</button></div>
        </div>
        <div class="exec-row">
          <div><div class="exec-name">${esc(L("Split customer development and care", "拆分客户开发与维护"))}</div><span class="exec-sub">CHG-022 · ${esc(L("model change", "模型变更"))}</span></div>
          <div class="exec-meta">${esc(L("Review", "审查"))}</div>
          <div class="exec-meta">1.4.0 → 1.5.0</div>
          <div><button class="text-button" type="button" data-space="evolve">${esc(L("Open", "打开"))}</button></div>
        </div>
      </div>`
    )}

    <section class="callout">
      <span class="callout-mark">i</span>
      <p>${esc(L(
        "A personal workspace is a view over responsibility. It does not grant authority by placing an item in a list.",
        "个人工作入口是责任的视图。把事项放进列表，不会授予权威。"
      ))}</p>
    </section>
  `;
}

const renderers = {
  workspace: renderWorkspace,
  understand: renderUnderstand,
  define: renderDefine,
  organize: renderOrganize,
  execute: renderExecute,
  evaluate: renderEvaluate,
  evolve: renderEvolve,
};

function renderSpace() {
  const view = $("#spaceView");
  const renderer = renderers[state.space] || renderers.understand;
  view.innerHTML = renderer();
  $$("#spaceNav .rail-item, .rail-section:first-of-type .rail-item").forEach((button) => {
    const active = button.dataset.space === state.space;
    button.classList.toggle("is-active", active);
    if (active) {
      button.setAttribute("aria-current", "page");
    } else {
      button.removeAttribute("aria-current");
    }
  });
  $("#railModel").textContent = `eoi.enterprise ${enterprise.modelVersion}`;
}

function renderDock() {
  $("#enterpriseName").textContent = L(enterprise.enName, enterprise.zhName);
  $("#dockEnterprise").textContent = L(enterprise.enName, enterprise.zhName);
  $("#dockDescriptor").textContent = L(enterprise.enDescriptor, enterprise.zhDescriptor);
  $("#connectionBadge").innerHTML = `
    <span class="status-dot" aria-hidden="true"></span>
    <span>${esc(L("Model 1.4.0 · proof-bound", "模型 1.4.0 · 证明绑定"))}</span>
  `;
}

function applyLanguage() {
  document.documentElement.lang = state.lang === "zh" ? "zh-CN" : "en";
  document.title = state.lang === "zh" ? "EOI · 企业智能工作空间" : "EOI · Enterprise Intelligence Workspace";
  applyStaticTranslations();
  $$(".lang-button").forEach((button) => {
    button.classList.toggle("is-active", button.dataset.lang === state.lang);
  });
  renderDock();
  renderSpace();
  if (state.drawer) {
    renderDrawer(state.drawer);
  }
}

function selectSpace(space) {
  if (!renderers[space]) {
    return;
  }
  state.space = space;
  renderSpace();
  const target = $("#spaceView");
  if (target) {
    target.scrollIntoView({ behavior: "smooth", block: "start" });
  }
}

function showToast(message) {
  const toast = $("#toast");
  toast.textContent = message;
  toast.hidden = false;
  window.clearTimeout(state.toastTimer);
  state.toastTimer = window.setTimeout(() => {
    toast.hidden = true;
  }, 3600);
}

const examples = {
  cash: {
    en: "Why is cash conversion slowing?",
    zh: "为什么现金转换在变慢？",
    space: "understand",
    primitiveEn: "Understand",
    primitiveZh: "理解",
    targetEn: "Cash conversion cycle",
    targetZh: "现金转换周期",
    contextEn: "Last 90 days · enterprise-wide",
    contextZh: "最近 90 天 · 全企业",
    presentationEn: "Performance analysis",
    presentationZh: "绩效分析",
    assumptionEn: "billing lag is operational",
    assumptionZh: "开票滞后是运营问题",
    confidence: "0.84",
  },
  define: {
    en: "Define supplier risk as a capability",
    zh: "把供应商风险定义为能力",
    space: "define",
    primitiveEn: "Define",
    primitiveZh: "定义",
    targetEn: "Supplier risk management",
    targetZh: "供应商风险管理",
    contextEn: "Capability candidate · inferred",
    contextZh: "能力候选 · 推断",
    presentationEn: "Structured definition",
    presentationZh: "结构化定义",
    assumptionEn: "candidate scope is enterprise-wide",
    assumptionZh: "候选范围是全企业",
    confidence: "0.72",
  },
  organize: {
    en: "Reorganize customer development",
    zh: "重组客户开发",
    space: "organize",
    primitiveEn: "Compose",
    primitiveZh: "组织",
    targetEn: "Customer development",
    targetZh: "客户开发",
    contextEn: "Operating model · draft",
    contextZh: "经营模型 · 草稿",
    presentationEn: "Objective and activity composition",
    presentationZh: "目标与活动组合",
    assumptionEn: "account care is separate from development",
    assumptionZh: "客户维护与开发分离",
    confidence: "0.69",
  },
  evaluate: {
    en: "Evaluate the maintenance plan",
    zh: "评价维护计划",
    space: "evaluate",
    primitiveEn: "Evaluate",
    primitiveZh: "评价",
    targetEn: "Maintenance plan OBJ-014",
    targetZh: "维护计划 OBJ-014",
    contextEn: "Two-quarter horizon",
    contextZh: "两个季度周期",
    presentationEn: "Outcome scorecard",
    presentationZh: "结果记分卡",
    assumptionEn: "ledger is the authoritative cash source",
    assumptionZh: "总账是现金的权威来源",
    confidence: "0.86",
  },
};

function interpretIntent(text) {
  const input = String(text || "").trim();
  if (!input) {
    showToast(L("Describe an intent first.", "请先描述一个意图。"));
    return;
  }
  const lower = input.toLowerCase();
  let example = null;
  if (/cash|现金流|现金|billing|开票/.test(lower)) {
    example = examples.cash;
  } else if (/define|definition|定义|supplier risk|供应商风险/.test(lower)) {
    example = examples.define;
  } else if (/organize|reorganize|compose|组织|重组|customer development|客户开发/.test(lower)) {
    example = examples.organize;
  } else if (/evaluate|evaluation|评价|outcome|结果|maintenance plan|维护计划/.test(lower)) {
    example = examples.evaluate;
  } else if (/execute|execution|authorize|执行|授权/.test(lower)) {
    example = examples.organize;
    example = { ...example, space: "execute", primitiveEn: "Act", primitiveZh: "行动", targetEn: "Execution session", targetZh: "执行会话", presentationEn: "Execution workspace", presentationZh: "执行工作区", confidence: "0.63" };
  } else if (/evolve|change|变更|演进|model/.test(lower)) {
    example = examples.organize;
    example = { ...example, space: "evolve", primitiveEn: "Evolve", primitiveZh: "演进", targetEn: "Service model", targetZh: "服务模型", presentationEn: "Change set review", presentationZh: "变更集审查", confidence: "0.61" };
  }

  const result = $("#intentResult");
  if (!example) {
    result.innerHTML = `
      <span class="result-token">${esc(L("Intent", "意图"))}</span>
      <strong>${esc(L("Clarification recommended", "建议澄清"))}</strong>
      <span class="result-note">${esc(L(
        "The expression is preserved as intent, not converted into a business fact. Try naming an object, a goal or a decision.",
        "表达被保留为意图，不会转化为业务事实。请尝试指明对象、目标或决定。"
      ))}</span>
    `;
    result.hidden = false;
    return;
  }

  result.innerHTML = `
    <span class="result-token">${esc(L("Primitive", "原语"))}</span><strong>${esc(L(example.primitiveEn, example.primitiveZh))}</strong>
    <span class="result-token">${esc(L("Target", "目标"))}</span><strong>${esc(L(example.targetEn, example.targetZh))}</strong>
    <span class="result-token">${esc(L("Context", "上下文"))}</span><span>${esc(L(example.contextEn, example.contextZh))}</span>
    <span class="result-token">${esc(L("Presentation", "呈现"))}</span><span>${esc(L(example.presentationEn, example.presentationZh))}</span>
    <span class="result-note">${esc(L("confidence", "置信度"))} ${esc(example.confidence)} · ${esc(L("assumption", "假设"))}: ${esc(L(example.assumptionEn, example.assumptionZh))}</span>
  `;
  result.hidden = false;
  window.setTimeout(() => selectSpace(example.space), 420);
}

function stageList(currentIndex) {
  const stages = [
    [L("Proposal", "建议"), L("Option recorded", "选项已记录")],
    [L("Decision", "决定"), L("A course is selected", "选择方向")],
    [L("Authorization", "授权"), L("Bounded authority", "有边界的权威")],
    [L("Execution", "执行"), L("Action is run", "行动被运行")],
    [L("Verification", "验证"), L("Outcome is confirmed", "结果被确认")],
  ];
  return `<ol class="stage-list">${stages.map(([name, copy], index) => `
    <li class="stage-row ${index === currentIndex ? "is-current" : ""} ${index < currentIndex ? "is-done" : ""}">
      <span class="stage-mark">${index + 1}</span>
      <div><span class="stage-name">${esc(name)}</span><span class="stage-copy">${esc(copy)}</span></div>
      <span class="small-muted">${index === currentIndex ? esc(L("current", "当前")) : index < currentIndex ? esc(L("complete", "完成")) : esc(L("not started", "未开始"))}</span>
    </li>
  `).join("")}</ol>`;
}

function openDecisionModal() {
  openModal(
    L("Record a decision", "记录决定"),
    `<p>${esc(L(
      "You are recording that a course of action has been selected. This does not create an execution grant, and it does not change the production model.",
      "你正在记录一个行动方向已被选择。这不会创建执行授权，也不会改变生产模型。"
    ))}</p>
     ${stageList(1)}
     <div class="scope-grid">
       <div><span>${esc(L("Decision", "决定"))}</span><strong>DEC-041</strong></div>
       <div><span>${esc(L("Subject", "对象"))}</span><strong>${esc(L("Re-sequence billing gate", "重排开票关口"))}</strong></div>
       <div><span>${esc(L("Accountable", "责任主体"))}</span><strong>${esc(L("Operations + Finance", "运营 + 财务"))}</strong></div>
       <div><span>${esc(L("Effect", "效果"))}</span><strong>${esc(L("Plan intent only", "仅计划意图"))}</strong></div>
     </div>
     <p class="note">${esc(L(
       "After recording, the next step is a separate authorization request with scope, limits and expiry.",
       "记录之后，下一步是单独的授权请求，包含范围、限额和有效期。"
     ))}</p>`,
    [
      { label: L("Record decision", "记录决定"), className: "primary-button", action: "confirm-decision" },
      { label: L("Cancel", "取消"), className: "ghost-button", action: "close-modal" },
    ]
  );
}

function openAuthorizationModal() {
  openModal(
    L("Request authorization", "请求授权"),
    `<p>${esc(L(
      "This is an Action Contract request, not a grant. It states what the interface would like to request; the authorization service decides whether bounded authority exists.",
      "这是一个 Action Contract 请求，不是授权。它说明界面希望请求什么；授权服务决定是否存在有边界的权威。"
    ))}</p>
     ${stageList(2)}
     <div class="scope-grid">
       <div><span>${esc(L("Subject", "主体"))}</span><strong>${esc(L("Finance Director", "财务总监"))}</strong></div>
       <div><span>${esc(L("Object", "对象"))}</span><strong>${esc(L("Billing gate change", "开票关口变更"))}</strong></div>
       <div><span>${esc(L("Scope", "范围"))}</span><strong>${esc(L("One process change", "一项流程变更"))}</strong></div>
       <div><span>${esc(L("Expiry", "到期"))}</span><strong>${esc(L("31 Dec 2026", "2026-12-31"))}</strong></div>
     </div>
     <p class="note">${esc(L(
       "Submitting this request does not execute the change. A valid grant, and a separate execution session, would still be required.",
       "提交此请求不会执行变更。仍然需要有效授权和单独的执行会话。"
     ))}</p>`,
    [
      { label: L("Submit request", "提交请求"), className: "primary-button", action: "confirm-authorization" },
      { label: L("Cancel", "取消"), className: "ghost-button", action: "close-modal" },
    ]
  );
}

function openDefinitionModal() {
  openModal(
    L("Review inferred definition", "审查推断定义"),
    `<p>${esc(L(
      "Supplier risk management is proposed as a capability, not accepted as one. The inference is based on delivery exceptions, quality events and repeated escalation patterns.",
      "供应商风险管理被提议为一项能力，而不是已被接受。推断依据是交付异常、质量事件和重复升级模式。"
    ))}</p>
     <div class="evidence-item">
       <div class="evidence-top"><span class="evidence-name">delivery.events.v2</span>${badge("observed", "Observed", "观察")}</div>
       <p class="evidence-meta">${esc(L("14 late deliveries · 2 regions · 90-day window", "14 次延迟交付 · 2 个区域 · 90 天窗口"))}</p>
       <p class="evidence-quote">${esc(L("Late delivery is associated with manual escalation, but not every late delivery becomes a supplier risk event.", "延迟交付与人工升级相关，但并非每次延迟交付都成为供应商风险事件。"))}</p>
     </div>
     <div class="evidence-item">
       <div class="evidence-top"><span class="evidence-name">quality.events.v1</span>${badge("observed", "Observed", "观察")}</div>
       <p class="evidence-meta">${esc(L("3 quality events · 1 repeat supplier", "3 次质量事件 · 1 个重复供应商"))}</p>
     </div>
     <p class="note" style="margin-top:12px">${esc(L(
       "A proposal creates a candidate definition. It does not assign an owner, create a capability, or change the published model.",
       "建议会创建候选定义。它不会分配责任人、创建能力或改变已发布模型。"
     ))}</p>`,
    [
      { label: L("Propose definition", "提出定义"), className: "primary-button", action: "confirm-definition" },
      { label: L("Reject inference", "拒绝推断"), className: "danger-button", action: "reject-definition" },
      { label: L("Close", "关闭"), className: "ghost-button", action: "close-modal" },
    ]
  );
}

function openCompareModal() {
  openModal(
    L("Compare composition options", "比较组合选项"),
    `<p>${esc(L(
      "Options are compared on effect, constraint and authority. A preferred option is not a decision.",
      "选项按效果、约束和权威比较。偏好选项不是决定。"
    ))}</p>
     <table class="attribute-table">
       <thead><tr><th>${esc(L("Dimension", "维度"))}</th><th>${esc(L("Option A · re-sequence gate", "选项 A · 重排关口"))}</th><th>${esc(L("Option B · add billing capacity", "选项 B · 增加开票产能"))}</th></tr></thead>
       <tbody>
         <tr><td>${esc(L("Expected effect", "预期效果"))}</td><td>−11 days</td><td>−6 days</td></tr>
         <tr><td>${esc(L("Cost", "成本"))}</td><td>${esc(L("No added headcount", "不增加人员"))}</td><td>${esc(L("+1 FTE", "+1 名全职"))}</td></tr>
         <tr><td>${esc(L("Authority", "权威"))}</td><td>${esc(L("Operations + Finance", "运营 + 财务"))}</td><td>${esc(L("Finance only", "仅财务"))}</td></tr>
         <tr><td>${esc(L("Risk", "风险"))}</td><td>${badge("inferred", "Medium", "中")}</td><td>${badge("observed", "Low", "低")}</td></tr>
       </tbody>
     </table>
     <p class="note">${esc(L(
       "The interface can present a comparison. It cannot select the option on behalf of the accountable decision maker.",
       "界面可以呈现比较。它不能代替责任决策者选择选项。"
     ))}</p>`,
    [{ label: L("Close", "关闭"), className: "ghost-button", action: "close-modal" }]
  );
}

function openReleaseModal() {
  openModal(
    L("Review model release", "审查模型发布"),
    `<p>${esc(L(
      "This change set has passed proof and is ready for governed review. Release is not a visual confirmation; it publishes a new model package after approval.",
      "该变更集已通过证明，可以进入受治理审查。发布不是视觉确认；它在审批后发布新的模型包。"
    ))}</p>
     ${stageList(2)}
     <div class="scope-grid">
       <div><span>${esc(L("Change set", "变更集"))}</span><strong>CHG-022</strong></div>
       <div><span>${esc(L("Version", "版本"))}</span><strong>1.4.0 → 1.5.0</strong></div>
       <div><span>${esc(L("Proof", "证明"))}</span><strong>${esc(L("Passed", "已通过"))}</strong></div>
       <div><span>${esc(L("Rollback", "回滚"))}</span><strong>${esc(L("Available", "可用"))}</strong></div>
     </div>
     <p class="note">${esc(L(
       "Approval does not publish automatically. The release path must verify the approved change set, the proof bundle and the target environment.",
       "审批不会自动发布。发布路径必须验证已批准的变更集、证明包和目标环境。"
     ))}</p>`,
    [
      { label: L("Submit for approval", "提交审批"), className: "primary-button", action: "confirm-release" },
      { label: L("Cancel", "取消"), className: "ghost-button", action: "close-modal" },
    ]
  );
}

function openAssessmentModal() {
  openModal(
    L("Record assessment", "记录评价"),
    `<p>${esc(L(
      "The assessment records the observed result and the remaining uncertainty. It does not change the plan, create a new objective, or authorize a corrective action.",
      "评价记录观察结果和剩余不确定性。它不会改变计划、创建新目标，或授权纠正行动。"
    ))}</p>
     ${stageList(4)}
     <div class="scope-grid">
       <div><span>${esc(L("Target", "目标"))}</span><strong>55d</strong></div>
       <div><span>${esc(L("Actual", "实际"))}</span><strong>74d</strong></div>
       <div><span>${esc(L("Outcome", "结果"))}</span><strong>${esc(L("Not met", "未达成"))}</strong></div>
       <div><span>${esc(L("Evidence", "证据"))}</span><strong>${esc(L("Verified", "已验证"))}</strong></div>
     </div>
     <p class="note">${esc(L(
       "A new plan requires a separate decision. A corrective execution requires a separate authorization.",
       "新计划需要单独决定。纠正执行需要单独授权。"
     ))}</p>`,
    [
      { label: L("Record assessment", "记录评价"), className: "primary-button", action: "confirm-assessment" },
      { label: L("Cancel", "取消"), className: "ghost-button", action: "close-modal" },
    ]
  );
}

function openModal(title, body, actions) {
  $("#modalTitle").textContent = title;
  $("#modalBody").innerHTML = body;
  const modal = $("#modal");
  const buttons = (actions || []).map((action) => `
    <button class="${action.className}" type="button" data-action="${action.action}">${esc(action.label)}</button>
  `).join("");
  $("#modalBody").insertAdjacentHTML("beforeend", `<div class="modal-actions">${buttons}</div>`);
  modal.hidden = false;
  $("#scrim").hidden = false;
  const firstButton = modal.querySelector("button");
  if (firstButton) {
    firstButton.focus();
  }
}

function closeModal() {
  $("#modal").hidden = true;
  if (!state.drawer) {
    $("#scrim").hidden = true;
  }
}

function openDrawer(type) {
  state.drawer = type;
  renderDrawer(type);
  $("#drawer").classList.add("is-open");
  $("#drawer").setAttribute("aria-hidden", "false");
  $("#scrim").hidden = false;
  const closeButton = $("#drawer [data-close-drawer]");
  if (closeButton) {
    closeButton.focus();
  }
}

function closeDrawer() {
  state.drawer = null;
  $("#drawer").classList.remove("is-open");
  $("#drawer").setAttribute("aria-hidden", "true");
  if ($("#modal").hidden) {
    $("#scrim").hidden = true;
  }
}

function evidenceItem(name, statusKind, statusEn, statusZh, meta, quote) {
  return `
    <div class="evidence-item">
      <div class="evidence-top">
        <span class="evidence-name">${esc(name)}</span>
        ${badge(statusKind, statusEn, statusZh)}
      </div>
      <p class="evidence-meta">${esc(meta)}</p>
      ${quote ? `<p class="evidence-quote">${esc(quote)}</p>` : ""}
    </div>
  `;
}

function renderDrawer(type) {
  const titles = {
    legend: L("Epistemic legend", "认知图例"),
    sources: L("Sources and provenance", "来源与溯源"),
    boundaries: L("Five boundaries", "五条边界"),
    chart: L("Cash evidence", "现金证据"),
    cash: L("Cash evidence", "现金证据"),
    organize: L("Composition constraints", "组合约束"),
    execution: L("Execution session", "执行会话"),
    evaluation: L("Evaluation evidence", "评价证据"),
    evolve: L("Proof and release", "证明与发布"),
  };
  $("#drawerTitle").textContent = titles[type] || L("Evidence", "证据");
  let body = "";

  if (type === "legend") {
    body = `
      <p>${esc(L(
        "Every material statement carries its origin. The interface does not use the same treatment for an observation and a confirmed fact.",
        "每一个重要陈述都携带来源。界面不会对观察和已确认事实使用相同处理。"
      ))}</p>
      ${evidenceItem("Explicit", "explicit", "Explicit", "明确", L("Confirmed by the enterprise. Editable only through a governed change.", "企业已确认。只能通过受治理变更修改。"), L("Example: ServiceContract is a published object in model 1.4.0.", "示例：ServiceContract 是模型 1.4.0 中的已发布对象。"))}
      ${evidenceItem("Observed", "observed", "Observed", "观察", L("Generated by a ledger, sensor, event stream or transaction record.", "由总账、传感器、事件流或交易记录产生。"), L("Example: cash conversion moved from 56 to 74 days.", "示例：现金转换从 56 天变为 74 天。"))}
      ${evidenceItem("Inferred", "inferred", "Inferred", "推断", L("Produced by analysis or an agent; remains challengeable.", "由分析或 Agent 产生；仍可被质疑。"), L("Example: billing lag explains most of the cash gap.", "示例：开票滞后解释了大部分现金缺口。"))}
      ${evidenceItem("Imported", "imported", "Imported", "导入", L("Arrived from an external system and may need reconciliation.", "来自外部系统，可能需要核对。"), L("Example: supplier delivery status from a logistics provider.", "示例：来自物流服务商的供应商交付状态。"))}
      ${evidenceItem("Standard", "standard", "Standard", "标准", L("General or industry knowledge, not yet adopted locally.", "通用或行业知识，尚未在本地采纳。"), L("Example: a standard service-level pattern.", "示例：标准服务级别模式。"))}
    `;
  } else if (type === "sources") {
    body = `
      <p>${esc(L(
        "The projection records source, data time, freshness, completeness and transformation. A chart cannot make a weaker source look authoritative.",
        "投影记录来源、数据时间、新鲜度、完整性和变换。图表不能使较弱来源看起来权威。"
      ))}</p>
      ${evidenceItem("ledger.ar.v1", "observed", "Observed", "观察", L("As of 30 Nov 2026 · complete · source: finance ledger", "截至 2026-11-30 · 完整 · 来源：财务总账"), L("Accounts receivable and cash movement by contract and milestone.", "按合同和里程碑的应收账款与现金变动。"))}
      ${evidenceItem("delivery.events.v2", "observed", "Observed", "观察", L("As of 30 Nov 2026 · complete · source: field operations", "截至 2026-11-30 · 完整 · 来源：现场运营"), L("Field sign-off, evidence upload and customer acceptance events.", "现场签收、证据上传和客户验收事件。"))}
      ${evidenceItem("analysis.cash.v3", "inferred", "Inferred", "推断", L("Generated 1 Dec 2026 · confidence 0.78", "生成于 2026-12-01 · 置信度 0.78"), L("Causal analysis. Two enterprise contracts excluded from the sample.", "因果分析。两份企业合同被排除在样本之外。"))}
      <h3>${esc(L("Transformation chain", "变换链"))}</h3>
      <p class="note">ledger.ar.v1 + delivery.events.v2 → projection.cash.v2 → analysis.cash.v3 → presentation pres_001</p>
    `;
  } else if (type === "boundaries") {
    body = `
      <p>${esc(L(
        "These boundaries are semantic. A visual emphasis, a role label or a confident model cannot collapse them.",
        "这些边界是语义的。视觉强调、角色标签或自信的模型都不能合并它们。"
      ))}</p>
      <h3>1 · ${esc(L("Expression and fact", "表达与事实"))}</h3>
      <p>${esc(L("An utterance is intent, not evidence. The interface records it as a claim to be resolved.", "一句话是意图，不是证据。界面把它记录为待解决的声明。"))}</p>
      <h3>2 · ${esc(L("Cognition and definition", "认知与定义"))}</h3>
      <p>${esc(L("A system inference is not an enterprise definition until an accountable owner confirms it.", "在责任主体确认之前，系统推断不是企业定义。"))}</p>
      <h3>3 · ${esc(L("Proposal and decision", "建议与决定"))}</h3>
      <p>${esc(L("A recommendation can be persuasive. It cannot become a decision by being displayed.", "建议可以有说服力。它不能因为被显示就成为决定。"))}</p>
      <h3>4 · ${esc(L("Decision and authorization", "决定与授权"))}</h3>
      <p>${esc(L("Choosing a course does not grant anyone the right to execute it. A grant states subject, object, scope, limit and expiry.", "选择方向不会授予任何人执行权。授权说明主体、对象、范围、限额和有效期。"))}</p>
      <h3>5 · ${esc(L("Execution and verified outcome", "执行与已验证结果"))}</h3>
      <p>${esc(L("An execution session can complete while the business outcome remains unverified. Evidence closes the gap.", "执行会话可以完成，而业务结果仍未验证。证据弥合缺口。"))}</p>
    `;
  } else if (type === "chart" || type === "cash") {
    body = `
      <p>${esc(L(
        "The chart is a projection, not the source. It shows monthly cash conversion and billing lag for the last six months.",
        "图表是投影，不是来源。它展示过去六个月的月度现金转换和开票滞后。"
      ))}</p>
      ${evidenceItem("Cash conversion cycle", "observed", "Observed", "观察", L("Monthly close · ledger.ar.v1", "月度结账 · ledger.ar.v1"), L("48d → 74d over six months.", "六个月从 48 天升至 74 天。"))}
      ${evidenceItem("Billing lag", "observed", "Observed", "观察", L("Delivery to invoice · delivery.events.v2", "交付到开票 · delivery.events.v2"), L("12d → 19d over the same period.", "同期从 12 天升至 19 天。"))}
      ${evidenceItem("Causal claim", "inferred", "Inferred", "推断", L("analysis.cash.v3 · confidence 0.78", "analysis.cash.v3 · 置信度 0.78"), L("Billing lag explains most of the gap; two contracts excluded.", "开票滞后解释了大部分缺口；排除两份合同。"))}
      <h3>${esc(L("What this does not prove", "这不能证明什么"))}</h3>
      <p>${esc(L("Association is not causation. The analysis does not prove that re-sequencing the gate will produce the expected effect.", "关联不是因果。分析不证明重排关口会产生预期效果。"))}</p>
    `;
  } else if (type === "organize") {
    body = `
      <h3>${esc(L("Hard constraints", "硬约束"))}</h3>
      <p>${esc(L("Service margin ≥ 22%. No reduction in contractual response windows. Billing evidence remains mandatory.", "服务毛利率 ≥ 22%。合同响应窗口不得降低。开票证据仍然强制。"))}</p>
      <h3>${esc(L("Draft assumptions", "草稿假设"))}</h3>
      <p>${esc(L("Supplier risk management is a candidate capability. Account care can be separated from development without changing contract ownership.", "供应商风险管理是候选能力。客户维护可以与开发分离，而不改变合同归属。"))}</p>
      <h3>${esc(L("What would change the model", "什么会改变模型"))}</h3>
      <p>${esc(L("Adding the capability, changing the responsibility boundary, or altering the billing rule requires a model change set and approval.", "增加能力、改变责任边界或修改开票规则，需要模型变更集和审批。"))}</p>
    `;
  } else if (type === "execution") {
    body = `
      <p>${esc(L(
        "Execution Session EX-221 is running under a bounded grant. The interface may show progress, but it does not own the execution state.",
        "执行会话 EX-221 在有边界的授权下运行。界面可以显示进度，但不拥有执行状态。"
      ))}</p>
      ${evidenceItem("Grant AUTH-117", "explicit", "Granted", "已授权", L("Procurement · PO-8841 · SGD 8,400 · expires 3 Dec 2026", "采购 · PO-8841 · SGD 8,400 · 2026-12-03 到期"), L("Scope is one order. Amount and supplier are fixed.", "范围为单笔订单。金额和供应商固定。"))}
      ${evidenceItem("Execution EX-221", "observed", "Running", "运行中", L("Started 1 Dec 2026 09:42 · 2 of 4 steps complete", "开始于 2026-12-01 09:42 · 4 步中完成 2 步"))}
      ${evidenceItem("Outcome", "inferred", "Pending verification", "等待验证", L("No business evidence yet", "尚无业务证据"), L("Execution completion is not a verified receipt or delivery.", "执行完成不是已验证的收货或交付。"))}
    `;
  } else if (type === "evaluation") {
    body = `
      ${evidenceItem("Target OBJ-014", "explicit", "Confirmed", "已确认", L("Approved 12 May 2026 · 55-day target", "2026-05-12 批准 · 55 天目标"))}
      ${evidenceItem("Actual cash conversion", "observed", "Observed", "观察", L("Verified 30 Nov 2026 · ledger + delivery", "2026-11-30 验证 · 总账 + 交付"))}
      ${evidenceItem("Causal explanation", "inferred", "Inferred", "推断", L("analysis.cash.v3 · confidence 0.78", "analysis.cash.v3 · 置信度 0.78"))}
      <h3>${esc(L("Assessment boundary", "评价边界"))}</h3>
      <p>${esc(L("The result is verified. The explanation is not. A recorded assessment does not authorize a new plan.", "结果已验证。解释没有。记录评价不会授权新计划。"))}</p>
    `;
  } else if (type === "evolve") {
    body = `
      <p>${esc(L(
        "The change set is proof-bound: the compiler checked the proposed model against the published package, and a rollback target exists.",
        "变更集与证明绑定：编译器针对已发布包检查了提议模型，并且存在回滚目标。"
      ))}</p>
      ${evidenceItem("Change set CHG-022", "explicit", "Validated", "已验证", L("4 changes · additive migration · 1.4.0 → 1.5.0", "4 项变更 · 增量迁移 · 1.4.0 → 1.5.0"))}
      ${evidenceItem("Proof bundle", "observed", "Passed", "已通过", L("Digest b103…65eb · compiled 1 Dec 2026", "摘要 b103…65eb · 编译于 2026-12-01"))}
      ${evidenceItem("Approval", "inferred", "Pending", "待处理", L("Commercial owner + operations owner", "商业责任人 + 运营责任人"))}
      <h3>${esc(L("What the interface cannot do", "界面不能做什么"))}</h3>
      <p>${esc(L("It cannot publish the package, bypass approval, or rewrite history. Release belongs to the governed compiler and runtime path.", "它不能发布包、绕过审批或改写历史。发布属于受治理的编译器和运行时路径。"))}</p>
    `;
  } else {
    body = `<p>${esc(L("No evidence is selected.", "未选择证据。"))}</p>`;
  }

  $("#drawerBody").innerHTML = body;
}

function refreshAfterStateChange() {
  renderSpace();
}

document.addEventListener("click", (event) => {
  const spaceButton = event.target.closest("[data-space]");
  if (spaceButton) {
    selectSpace(spaceButton.dataset.space);
    return;
  }

  const languageButton = event.target.closest("[data-lang]");
  if (languageButton) {
    state.lang = languageButton.dataset.lang;
    applyLanguage();
    return;
  }

  const exampleButton = event.target.closest("[data-example]");
  if (exampleButton) {
    const key = exampleButton.dataset.example;
    const example = examples[key];
    if (example) {
      $("#intentInput").value = L(example.en, example.zh);
      interpretIntent(L(example.en, example.zh));
    }
    return;
  }

  const drawerButton = event.target.closest("[data-open-drawer]");
  if (drawerButton) {
    openDrawer(drawerButton.dataset.openDrawer);
    return;
  }

  if (event.target.closest("[data-close-drawer]")) {
    closeDrawer();
    return;
  }

  if (event.target.closest("[data-close-modal]")) {
    closeModal();
    return;
  }

  const actionButton = event.target.closest("[data-action]");
  if (actionButton) {
    const action = actionButton.dataset.action;
    if (action === "decision") {
      openDecisionModal();
    } else if (action === "authorization") {
      openAuthorizationModal();
    } else if (action === "definition") {
      openDefinitionModal();
    } else if (action === "compare") {
      openCompareModal();
    } else if (action === "release") {
      openReleaseModal();
    } else if (action === "assessment") {
      openAssessmentModal();
    } else if (action === "compose") {
      showToast(L(
        "Draft plan composed in this interaction session. No operational commitment has been made.",
        "已在此交互会话中组合草稿计划。尚未作出经营承诺。"
      ));
    } else if (action === "rollback") {
      showToast(L(
        "Rollback target recorded: eoi.enterprise@1.4.0. A release rollback still requires the governed release path.",
        "已记录回滚目标：eoi.enterprise@1.4.0。发布回滚仍需要受治理的发布路径。"
      ));
    } else if (action === "adopt-standard") {
      showToast(L(
        "Added to your consideration list. Adoption requires a definition proposal and enterprise confirmation.",
        "已加入你的考虑列表。采纳需要定义建议和企业确认。"
      ));
    } else if (action === "confirm-decision") {
      state.decision = "recorded";
      closeModal();
      refreshAfterStateChange();
      showToast(L(
        "Decision recorded. Authorization is still separate; nothing has been executed.",
        "决定已记录。授权仍然独立；尚未执行任何行动。"
      ));
    } else if (action === "confirm-authorization") {
      state.authorization = "requested";
      closeModal();
      refreshAfterStateChange();
      showToast(L(
        "Authorization requested. This is not a grant, and no business action has run.",
        "已请求授权。这不是授权，也没有运行业务行动。"
      ));
    } else if (action === "confirm-definition") {
      state.definitionProposal = "created";
      closeModal();
      refreshAfterStateChange();
      showToast(L(
        "Definition proposal created. Enterprise confirmation is still required.",
        "定义建议已创建。仍需要企业确认。"
      ));
    } else if (action === "reject-definition") {
      state.definitionProposal = "rejected";
      closeModal();
      refreshAfterStateChange();
      showToast(L(
        "Inference rejected. It remains recorded as a rejected proposal, not erased.",
        "推断已被拒绝。它仍作为被拒绝的建议记录，不会被抹除。"
      ));
    } else if (action === "confirm-release") {
      state.release = "submitted";
      closeModal();
      refreshAfterStateChange();
      showToast(L(
        "Change set submitted for approval. The production model has not been published.",
        "变更集已提交审批。生产模型尚未发布。"
      ));
    } else if (action === "confirm-assessment") {
      state.assessment = "recorded";
      closeModal();
      refreshAfterStateChange();
      showToast(L(
        "Assessment recorded. Re-planning still requires a separate decision.",
        "评价已记录。重新规划仍需要单独决定。"
      ));
    } else if (action === "close-modal") {
      closeModal();
    }
  }
});

$("#scrim").addEventListener("click", () => {
  closeDrawer();
  closeModal();
});

document.addEventListener("keydown", (event) => {
  if (event.key === "Escape") {
    if (!$("#modal").hidden) {
      closeModal();
    } else if (state.drawer) {
      closeDrawer();
    }
  }
});

$("#intentForm").addEventListener("submit", (event) => {
  event.preventDefault();
  interpretIntent($("#intentInput").value);
});

applyLanguage();

/* Deep links make the static prototype easy to review and demonstrate. */
const params = new URLSearchParams(window.location.search);
const requestedSpace = params.get("space");
const requestedLang = params.get("lang");
if (requestedLang === "zh" || requestedLang === "en") {
  state.lang = requestedLang;
  applyLanguage();
}
if (requestedSpace && renderers[requestedSpace]) {
  state.space = requestedSpace;
  renderSpace();
}
