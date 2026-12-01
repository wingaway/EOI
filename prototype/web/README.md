# EOI Interaction Prototype

A dependency-free web prototype of the EOI interaction layer. It is a design instrument, not a production console and not a business system.

## What it demonstrates

- A **unified intent entry** that resolves an expression into a primitive, target, context and presentation pattern.
- Six stable **interaction spaces**: Understand, Define, Organize, Execute, Evaluate, Evolve.
- A persistent **enterprise context** and **epistemic ledger** that distinguish Explicit, Observed, Inferred, Imported and Standard knowledge.
- **Presentation patterns** that change with the interaction purpose, while the underlying enterprise objects remain stable.
- **Evidence drawers** with source, `as_of`, completeness, transformation and uncertainty.
- **Proposal / Decision / Authorization** separation. Recording a decision does not create a grant; requesting authorization does not execute anything.
- **Execution sessions** that are visibly distinct from verified business outcomes.
- **Proof-bound model evolution** presented as a change set with proof, impact, approval and rollback.
- English and Chinese interface languages, with English as the default.

The prototype uses an industry-neutral example: an industrial equipment, installation and maintenance enterprise. It deliberately avoids a fixed sales / finance / procurement menu.

## Run

Open `index.html` directly:

```text
prototype/web/index.html
```

Or serve the folder:

```bash
cd prototype/web
python -m http.server 4173
```

Then open `http://127.0.0.1:4173`.

Deep links are available for review:

```text
index.html?space=define
index.html?space=execute&lang=zh
index.html?space=evolve
```

## Files

| File | Responsibility |
|---|---|
| `index.html` | Workspace shell, navigation, intent entry, context dock, drawer and dialog hosts |
| `styles.css` | Visual system, responsive layout, interaction states |
| `app.js` | Illustrative enterprise data, interaction-space renderers, intent resolution, evidence, decisions, authorizations and language switching |

## Boundaries

- All data is illustrative. There is no backend, no persistence and no real business transaction.
- The interface never claims that a proposal is a decision, that a decision is a grant, or that an execution session is a verified outcome.
- The UI action state is not an execution state. A production implementation must revalidate identity, target, model version, data scope, grant, revocation, idempotency and separation of duties on the server.
- Presentation specifications are modeled as structured, validated output. The prototype does not generate arbitrary production HTML, JavaScript, SQL or API calls.
- The prototype is independent of the existing operator console under `internal/ui/`; it does not modify or replace it.

## Relationship to the specification

- [16 · Interaction philosophy](../../docs/en/16-interaction-philosophy.md)
- [17 · Interaction architecture](../../docs/en/17-interaction-architecture.md)
- [18 · Interaction boundaries](../../docs/en/18-interaction-boundaries.md)

The interaction series is maintained bilingually. The prototype should be read as a visual argument for those documents, not as their source of truth.

---

# EOI 交互原型

这是 EOI 交互层的无构建依赖 Web 原型。它是设计工具，不是生产控制台，也不是业务系统。

## 它展示什么

- **统一意图入口**：把一句表达解析为原语、目标、上下文和呈现模式。
- 六个稳定的**交互空间**：理解、定义、组织、执行、评价、演进。
- 持续存在的**企业上下文**与**认知账本**，区分明确、观察、推断、导入和标准知识。
- 随交互目的变化的**呈现模式**，同时保持底层企业对象稳定。
- **证据抽屉**：显示来源、`as_of`、完整性、变换链和不确定性。
- **建议 / 决定 / 授权**分离。记录决定不会创建授权；请求授权不会执行任何行动。
- **执行会话**与已验证业务结果在视觉和语义上保持分离。
- **证明绑定的模型演进**：以带证明、影响、审批和回滚的变更集呈现。
- 中英文界面，默认英文。

原型采用行业中立的示例：一家工业设备、安装与维护服务企业。它刻意避免固定的销售 / 财务 / 采购菜单。

## 运行

直接打开 `index.html`，或在 `prototype/web` 目录运行：

```bash
python -m http.server 4173
```

然后访问 `http://127.0.0.1:4173`。

评审可用深链：

```text
index.html?space=define
index.html?space=execute&lang=zh
index.html?space=evolve
```

## 文件

| 文件 | 职责 |
|---|---|
| `index.html` | 工作空间外壳、导航、意图入口、上下文栏、抽屉与对话框宿主 |
| `styles.css` | 视觉系统、响应式布局、交互状态 |
| `app.js` | 示意企业数据、交互空间渲染、意图解析、证据、决定、授权与语言切换 |

## 边界

- 所有数据均为示意数据。没有后端、没有持久化、没有真实业务交易。
- 界面不会声称建议就是决定、决定就是授权、执行会话就是已验证结果。
- UI 行动状态不是执行状态。生产实现必须在服务端重新验证身份、目标、模型版本、数据范围、授权、撤销、幂等和职责分离。
- 呈现规范被视为结构化、可验证的输出。原型不生成任意生产 HTML、JavaScript、SQL 或 API 调用。
- 原型独立于 `internal/ui/` 下现有控制台，不修改也不替代它。

## 与规范的关系

- [16 · 交互哲学](../../docs/zh/16-交互哲学.md)
- [17 · 交互架构](../../docs/zh/17-交互架构.md)
- [18 · 交互边界](../../docs/zh/18-交互边界.md)

交互系列为双语维护。原型应被理解为这些文档的视觉论证，而不是其事实来源。
