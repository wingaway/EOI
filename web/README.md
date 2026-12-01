# EOI Web Workbench

The web workbench is the model-driven interaction surface of EOI. It is served at `/workspace/`, embedded into the Go binary with `//go:embed`, and loaded from the same origin as the API. It is not a static concept page and it is not a separate demo application.

The workbench is part of the model contract. The active compiled package decides which entities, commands, workspaces, rules, capability bindings and role projections exist. The server decides what may be read, decided, authorized, executed or verified. The browser composes requests and renders state; it never executes a business transaction on its own.

## Full development

The project is developed in full, not as an MVP or a vertical slice. This workbench follows the same rule: every screen must be traceable to the compiled model or a governed runtime record, and every action must cross the same authority boundary as the API and EEP. Demo data is not allowed in a tenant path. The formal position is in [19 · Full Development Stance](../docs/en/19-full-development-stance.md) and [19 · 全量开发立场](../docs/zh/19-全量开发立场.md).

## What is implemented

- **One shared case spine.** A case is a working container over model-backed targets, not a page. It carries targets, claims, evidence, relations, decisions, authorization requests, execution sessions and local notes across lenses.
- **Six lenses over one case.** Understand, Define, Organize, Execute, Evaluate and Evolve are camera angles, not separate products. Switching a lens does not destroy the case.
- **Derived claims and evidence.** Claims are read from entity attributes, operating records, sessions, releases and model diffs. Each claim carries an epistemic status and a source path. The browser does not promote an inference to a fact.
- **Decision / authorization / execution / verification separation.** Recording a decision writes a case-local decision only. Requesting authorization can create a real grant when the actor holds `grant.issue`. Executing posts to `/execute` with a grant id and displays server rejection. Verification is read from the EEP session, never invented by the client.
- **State-scoped commands.** A command whose declared `from` states do not include the current entity state is shown as blocked and exposes no decision, authorization or execution action. The authority rail and grant prefill are scoped to that command, so evidence from another command is never presented as its history.
- **Model atlas.** Entities, commands, workspaces, rules, releases, model diffs and capability scores are read from the active package and related APIs.
- **Governance ledger.** Execution sessions, approvals, delegations and the audit chain are read from the server. The ledger is not a second audit store.
- **SVG visualizations.** Model composition, claim composition, command risk profile, case event timeline, session outcomes, relationship graph, capability matrix, activity timeline, metric bullet, authority matrix, model diff and evidence chain are computed from loaded data. Charts lead where the question is quantitative or temporal; empty and failure states are explicit.
- **Bilingual UI.** English is the default. The top bar switches to Chinese; the choice is stored in `localStorage` under `eoi.workbench.lang`. Code comments are English.
- **Strict browser policy.** The handler serves a strict CSP with no inline script or style, no `eval`, `frame-ancestors 'none'`, `base-uri 'none'` and same-origin connections.

## Layout

```
web/
  embed.go             Go package eoi/web, //go:embed, CSP and static handler
  embed_test.go        embedded assets, CSP and no-inline checks
  index.html           application shell, no inline script/style
  favicon.svg          paper-on-ink mark
  css/app.css          design system, case grid, lenses, charts, responsive rules
  js/main.js           boot, routing, intent resolution, modal flows, API writes
  js/api.js            same-origin API client, bearer / session / CSRF handling
  js/store.js          model, case, atlas and governance orchestration
  js/router.js         hash routes
  js/charts.js         SVG graph, distribution, risk, timeline, matrix, bullet, diff, evidence chain
  js/i18n.js           English / Chinese dictionaries
  js/format.js         escaping, dates, numbers, status and grouping helpers
  js/dom.js            icons, toast, modal, focus trap, empty states
  js/views/            shell, overview, case, lenses, atlas, governance
```

## Routes

| Route | Meaning |
|---|---|
| `/workspace/#/overview` | Workspace overview: active cases, signals, model state, epistemic ledger |
| `/workspace/#/case/{type}/{id}/{lens}?ws={workspace}` | One case in one lens |
| `/workspace/#/atlas` | Model atlas: entities, commands, workspaces, releases, diff, capabilities |
| `/workspace/#/governance` | Governance ledger: sessions, approvals, delegations, audit |
| `/ui/` | Existing Operator Console, preserved separately |

`/` redirects to `/workspace/`.

## API expectations

The client expects the existing `/v1/tenants/{tenant}` API. It reads:

- `/auth/session`, `/auth/config` for authentication bootstrap;
- `/model`, `/model-releases`, `/model-releases/{version}`, `/model-diff`;
- `/entities`, `/entities/{type}/{id}`;
- `/workspaces/{workspace}`, `/workspaces/{workspace}/schema`;
- `/operating`, `/operating/goals`, `/operating/model-change-proposals`;
- `/eep/sessions`, `/eep/sessions/{session}`;
- `/capabilities/map`, `/data/lineage`, `/audit`, `/approvals`, `/delegations`;
- `/experience/model-schema`, `/experience/role-schemas/{entity}/{role}`.

It writes only through governed endpoints:

- `POST /entities` with `entity.write`;
- `POST /grants` with `grant.issue`;
- `POST /execute` with `execution.request`;
- `POST /operating/model-change-proposals/{proposal}/decide`;
- `POST /operating/model-change-proposals/{proposal}/apply` (a patch and, when required, a proof must already exist).

A local case decision or annotation is not a server record. It is stored in `localStorage` under `eoi.workbench.case.{tenant}.{type}.{id}` and is labelled as a case note. It cannot become a model change, grant, execution or verification.

## Authentication

The client supports two patterns already present in EOI:

1. **Session cookie.** `/auth/session` returns the actor, tenant, roles and permissions; writes include `X-CSRF-Token` when `/auth/config` exposes one.
2. **Bearer token.** A token and tenant can be supplied by the host page or login form; the client sends `Authorization: Bearer` and `X-Tenant-ID`.

When `/auth/session` is unavailable and no token is supplied, the client shows a connection gate. It does not fall back to a permissive local mode.

## Running

The workbench is embedded, so no Node build step is required:

```bash
go run ./cmd/eoi-core serve -addr 127.0.0.1:8099 -tenants demo \
  -auth static -token local-dev-token-0123456789abcdef -actor local-operator -roles sales
```

Open `http://127.0.0.1:8099/workspace/`. The Operator Console remains at `/ui/`.

For frontend-only checks, a static server can serve `web/`, but API-dependent screens will show their honest empty or error states. A fixture server used for local Playwright checks lives outside the repository and is not a production path.

## Verification

```bash
go test ./web ./cmd/eoi-core
node --check web/js/main.js
```

`web/embed_test.go` verifies that `/workspace/`, `js/main.js` and `css/app.css` are served, that the CSP and security headers are present, and that `index.html` has no inline `<script>`, `<style>` or `style=` attributes. Playwright checks the six lenses, authority modal, atlas, governance and mobile overflow against a local fixture server; those checks are engineering evidence, not a substitute for the full-development review in document 19.

## Relationship to the prototype

[`prototype/web/`](../prototype/web/) is a dependency-free visual argument. It uses illustrative data and demonstrates the interaction language without an API. It is kept as a design reference and is not the production path. The maintained workbench is this directory.

## Boundaries

- The browser does not grant, execute or verify.
- The browser does not invent a claim status, evidence record or business result.
- A case is an interaction container, not a new kernel entity.
- A lens is a view, not a permission boundary.
- A visualization must have a source path, an empty state and a failure state.
- The server remains the authority of record.

See [16 · Interaction philosophy](../docs/en/16-interaction-philosophy.md), [17 · Interaction architecture](../docs/en/17-interaction-architecture.md), [18 · Interaction boundaries](../docs/en/18-interaction-boundaries.md), [19 · Full Development Stance](../docs/en/19-full-development-stance.md) and [20 · Web Workbench Contract](../docs/en/20-web-workbench.md).

## 中文说明

`/workspace/` 是 EOI 的模型驱动工作台，不是静态概念页。它通过 `//go:embed` 进入 Go 二进制，与 API 同源加载；活动编译包决定实体、命令、工作区、规则和能力投影，服务端决定什么可以被读取、决定、授权、执行和验证。

核心特征：

- 一个共享的 **Case 脊柱**，承载目标对象、主张、证据、关系、决定、授权请求、执行会话和本地注释；
- 六个 **镜头**（理解、定义、组织、执行、评价、演化）是同一 Case 的视角，不是六个独立产品；
- **决定 / 授权 / 执行 / 验证** 四种记录严格分离，浏览器只组合请求，不自行执行；
- **模型图谱** 与 **治理账本** 读取真实 API，不建立第二套审计或模型存储；
- 模型构成、主张构成、命令风险结构、案例事件时间线、会话结果、关系图、能力矩阵、活动时间轴、指标图、模型差异和证据链均由已加载数据计算；问题具有数量或时间性质时，图表领读；
- 默认英文，可切换中文；代码注释全部英文；严格 CSP，无内联脚本和样式。

本地运行：

```bash
go run ./cmd/eoi-core serve -addr 127.0.0.1:8099 -tenants demo \
  -auth static -token local-dev-token-0123456789abcdef -actor local-operator -roles sales
```

打开 `http://127.0.0.1:8099/workspace/`。旧的 Operator Console 仍在 `/ui/`。

本地 Case 决定或注释不是服务端记录，存储在 `localStorage` 的 `eoi.workbench.case.{tenant}.{type}.{id}` 下，并明确标注为 Case 注释；它不能变成模型变更、授权、执行或验证。

`prototype/web/` 仍是视觉论证和设计参考，不是生产路径。全量开发立场、规则和完成定义见 [19 · 全量开发立场](../docs/zh/19-全量开发立场.md)。
