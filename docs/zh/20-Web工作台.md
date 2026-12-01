# 20 · Web 工作台契约

状态：规范性文档。本文把 `/workspace/` 下的维护中 Web 工作台定义为 EOI 的核心组成部分，而不是内核完成后再补的展示层。

## 1. 定位

工作台是企业模型变得可检查、可行动的地方。因此它属于模型契约：

- 当前编译包决定存在哪些实体、命令、工作区、规则、能力绑定和角色投影；
- API 决定在租户与角色上下文中可以读取什么；
- EEP 决定一个动作是否可被授权、执行和验证；
- 工作台组合请求并渲染状态，不持有执行权威，也不建立第二个真理源。

模型、命令、授权或验证的变更，在对应的投影和交互变得一致之前不算完成。这是 [19 · 全量开发立场](19-全量开发立场.md) 在前端上的推论。

### 1.1 交互边界

工作台是一方直接渲染器，不是 EOI-IL 客户端。它调用受治理的 HTTP API 并渲染记录，不创建、不持久化 [17 · 交互架构](17-交互架构.md) 定义的交互对象，也不暴露 `/intents`、`/contexts`、`/targets`、`/presentations`、`/actions`、`/sessions`、`/participations`、`/events`、`/proactive`、`/feedback`。

因此本文不声称 EOI-IL conformance。直接渲染器是当前诚实边界；[17](17-交互架构.md) 是目标架构，其持久化层仍在 backlog。未来的 EOI-IL 客户端只是同一服务端权威的额外消费者，不替代服务端。

## 2. 运行拓扑

工作台是 Go 包 `eoi/web`，通过 `//go:embed` 嵌入 `eoi-core` 二进制，并服务在 `/workspace/`。现有 Operator Console 保留在 `/ui/`；`/` 重定向到 `/workspace/`。

Handler 会：

- 在服务嵌入资源前剥离 `/workspace` 前缀；
- 设置 `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; font-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'`；
- 设置 `X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy: same-origin` 和限制性的 `Permissions-Policy`；
- 对 `index.html` 使用 `no-store`，对无版本静态资源使用短缓存。

`index.html` 不包含内联脚本和内联样式。客户端使用原生 ES modules，二进制路径中没有 Node 构建步骤。这是部署选择，不是交互契约的缩减。

## 3. 路由契约

| 路由 | 责任 |
|---|---|
| `#/overview` | 工作区概览：活动案例、信号、模型状态、能力缺口、认知账本 |
| `#/case/{entityType}/{entityId}/{lens}?ws={workspaceId}` | 一个案例的一个镜头 |
| `#/atlas` | 模型图谱：实体、命令、工作区、规则、发布、差异、能力 |
| `#/governance` | 治理账本：EEP 会话、审批、委托、审计链 |

规则：

- 路由是位置，不是授权。每个路由仍然通过 API 加载，并遵守租户与角色边界。
- 案例路由在切换镜头时保持稳定。改变 `{lens}` 不得销毁案例的主张、证据、决定、授权请求、草稿或注释。
- 工作区查询是投影提示。哪些字段和动作对角色可见，仍由服务端决定。
- 未知目标显示明确的空状态或错误状态，不退回到演示对象。

## 4. 案例脊柱

**Case** 是交互容器，不是新的内核实体。它承载：

```text
目标引用
  + 主张（认知状态、来源、截至时间）
  + 证据（源记录、证据链、新鲜度）
  + 关系（模型与运行时边）
  + 选项 / 草稿
  + 约束 / 权威
  + 决定（除非存在服务端记录，否则为案例本地）
  + 授权请求 / 授权
  + 执行会话
  + 注释（明确为本地）
```

案例脊柱由六个镜头共享。镜头可以强调其中一部分，不能分叉案例。

### 4.1 主张状态

主张使用 [18 · 交互边界](18-交互边界.md) 定义的认知状态渲染：

`Explicit` · `Observed` · `Inferred` · `Imported` · `Standard` · `Contested` · `Confirmed` · `Rejected`。

工作台从实体记录、按角色投影的工作区字段和绑定到本实体的会话推导主张。质疑或确认是案例注释，不重写源记录。来源路径和截至时间始终可见。

### 4.2 决定、授权、执行、验证

它们是彼此分离的状态和记录：

| 状态 | 工作台行为 |
|---|---|
| 决定 | 写入案例本地决定。本地决定不是服务端审批。 |
| 授权请求 | 创建本地请求；当操作者拥有 `grant.issue` 时，模态框可调用 `POST /grants`。 |
| 执行 | 需要 grant id 并调用 `POST /execute`；服务端拒绝会被展示，绝不转成成功。 |
| 验证 | 从 EEP 会话的验证状态和业务结果读取；客户端不自行推断。 |

本地注释存储在 `eoi.workbench.case.{tenant}.{type}.{id}` 下，并明确标注为案例注释。它不能变成模型变更、授权、执行或验证。

## 5. 镜头契约

| 镜头 | 问题 | 主要推导材料 |
|---|---|---|
| 理解 | 什么是真的、正在发生什么、为什么？ | 关系、主张、证据、实体状态 |
| 定义 | 这是什么意思、规则是什么？ | 编译实体定义、属性、命令、规则、角色 × 命令权限 |
| 组织 | 目的如何变成协同活动？ | 目标、任务、能力覆盖、活动时间轴 |
| 执行 | 实际在做什么、什么在阻塞？ | 权威轨、可用命令、EEP 会话、授权列表与撤销 |
| 评价 | 产生了什么结果、成本与风险？ | 结果指标、护栏、归因、会话、证据 |
| 演化 | 模型或经营方式应如何改变？ | 实体模型版本绑定、发布状态、指向图谱的提案 |

每个镜头必须：

1. 从共享案例读取，而不是从私有夹具读取；
2. 说明它不跨越的权威边界；
3. 有意义的空状态，不假装有数据；
4. 切换镜头时保持案例；
5. 提供从可见主张到证据的路径。

## 6. 可视化契约

每个可视化都由已加载的模型或运行时数据推导。无法追溯的插图不是仪表。

| 可视化 | 来源 | 空 / 失败状态 |
|---|---|---|
| 关系图 | 案例关系、实体、命令、任务、会话、目标、能力、证据 | “无关系”并提示来源 |
| 模型构成 | 活动包中的实体、命令、规则与工作区 | “无现行模型”状态 |
| 主张构成 | 案例主张及其认知状态 | “无主张”状态；未知状态不被提升 |
| 命令风险结构 | 已加载命令声明的 `risk`；投影存在时叠加状态可用性 | “无命令”状态；风险是声明，不是评估 |
| 案例事件时间线 | 案例中带日期的会话、决定与证据 | “无带日期事件”状态 |
| 会话结果 | EEP 执行会话及其状态 | “无会话”状态 |

执行状态与业务验证必须使用不同视觉语义。蓝色表示执行会话（`requested`、`authorized`、`running`、`succeeded`）；绿色表示模型落地或已验证状态（`verified`、`met`、`completed`）。`succeeded` 且 `verification_status=unverified` 的会话是蓝色，并显示“未验证”，不得渲染成绿色。
| 能力矩阵 | `/capabilities/map` 的分数与缺口 | 空映射状态；缺口计数保持诚实 |
| 活动时间轴 | 经营活动和任务 | 空活动；不生成合成条形 |
| 指标图 | 结果实际值 / 目标 / 护栏 | “无结果”状态 |
| 权威矩阵 | 角色 schema 与命令权限 | 明确的“未投影”状态 |
| 模型差异 | `/model-diff` 变更 | “无差异”状态；绝不编造变更行 |
| 证据链 | 案例证据与源记录 | 空证据链；无占位证据 |

图表是分布、顺序、构成和风险结构的默认阅读面。概览、理解、执行、评价、治理和模型图谱在问题具有数量或时间性质时提供图表；表格保留用于检查和审计。当用户的问题是“有多少”“按什么顺序”“由什么构成”时，表格不能替代图表。

关系图支持拖拽、缩放、重置和点击检查。标签可以为避免碰撞而隐藏；悬停或选中节点会显示标签与 id。隐藏是易读性规则，不是数据规则。

## 7. 行动生命周期

工作台实现以下可见生命周期：

```text
Draft → Proposed → Decided → Authorization Pending
→ Authorized → Executing → Result Pending Verification
→ Verified / Failed / Rejected / Cancelled
```

`Draft`、`Proposed`、`Decided` 是工作台状态，不是持久化的 EEP 会话状态。服务端会话遵循 [04](04-执行协议-EEP.md)：`requested`、`authorized`、`running`、`waiting`、`suspended`、`succeeded`、`failed`、`cancelled`、`rejected`。`Result Pending Verification` 是 `succeeded` 且 `verification_status=unverified` 的会话；只有独立验证人记录 `business_result=met` 或 `not_met` 后才成为 `Verified`。`Verified` 只表示验证发生过，不表示业务目标已达成；业务结果由 `business_result` 字段承载。

- **Draft** 是本地、可逆的，不写入生产模型。
- **Proposed** 是请求或变更提议，不是批准。
- **Decided** 是已记录决定，仍可能缺少授权。
- **Authorization Pending** 是等待审批或审批人的可见状态，不是授权。
- **Authorized** 需要绑定当前命令与模型版本的服务端授权，工作台显示 grant id。
- **Executing** 需要 `POST /execute`，客户端显示服务端会话 id 和状态。
- **Result Pending Verification** 表示执行成功但业务结果未验证。
- **Verified / Failed** 来自 EEP 和证据。客户端不会自行把完成的会话提升为已验证业务结果。

按钮不跳过状态。任一步拒绝都保留草稿并显示拒绝原因。

当命令声明的 `from` 状态不包含实体当前状态时，命令显示为 **状态不允许**，且不暴露决定、授权或执行按钮。状态读取自实体记录，不从页面推断。

## 7.1 命令范围

权威轨道只描述它所属的命令。其他命令的决定、授权或会话，不会被渲染成该命令的证据。

## 8. API 契约

读取：

```text
GET /auth/session
GET /auth/config
GET /v1/tenants/{tenant}/model
GET /v1/tenants/{tenant}/model-releases
GET /v1/tenants/{tenant}/model-releases/{version}
GET /v1/tenants/{tenant}/model-diff?base=&next=
GET /v1/tenants/{tenant}/entities?entity_type=
GET /v1/tenants/{tenant}/entities/{type}/{id}
GET /v1/tenants/{tenant}/workspaces/{workspace}
GET /v1/tenants/{tenant}/workspaces/{workspace}/schema
GET /v1/tenants/{tenant}/operating
GET /v1/tenants/{tenant}/operating/goals
GET /v1/tenants/{tenant}/operating/model-change-proposals
GET /v1/tenants/{tenant}/eep/sessions?entity_type=&entity_id=&limit=   governance.read | entity.read | execution.request
GET /v1/tenants/{tenant}/eep/sessions/{session}
GET /v1/tenants/{tenant}/grants?entity_type=&entity_id=&limit=        grant.issue | execution.request（无 grant.issue 时按 actor/owner 过滤）
GET /v1/tenants/{tenant}/capabilities/map
GET /v1/tenants/{tenant}/data/lineage
GET /v1/tenants/{tenant}/audit
GET /v1/tenants/{tenant}/approvals
GET /v1/tenants/{tenant}/delegations
GET /v1/tenants/{tenant}/experience/model-schema
GET /v1/tenants/{tenant}/experience/role-schemas/{entity}/{role}
```

写入：

```text
POST /v1/tenants/{tenant}/entities                              entity.write
POST /v1/tenants/{tenant}/grants                                grant.issue
POST /v1/tenants/{tenant}/grants/{grant}/revoke                 grant.issue + issuer/authorizer/owner
POST /v1/tenants/{tenant}/execute                               execution.request
POST /v1/tenants/{tenant}/eep/sessions/{session}/transition     execution.request
POST /v1/tenants/{tenant}/eep/sessions/{session}/verify         execution.verify
POST /v1/tenants/{tenant}/approvals                             governance.manage
POST /v1/tenants/{tenant}/approvals/{approval}/decide           governance.manage
POST /v1/tenants/{tenant}/operating/model-change-proposals/{id}/decide   operating.manage
POST /v1/tenants/{tenant}/operating/model-change-proposals/{id}/apply    operating.manage；只应用已批准补丁
```

客户端在 token 模式下发送 `Authorization: Bearer` 与 `X-Tenant-ID`，或在同源会话模式下使用 session cookie，并在配置存在时发送 `X-CSRF-Token`。它不调用绕过 OpenAPI 表面的内部端点。

## 9. 客户端状态规则

1. **无生产夹具。** 工作台不内置企业数据集。用于 Playwright 的本地 mock server 位于仓库外，不是生产路径。
2. **不乐观授权。** UI 可以显示 pending，但在对应服务端记录存在之前，不得显示“已授权”“已执行”或“已验证”。
3. **不静默重试。** 写失败会展示状态和消息。客户端不会用更大范围重试。
4. **不隐藏模型缺失。** `/model` 不可用时，依赖模型的动作被禁用，原因可见。
5. **不洗白注释。** 本地注释和案例决定带有可见的“案例”或“本地”标记，不能被误认为模型变更或授权。
6. **刷新等价。** 动作后显示的任何状态，除明确标注的本地注释外，都必须能通过刷新页面并重新读取 API 复现。

## 10. 视觉与交互系统

工作台使用暖纸色表面、深墨绿主色、琥珀注意色、砖红拒绝色，衬线标题与无衬线 UI。这不是装饰选择：

- 绿色标记模型有据状态与主行动；
- 琥珀标记推断、待处理或注意；
- 砖红标记拒绝、风险或失败；
- 紫色标记证据与来源；
- 蓝色标记执行会话。

布局是脊柱—画布—检查器的组合。案例脊柱持续存在；镜头画布变化；检查器按需出现，理解案例不依赖它。响应式布局保持相同语义顺序，在窄屏把六个镜头放进可横向滚动的底部轨。图表在各自区块领读；表格和列表用于下钻，而不是承担主要阅读负担。

可访问性要求：键盘焦点、可见焦点环、模态框焦点陷阱与恢复、仅图标控件的 `aria-label`、状态不能只靠颜色（状态文本始终存在），以及非必要过渡的 reduced-motion 降级。

## 11. 全量开发验收

工作台只有在下列条件全部成立时才被接受：

- 每个可见对象映射到编译模型元素或受治理的运行时记录；
- 每个动作映射到已注册命令和正确权限；
- 决定、授权、执行和验证分别可见、分别有来源；
- 每个镜头读取同一案例脊柱，并在镜头切换后存活；
- 每个可视化都有来源、空状态和失败状态；
- 刷新能复现所有非本地状态；
- 移动端没有文档级横向溢出；
- CSP 严格，页面没有内联脚本或样式；
- `go test ./web ./cmd/eoi-core` 通过；
- Playwright 交互检查在夹具服务器上通过，且该夹具在生产不可达。

## 12. 非目标

- 工作台不自行发布、激活或回滚模型发布。
- 它不自行授权、执行或验证动作。
- 它不从模型生成任意生产 HTML、JavaScript 或 SQL。
- 它不替代 Operator Console 或 CLI。
- 它不把完成的浏览器会话当作已验证业务结果。

## 13. 与原型的关系

[`prototype/web/`](../../prototype/web/) 是无依赖的视觉论证。它用示意数据演示交互语言，没有 API。它仍有设计参考价值，但不是维护中的工作台，也不是完整闭环已经实现的证据。维护中的契约是本文和 [`web/`](../../web/) 中的代码。
