# EOI P8 收口报告：五步语义闭环

> 日期：2026-11-30  
> 代码：`E:\CodeHub\EOI-Core`  
> 前置：`44-EOI-P7收口报告.md`、`45-EOI理解与现有程序偏差审计.md`  
> 证据：`artifacts/p8_verification.json`、`artifacts/p8-go-test-full.log`、`artifacts/p8-go-vet.log`、`scripts/verify_p8.ps1`  
> 服务：`http://127.0.0.1:18100`，pid `64448`；`clinic` active model `clinic_pilot 1.0.1`，签名 key `local-model-key-1`

## 1. 结论

`45` 号审计提出的“如果只做五件事”，本批已全部落成代码、数据库迁移、API、定向测试与 live 验收，不是只补接口或只改文档。

- **步骤 1**：模型包现在真正承载 `rules/events/activities/orchestrations/requires`；`PG Execute` 在事务内消费规则、事件契约、scope/limits/approval/signature，失败时整笔回滚。
- **步骤 2**：编译器完成真实类型解析、语义检查、依赖检查、策略检查、结构测试执行与 HMAC 签名；发布链路把签名写入 `model_package`，加载时验签。
- **步骤 3**：Grant 具备 issuer、actor、authorizer、risk、scope、limits、approval、signature、not-before；高风险无审批直接 403，签名篡改拒绝执行。
- **步骤 4**：EEP Session 覆盖 requested/authorized/running/waiting/suspended/succeeded/failed/cancelled/rejected，补齐 requester/actor/authorizer/owner 四角色；失败与拒绝独立补记，终态不可复活。
- **步骤 5**：Objective 从 active model 推导 Capability Needs 与活动/任务图；Outcome 从 `operating_fact` 归集实际值；偏差生成模型变更建议。

Live 门禁 `scripts/verify_p8.ps1` 返回 `ok=true`：**6 步 / 24 检查**，报告 `artifacts/p8_verification.json`。全量 `go test -count=1 ./...` 通过（36 个包），`go vet ./...` 通过。

**判断：P8 把系统从“有模块外壳、语义靠调用方”推进到“模型语义进入运行时、授权与责任可追责、目标与结果同一条链”的 Kernel v1.1。它不是完整 EOI；边界见第 4 节，不能把本报告当作全系统完成声明。**

## 2. 五步改造

### 2.1 步骤 1：模型承载语义，运行时消费

新增 `internal/erl` 受限表达式引擎：

- 支持路径、字符串/数字/布尔/null、比较、`and/or/not`、`in`、`is null`、括号、列表。
- 列表 `in` 为集合交集，`actor.roles in ['manager','admin']` 能正确判断角色列表包含目标角色。
- 未知路径、类型错误返回 error；运行时调用方按 deny 处理，不静默放行。

`internal/kernel/kernel.go` 扩展：

- `Entity.Constraints`、`Command.Preconditions`。
- `Package.Rules/Events/Activities/Orchestrations/Requires`，新增 `Rule`、`EventContract`、`Activity`、`ActivityTask`、`Orchestration`。
- `Package.Validate` 增加表达式解析、规则 ID/kind/effect/引用、事件契约字段、活动依赖/任务/能力、编排引用、Goal 能力校验。

`internal/kernel/rules.go` 新增：

- `EvaluateRuntimeRules`：deny 为 true 即违规；allow/require 为 false 即违规；按 priority 降序，首个违规拒绝；求值错误一律 deny。
- `EventContractFor`：按实体与命令找事件契约。
- `RuleViolation`：携带规则 ID、消息、上下文。

`PG Execute` 已实际消费：

- 加载实体属性、组织节点模型、计算风险、校验 scope/limits/approval/signature/policy。
- 构造 `self/command/actor/grant/tenant/now/risk` 上下文，调用 `EvaluateRuntimeRules`。
- adapter 成功后校验 `EventContractFor` 的必填字段与证据要求；契约失败回滚整笔事务。
- `Request` 新增 `RequesterID/OrgNodeID/Environment/DataClasses/AmountCents`；`org_node_id` 可指向 `organization_node.model_package_id`，节点无模型时回退租户 active model。

领域包已实际承载语义：

- `sales_order.json`：`positive_order_amount` require 规则、`sales_order.confirmed` 事件契约、`order_to_cash` 活动（confirm→fulfill）、`order_to_cash_flow` 顺序编排。
- `clinic_pilot.json`：`visit_completion_goal`、`visit_amount_non_negative` 规则、`clinic.visit.confirmed` 事件契约、`visit_flow` 活动、`visit_flow_seq` 编排。

### 2.2 步骤 2：编译器真验证与签名

`internal/model/compiler.go`：

- 新增 `CompileDetailedSigned`、`CompileEvolutionSigned`，保留旧入口。
- 八阶段编译在打包阶段生成签名。
- `checkTypes` 真解析 `reference<Entity|Contract>`、`enum<a|b>`、`array<...>`；拒绝未知引用、空枚举、重复枚举、嵌套非法泛型。
- `checkSemantics` 增加规则表达式解析、活动 DAG 环检测、Goal 能力校验。
- `checkDependencies` 校验 `Requires` 的 `id@version`、重复、依赖图非空和缺失节点。
- `checkPolicies` 增加命令前置条件、AI 不得审批高风险、credential-like 扫描、R5 显式 allow 且禁止 anonymous/public。
- `generateModelTests/runModelTests` 真执行结构测试并返回 `TestResults`。

配套：

- `compiler_analysis.go` 生成真实依赖图，覆盖 entity/command/capability/goal/metric/rule/event/activity/orchestration/data_contract/workspace/agent/policy/external requires；未声明 goal metric 作为 external metric，避免领域包失败。
- `compiler_tests.go` 执行 entity/command/metric/policy/workspace/rule/event/activity/orchestration/eom 结构测试；实体状态可达性降级为不硬失败。
- `compiler_semantics_test.go` 覆盖未知 reference、重复 enum、`TestResults` 必须全 passed、`CompileDetailedSigned` 产物可用 `VerifyArtifact`。

发布与加载链路：

- `CreateModelRelease` 在配置签名器时走 `CompileDetailedSigned`，把 `signature` 写入 `model_package`。
- `loadModelVersion`、`loadModelTx` 均调用 `verifyStoredModel` 验签。
- `EOI_MODEL_SIGNING_KEY` 存在时签名；`EOI_REQUIRE_SIGNED_MODEL=1` 强制签名；旧未签名包在未强制时仍可 load。
- `TestP8SignedModelRelease` 覆盖“创建签名发布 → DB signature key/value → publish → activate → 重启 LoadActive → 篡改签名加载失败”。

### 2.3 步骤 3：Grant 真授权链

`internal/risk` 确定性分级：

- 金额 ≥ 1,000 元 R3；≥ 10,000 元 R4；≥ 100,000 元 R5。
- agent/ai +1；restricted/secret/PII/PHI/financial → R4；`requires_approval` 至少 R3。

`internal/eep` Grant 扩展：

- `IssuerID/ActorKind/AuthorizerID/RiskClass/RiskReasons/Scope/Limits/NotBefore/ApprovalID/DecisionID/PolicyVersion/DelegatedFrom/Signature/SignatureKeyID`。
- `GrantScope`：LegalEntity/OrgNodeID/Location/Resource/Purpose/DataClasses/AmountCents/Currency/Environment。
- `GrantLimits`：MaxCalls/MaxAmountCents/MaxPerCallCents/MaxDurationSec/MaxRisk。
- `ErrApproval/ErrRisk/ErrSignature/ErrSemantic/ErrEventContract/ErrSessionState`。

`grant.go`：

- HMAC-SHA256 canonical 签名/验签；canonical 排除 `Signature/Used/RevokedAt`。
- 关键修复：`ExpiresAt/NotBefore` 归一到 UTC 并截断到微秒，解决签发时 `+08:00`、DB 读出 UTC 导致的 `grant signature mismatch`。

`PG IssueGrant`：

- 加载命令、计算风险；R3+ 或 `requires_approval` 时校验审批。
- 校验审批 subject/permission，approver 必须与 requester、actor 分离。
- 策略决策带 dataClasses/environment，HMAC 签名，写入所有新列。
- `selectGrantTx` 读全列并反序列化 scope/limits/risk_reasons。
- `validateGrant` 要求 issuer 等于 actor，Actor 可不同，支持 NotBefore。
- 旧 grant 若 `IssuerID==""` 且无签名，视为 legacy 允许执行；新 grant 必须签名验签。

`PG Execute` 校验 NotBefore、scope OrgNode/Resource/DataClasses、amount limits、MaxRisk、审批、签名；结果 Accountability 带 Requester/Authorizer/Owner。API grant body 支持 `actor_id/actor_kind/issuer_id/authorizer_id/approval_id/delegated_from/scope/limits/not_before`。

### 2.4 步骤 4：EEP Session 全生命周期

`internal/eep/session.go`：

- 扩展 `RequesterID/AuthorizerID/ExecutionStatus/BusinessResult/VerificationStatus/Confidence/ErrorCode`。
- 状态：requested/authorized/running/waiting/suspended/succeeded/failed/cancelled/rejected。
- `CanTransitionSession` / `Session.Transition`；终态不可复活；事件序号递增。
- 内存 `Service.TransitionSession` 支持 wait/suspend/resume/cancel/fail/complete，校验 actor 必须是 session 的 actor/requester/owner。

PG：

- `recordEEPSessionTx` 写全部新列、四角色、生命周期事件；`EEPSessions/EEPSession` 查询新列。
- `recordFailureEEPSession` 在事务失败后用独立 `TenantTx` 补写 rejected/failed session，并从 grant_record 读 owner/authorizer。
- `TransitionEEPSession` 校验状态机与角色，更新状态/执行状态并追加事件；修复原 `INSERT ... SELECT ... GROUP BY $1,$2`，改为先查 `MAX(seq)+1` 再插入。

API：

- 新增 `POST /v1/tenants/{tenant}/eep/sessions/{session}/transition`。
- `writeAppError` 映射：`ErrApproval/ErrRisk/ErrSignature` → 403，`ErrSemantic/ErrEventContract` → 422，`ErrSessionState` → 409。

### 2.5 步骤 5：目标 → 能力 → 结果

`internal/operating/model_plan.go` 新增 `ModelBlueprint/ModelGoal/ModelActivity/ModelTask/ModelOrchestration` 与 `DeriveCapabilityNeeds`：

- 按 objective ID/Metric 找 Goal，收集 Goal 能力、所属活动、活动任务能力。
- 任务依赖转 capability 依赖；活动依赖传播到依赖活动的全部任务。
- 无匹配 goal/activity 返回错误，不静默生成空计划。

`PlanFromObjectiveWithBlueprint`：

- `Needs` 为空且提供 blueprint 时自动推导。
- 有 blueprint 活动时按模型活动生成多个 `Activity`，任务 ID 形如 `task:<objective>:<activity>:<task>`；活动依赖映射到所有前置任务。
- 无 blueprint 时保留原单活动行为。
- `Plan.Activities []Activity`，旧 `Activity` 保留首活动。

PG：

- `CreateOperatingPlanFromObjective` 会 `LoadActive` 并读取 active model 生成 blueprint；没有 active model 时，显式 Needs 仍可走旧路径。
- 持久化遍历 `plan.Activities` 写 `operating_activity` 和 `operating_task`。
- 新增 `PutOperatingFact/ListOperatingFacts/RecomputeOperatingOutcome/ProposeModelChangeFromOutcome/ListModelChangeProposals`。
- `Recompute` 从 `operating_fact` 取该 metric 最新事实，不再依赖手输 actual。
- `Propose` 根据 variance/guardrail 生成 `review_capability_capacity` / `review_target_and_guardrails` / `review_guardrail`。

API：

```text
GET|POST /v1/tenants/{tenant}/operating/facts
POST     /v1/tenants/{tenant}/operating/activities/{activity}/recompute
GET      /v1/tenants/{tenant}/operating/model-change-proposals
POST     /v1/tenants/{tenant}/operating/activities/{activity}/model-change-proposal
```

### 2.6 迁移与集成修复

- `015_p8_semantics.sql` 已应用到 55432：model signature、grant 新列、session 新列、`operating_fact`、`model_change_proposal`、RLS/grant。
- 应用前修正：`operating_fact.evidence` 与 `model_change_proposal.recommendation` 改为 text，避免代码写字符串进 jsonb 失败。
- `provider.go` 的 `enqueueProviderJobsTx` 读取 `capability_binding.selected->>'id'`：有选中 provider 时只给该 provider 建 job；无绑定时保留原有 fan-out 兼容行为。
- 移除 `compiler_analysis.go` 注释中的 domain 词 `inventory`，通过 `TestCoreContainsNoDomainVocabulary`。
- `internal/platform`、`internal/runtime` 的版本隔离测试同步清空 `Events/Activities/Orchestrations`，因为事件契约现在会校验命令引用；这是测试夹具修正，不是放宽编译器。

## 3. live 验收

环境：临时 PostgreSQL `127.0.0.1:55432`，主服务 `127.0.0.1:18100`（pid `64448`），租户 `clinic`。

### 3.1 模型发布与签名

- `clinic_pilot 1.0.1` 已创建、publish、activate；digest `933c09dd00746dc9b71192245a949e75c7ad369a57dd157a6c02ddc4402ec96d`。
- DB：`signature->>'key_id'='local-model-key-1'`，value 长度 43。
- 服务重启后 `GET /v1/tenants/clinic/model` 仍返回 `1.0.1`，证明 `loadModelVersion` 验签通过；否则启动加载会失败。
- active 从 `1.0.0` 切到 `1.0.1`，`previous_version=1.0.0`。

### 3.2 五步数据

| 步骤 | 数据/动作 | 结果 |
|---|---|---|
| 1 | 创建 `p8v-155128-good`，金额 150000 分；`p8v-155128-bad`，金额 -5 | 正常实体 `model_version=1.0.1`；坏实体可创建但执行被规则拒绝 |
| 1 | 对 bad 实体签发 R1 grant，执行 `ConfirmVisit` | 422，`model semantic violation: rule visit_amount_non_negative` |
| 2 | 查询 active model、release、DB signature | `1.0.1|local-model-key-1|43` |
| 3 | 高金额 grant 不带审批 | 403，`approval required` |
| 3 | 创建审批 `p8v-155128-approval`，签发 R3 grant，执行 | 201，signature 非空，issuer=`config-operator`，authorizer=`clinic-approver`；执行 200，状态 `confirmed` |
| 4 | 查询成功 Session | `succeeded|success|config-operator|config-operator|clinic-approver|clinic-owner` |
| 4 | 查询失败 Session | `rejected|failure|authorization_denied` |
| 4 | 对 succeeded Session 执行 cancel | 409，`invalid session state transition: succeeded -> cancelled` |
| 5 | 创建无 Needs 的 objective `p8v-155128-objective` | 推导 1 个能力 `clinic.visit`、1 个活动 `visit_flow`、2 个任务；complete 依赖 confirm |
| 5 | 写入 `visit_completion=92`，recompute | actual `92`、target `90`、variance `2`、goal_met `true` |
| 5 | 生成模型变更建议 | `review_target_and_guardrails`，variance `2` |

### 3.3 门禁

`scripts/verify_p8.ps1` 的 6 步：

1. `service_health`
2. `step1_model_runtime`
3. `step2_compiler_signature`
4. `step3_grant_authorization`
5. `step4_session_lifecycle`
6. `step5_objective_outcome`

24 项检查全部 `ok=true`，关键检查包括：

- `rule_denies_negative_amount`
- `model_signature_present`
- `high_risk_requires_approval`
- `grant_signed`
- `session_four_roles`
- `failure_session_recorded`
- `terminal_session_rejects_transition`
- `needs_derived_from_model`
- `outcome_from_fact`
- `model_change_proposed`

报告：

```json
{"ok":true,"run_id":"p8v-155128","service_pid":"64448","steps":6,"checks":24}
```

全量测试：`artifacts/p8-go-test-full.log`，36 个包 `ok` / `no test files`；`artifacts/p8-go-vet.log` 为空，`artifacts/p8-go-vet.status` 为 `GO_VET_OK`。

定向测试：

- `TestP8SemanticClosure`：审批缺口、R3 授权、四角色、篡改签名、waiting/cancelled 状态机、objective 推导、fact 归集、proposal。
- `TestP8SignedModelRelease`：签名发布、DB 签名、publish/activate、重启验签、篡改拒绝。

## 4. 仍未闭合

> P9 状态（2026-11-30）：本节记录的是 **P8 交付时**的事实，不是当前状态。P9 已把其中代码可闭合项接入主链路，10 步 / 79 检查 `ok=true`；逐项对照见 `47-EOI-P9闭环报告.md` 第 3 节。外部依赖（Rust/物理设备、HSM、真实企业 IdP、外部 on-call、生产支付凭据）与能力组合器仍保留。

| 项 | 事实 | 影响 |
|---|---|---|
| ERL 表达力 | 仍是受限子集，无函数、集合运算、时间函数 | 复杂规则需拆成多个规则或写 Handler；不能声称通用规则引擎 |
| 编译器测试 | 结构测试真实执行，但不是业务场景/迁移测试；语义检查覆盖有限 | “编译通过”比 P7 可信，仍不等于生产可发布 |
| 双重编译 | API 创建发布时先 `model.Compile`，service 再签名编译 | 浪费一次编译；两处配置若漂移会产生不一致风险 |
| 模型签名强制 | `EOI_REQUIRE_SIGNED_MODEL` 未默认开启，旧未签名包可加载 | 生产是否强制、旧包迁移策略未拍板 |
| Grant 审批深度 | 审批是记录校验，不是完整多级审批工作流；legacy 无 issuer/签名的旧 grant 可执行 | 新链路可追责，旧数据仍是旁路；转授/委托链未端到端强制 |
| Grant limits | 已有 max calls/amount/per-call/duration/risk 字段与部分校验 | 跨调用累计、并发预留、超限补偿没有专门 live 演练 |
| Session 等待/挂起 | 状态机与单元测试覆盖 wait/suspend/resume；同步 `Execute` 无法在 live 自然停在 waiting | live 只验证成功、失败、终态拒绝；异步/长事务等待路径未真实跑 |
| Session 失败审计 | 主事务失败后用独立 `TenantTx` 补记 | 补记本身失败时只剩服务日志；未接 outbox/独立审计链路 |
| 经营事实 | `operating_fact` 目前由手工 API 写入 | 未从 event/metric 自动归集；事实质量、去重、来源可信度未治理 |
| 模型变更建议 | 只生成 `proposed` 建议 | 无审批、无 apply、无回滚；不会自动改模型 |
| 能力选择 | `provider.go` 已按 Binding 选中单一 provider | 未在 P8 门禁专门验证多 provider/绑定失效场景；能力网络仍无 SLO/组合器 |
| 组织运行时 | `org_node_id` 可选择节点模型，节点无模型回退租户 active | 组织级策略/配额/身份仍未生效；不是完整多组织运行时 |
| P7 残余 | 离线 Grant/outbox/sync 内存；设备无 capabilities/密钥/Rust/物理驱动；理解/草稿内存 | 与 P8 无关，仍未闭合 |

## 5. 文档与状态

- 新建本报告 `46-EOI-P8五步收口报告.md`。
- 新建 `scripts/verify_p8.ps1`，可重复执行；模型发布已存在且 active 时跳过创建，只校验签名与 active 版本。
- `37-EOI应然系统与差距矩阵.md`：新增 `3.9 P8 收口状态`，更新 G02/G03/G04/G06/G09/G10/G15 的 P8 证据与残余；保留 `3.5/3.7/3.8` 作为历史批次基线。
- `41-EOI哲学一致性审计与P5计划.md`：追加 P8 语义闭环状态，修正“组织节点不参与运行时模型选择”的旧表述为“可按 org_node_id 选择，但组织策略/配额仍未做”。
- `README.md`：版本与主线摘要加入 P8，新增 46 号文档入口，边界改为“语义闭环 v1，残余见 46”。

## 6. 判断

P8 是一次“把语义装进主链路”的修复，而不是再铺一层模块：

- 规则不再只写在 JSON 里，执行会拒绝违规；
- 事件契约不再只是文档，adapter 成功后会被校验；
- Grant 不再只是“有字段”，而是有签名、scope、风险、审批与执行校验；
- Session 不再只是成功日志，失败与拒绝也有责任记录；
- Objective 不再要求调用方手写 TaskSpec，Outcome 不再靠手输 actual。

但必须保持清醒：**这是一条可运行、可验收的语义闭环 v1，不是完整 EOI。** 规则表达力、审批工作流、异步等待、经营事实自动归集、组织级治理、设备物理执行与能力网络智能仍是下一层。若把 P8 当成“系统已完成”，就会重复 `45` 号审计批评过的“用模块数量掩盖语义缺口”。
