# 32 · EOI 下一阶段实施计划（离线自足版）

> 2026-11-29。前提：**不接入外部 API、不接真实企业数据**。所有演示与验收数据必须是合成 fixture；外部系统只保留接口契约与本地 mock，不建立真实连接。
>
> 追加（2026-11-29）：PrivaGate 隐私网关与外部 LLM 以契约模拟器接入，详见 [33-EOI-隐私网关与LLM模拟接入计划.md](./33-EOI-隐私网关与LLM模拟接入计划.md)；32 号的离线门禁继续适用，模拟适配器不得发起真实外网请求。
>
> 执行结果（2026-11-29）：本计划 M1–M3 已全部落地并通过统一离线门禁，验收证据见 [34-EOI-M1-M3离线验收报告.md](./34-EOI-M1-M3离线验收报告.md)。
>
> P0/P1 追加（2026-11-29）：在离线 M1–M3 之上已完成可试点版本。P0 引入真实只读 PostgreSQL 连接器、Dex 真实 OIDC、口腔门诊 `clinic` 租户 20 条真实快照晋升闭环、模型驱动可编辑表单、八工作空间真实分化；P1 引入 Prometheus/结构化日志/Trace、keyset 分页与 600/24 负载、隔离集群 HA promote、每日备份与恢复演练、KMS 凭据加密与安全复查。统一门禁 `scripts/verify_p0_p1.ps1` **16/16 通过**，详见 [35-EOI-P0-P1试点与运营验收报告.md](./35-EOI-P0-P1试点与运营验收报告.md)。本计划中“不接真实数据/真实 IdP”的离线边界仅适用于 M1–M3，不适用于 P0/P1 的本地试点环境。
>
> P2 追加（2026-11-29）：生产运营收口已完成，增加租户暂停强制、审计 JSON/CSV 导出、OIDC 角色去重、Prometheus 告警/Grafana 面板/SLO runbook；统一门禁 `scripts/verify_p2.ps1` **10/10 通过**，详见 [36-EOI-P2生产运营收口报告.md](./36-EOI-P2生产运营收口报告.md)。

## 1. 目标

把当前“完整 EOI v1（八模块最小闭环）”推进到**离线可演示、可验收、可回归的 v2**：

- 新环境一条命令完成迁移、种子、启动与验收；
- 八类工作空间都有真实可操作页面，不再只是总览表格；
- 模型、经营、能力、数据、Agent、治理六个控制面各有至少一条端到端用户流程；
- 三个差异领域包跑同一套完整 EOI 验收，核心零改动；
- 全程不依赖第三方服务、真实账号、真实业务数据或外网。

当前基线：100 个 Go 测试函数、106 个 pass 事件、0 失败；`sales_order@1.2.0` 已激活八类工作空间；PostgreSQL 17 迁移与 Full EOI 集成测试通过。

## 2. 非目标

本阶段明确不做：

- 真实 OIDC IdP、Stripe live、真实 ERP/WMS/CRM/PSP/设备连接；
- 真实 LLM、外部 Tool Gateway、外部向量库或外部 Agent 平台；
- 真实客户数据导入、生产数据迁移、跨租户数据合并；
- 直接 PKCS#11/HSM、自动选主、跨区域多活；
- 为单一行业写死页面、字段或流程。

这些能力只保留接口、错误语义与本地 fake，不进入本轮验收路径。

## 3. 三个里程碑

| 里程碑 | 周期建议 | 主题 | 退出条件 |
|---|---|---|---|
| M1 离线演示闭环 | 1 周 | 一条命令起 demo，八工作空间可操作，UI E2E 固化 | 新库一条命令完成 seed + 启动；八页可点、可查、可执行；E2E 0 失败 |
| M2 内核深度补齐 | 2 周 | 模型编译器、体验 Schema、治理 PAP/PEP、Agent Sandbox、能力组合、数据质量 | 六控制面各有一条端到端流程；无外网调用 |
| M3 离线韧性验收 | 1 周 | RLS、迁移回放/回滚、备份恢复、race/fuzz、三领域包验收 | 一键离线验收 0 失败；三包零核心改动；文档与截图同步 |

M1 必须先做，否则后续每个模块都会被手工 seed 和不可重复 demo 拖住。M2 可按模块并行，但同一时间最多两条工作流，避免半成品堆积。M3 只收口，不再加新功能。

## 4. M1 · 离线演示闭环（P0）

### 4.1 可重复 demo

- 新增 `demo-reset`（CLI 或脚本）：清空 demo 租户的 Full EOI 数据，重建 `1.2.0` 八工作空间模型、能力、契约、连接器、Agent、策略、风险、信任、经营任务与一条 Agent Run。
- 所有 seed 走同一套领域包与 fixture 文件，不依赖手工 HTTP 调用；重复执行结果一致。
- 修复 demo RBAC：给 `admin` 补 `data.read` 等 Full EOI 角色权限；Data Access 演示必须出现 `allowed=true` 与 `allowed=false` 两个可解释案例。
- 去掉“用 `/healthz` 冒充业务数据”的临时契约；改用本地 fixture JSON，字段与映射严格匹配。
- `CreateProvider` 在无 KMS 时返回明确 503/配置错误，不再 500；本地 KMS 作为 demo 默认。

### 4.2 八工作空间页面

- 八张工作空间卡可点击进入独立页面，而不是只有一张总览表。
- 每页至少具备：对象列表、详情字段、角色可见动作、执行结果、审计入口。
- 页面由模型包 `workspace.kind + fields + actions` 驱动；禁止在前端写死行业字段。
- Executive 看目标/结果/风险；Manager 看活动/任务/阻塞；Employee 看个人待办与动作；Agent 看 Run/提案；Capability 看地图/缺口；Model Studio 看包/发布/diff；Operations 看连接器/同步/作业；Governance 看策略/审批/风险/信任。

### 4.3 UI E2E

- 把当前临时截图脚本固化为仓库内 `scripts/ui_full_e2e.mjs`，只连本地 `127.0.0.1`。
- 覆盖：连接 → 八页导航 → 模型发布/回滚 → 经营任务完成/派发 → 能力地图 → 数据同步/访问 → Agent Run → Policy 决策 → 截图。
- 断言关键文本与状态，不只截图；失败时输出 DOM 片段与请求日志。
- 产物：`artifacts/ui-console-full.png` 与八页截图，作为离线验收证据。

### 4.4 M1 退出验收

- 空库执行 `migrate + demo-reset + serve`，5 分钟内得到可操作 demo。
- `scripts/ui_full_e2e.mjs` 0 失败；八页均有截图与断言。
- Full EOI 全部路由 smoke 200/预期 4xx；无 500。
- 文档记录一条命令与新截图。

## 5. M2 · 内核深度补齐（P1）

### 5.1 模型编译器 v2

- 把当前“校验 + 摘要”扩展为可解释的编译阶段：类型、引用、状态机、依赖、策略、兼容性、fixture、打包。
- 增加模型包 `schema_version` 与兼容性规则；不兼容变更必须阻断发布。
- diff 增加字段级、命令级、策略级明细；impact 给出受影响 workspace/action/provider/data contract 闭包。
- Model Studio 页面支持“载入包 JSON → 校验 → 预览 diff → 保存草稿 → 发布/灰度/回滚”。
- 验收：非法包在 API 层 400；兼容性冲突 409；diff/impact 有 golden test。

### 5.2 体验 Schema v2

- `Workspace` 从 `fields + actions` 扩展为 `sections`：列表、详情、表单、指标卡、操作区。
- 每个 section 只允许通用 widget：table、detail、form、metric、timeline、action-list。
- 角色裁剪在投影层完成；同一实体在不同工作空间展示不同字段与动作。
- 验收：只改领域包即可新增一个工作空间页面；前端不改代码。

### 5.3 治理 PAP/PEP 补全

- PAP：策略创建/编辑/停用 API 与 UI；策略 dry-run，输入 actor/resource/risk/trust 返回解释。
- PEP：除 `IssueGrant`、`Execute` 外，把 Workspace 动作、任务派发、Agent 工具调用、数据访问纳入统一决策。
- 审批队列：提案/高风险动作进入待审，批准/拒绝留审计；拒绝原因可查询。
- 验收：同一动作在 allow/deny/缺策略三种情况下结果可预测；每个决策有 policy_id、reason、resource。

### 5.4 Agent Runtime 与本地 Tool Gateway

- 保持确定性，不接真实 LLM；新增本地工具注册表：`lookup`、`summarize`、`validate` 等纯本地工具。
- Tool Gateway：工具白名单、参数 schema、超时、预算、步数、输出上限、沙箱禁止网络与文件越界。
- Run 支持重放：相同输入产生相同步骤与结果；失败可标记、可重试、可取消。
- Agent 提案 UI：提案列表、依据、影响、批准后经 Grant 执行。
- 验收：越权工具、超预算、超步数、超时、非法参数全部拒绝；正常工具调用可复现。

### 5.5 能力网络 v2

- Capability Manifest：输入/输出、风险、SLA、成本、环境、依赖。
- Binding：能力需求到 Provider 的绑定/解绑/优先级；本地 Provider 健康检查。
- Portfolio / Strategy 视图：覆盖率、缺口、重复供给、单点依赖、投资建议。
- 验收：一个目标可拆成两个能力需求并匹配不同 Provider；缺口与单点依赖可解释。

### 5.6 数据与集成 v2

- 契约兼容性检查：新增必填字段、类型变更、分类降级必须阻断。
- 本地 fixture Connector：只读本地 JSON，不发起外网请求；支持字段映射、缺失字段、类型转换。
- 数据质量：必填、唯一、范围、枚举、引用完整性；同步失败可重试并留错误。
- Lineage：contract → connector → sync run → entity/field 的可追溯链。
- Access：用途、字段、分类、脱敏规则；默认拒绝，授权可解释。
- 验收：坏 fixture 被质量门禁拦截；同一契约两个 Connector 输出一致。

### 5.7 M2 退出验收

- 六个控制面各一条端到端测试：Model Studio、Operating、Capability、Data、Agent、Governance。
- 全程仅本地进程与 `httptest`/本地 fixture；测试中断言无外网依赖。
- `go test ./...` 与 OpenAPI lint 通过；文档补模块级流程。

## 6. M3 · 离线韧性验收（P1）

- RLS：对 006 新增表逐表验证跨租户读写拒绝；补自动化矩阵，不靠人工。
- 迁移：空库全量 replay、重复 replay、失败回滚/前向修复；新增表必须有索引与约束。
- 备份恢复：覆盖 Full EOI 表，恢复后跑同一套 smoke。
- 长稳：本地循环执行 1 小时，观察连接、内存、goroutine、错误率。
- 质量门禁：`go vet`、`go test`、Linux `go test -race`、OpenAPI lint、UI E2E、三领域包验收一条命令可跑。
- 三领域包：`sales_order`、`service_ticket`、`equipment_maintenance` 都启用八工作空间、能力、契约、Agent、策略的最小配置；核心零改动。
- 文档：更新 31 号报告、README、`verification.json`、截图与已知边界。

## 7. 统一验收门禁

建议固化为 `scripts/verify_offline.ps1`（Windows）与 CI 对应步骤：

```powershell
go vet ./...
go test ./... -count=1
npx --yes @redocly/cli@1.34.5 lint api/openapi.yaml
go run ./cmd/eoi-core migrate -dsn $env:EOI_PG_OWNER_DSN
go run ./cmd/eoi-core demo-reset
node scripts/ui_full_e2e.mjs http://127.0.0.1:18100
go test ./internal/acceptance -count=1
```

门禁要求：

- 0 失败、0 未预期 500；
- 无外网请求；外部适配器仅编译期接口；
- 三领域包核心零改动；
- 截图与 `verification.json` 由脚本自动更新；
- 失败时保留日志、DOM 快照与数据库状态。

## 8. 风险与控制

| 风险 | 控制 |
|---|---|
| 八页 UI 变成八套硬编码 | 只允许通用 widget + 模型包配置；新增行业字段必须走包 |
| Agent 沙箱做成“假白名单” | 工具参数 schema、超时、输出上限、网络禁用、审计五件套一起验收 |
| 治理策略只做 API 不做 PEP | 每个受控动作必须列出 PEP 位置与测试用例 |
| demo 数据再次漂移 | 只允许 `demo-reset` 写 demo；禁止手工改库作为验收依据 |
| 范围膨胀到真实集成 | 外部项只留接口与 fake；本轮验收明确禁止外网 |
| 只测 happy path | 每个模块至少一组拒绝/失败/重试用例 |

## 9. 建议顺序

1. 先做 M1 的 demo-reset、RBAC、八页导航与 UI E2E——把“可演示”变成可重复。
2. 并行推进 M2 的模型编译器与体验 Schema；这两项决定后续页面是否还要改前端。
3. 再做治理 PAP/PEP 与 Agent 本地 Tool Gateway；这两项决定“AI 不越权”的验收。
4. 最后做能力 v2、数据 v2 与 M3 韧性验收；避免在基础 Schema 未稳时反复改测试。

建议第一刀：**M1 + 模型编译器 v2**。前者让演示可重复，后者让后续所有模块不再靠手写 JSON 试错。
