# EOI P9 收口报告：把 P8 残余接进主链路

> 日期：2026-11-30  
> 代码：`E:\CodeHub\EOI-Core`  
> 前置：`46-EOI-P8五步收口报告.md` 第 4 节“仍未闭合”  
> 证据：`artifacts/p9_verification.json`（run `p9v-190707`，10 步 / 79 检查，`ok=true`）、`scripts/verify_p9.ps1`、`artifacts/p9-go-test-full.log`、`artifacts/p9-go-vet.log`  
> 服务：`http://127.0.0.1:18100`，pid `16092`；`clinic_pilot 1.0.1` 与 `demo 1.2.1` 均为签名 active，key `local-model-key-1`

## 1. 结论

P9 不再新增模块壳，而是把 `46` 第 4 节列出的代码可闭合项逐条接进运行时、事务、API 与 live 门禁：

- **ERL、编译器、签名**：表达式支持算术/函数/时间，未知函数在编译期拒绝；模型发布只编译一次；严格签名模式下激活与回滚先验签再改数据。
- **Grant**：多审批、不同审批人、转授链、累计金额上限、父链扣减、legacy 默认拒绝；执行事务对 grant 行加锁后再校验与递增，失败整笔回滚，等价于原子预留。
- **Session**：异步任务持久化、租约领取、重试、终态失败审计；异步成功路径补齐 `requested → authorized → running → succeeded`，不再跳状态。
- **经营事实**：metric binding 在 `Execute` 成功事务内自动写 `operating_fact`，按 event/command 匹配、按 request_id 去重。
- **模型变更**：proposal 有 decide/apply/rollback，apply 改 `operating_objective.target` 并写 `model_draft` 快照，rollback 恢复上一目标。
- **Provider SLO**：HTTP 调用写成功/失败与延迟；入队按最近 10 次健康度选 provider，不健康时回退最健康者；新增 SLO 查询 API。
- **组织策略/配额**：策略持久化并在同步/异步执行前检查 capability、permission、environment、data class、单次金额、当日调用数与并发 session。
- **设备离线**：capabilities/challenge 落库；离线授权、outbox、sync、ack、结果回写与 cursor 均在 PG。
- **企业理解/草稿**：`enterprise_understanding`、`model_draft` 写穿 PG，API 内存未命中时读库。
- **失败审计兜底**：数据库补记失败时追加本地 JSONL spool，后台每 30 秒重放，成功后清除。

Live 门禁：`scripts/verify_p9.ps1` **10 步 / 79 检查全部通过**，报告 `artifacts/p9_verification.json`；全量 `go test ./... -count=1` 与 `go vet ./...` 通过。  
**判断：`46` 第 4 节中可由本机代码闭合的项已全部闭合；没有用“新增 API/新增表”替代主链路消费。仍保留的是外部依赖与明确不在本批的能力组合器/物理运行时。**

## 2. 逐项闭合

### 2.1 ERL、编译器与严格签名

- `internal/erl/erl.go`：新增 `+ - * / %`、一元负号、函数调用；白名单 `len/size/lower/upper/contains/has/starts_with/ends_with/abs/round/min/max/coalesce/now/today/days_between`；`Validate` 递归检查未知函数与参数个数；`days_between` 按 UTC。
- `internal/erl/erl_test.go`：覆盖算术、集合、时间、未知函数负例。
- `internal/api/full.go`：创建 release 时删除重复 `model.Compile`，只做兼容性检查；编译与签名统一由 `CreateModelRelease` 执行一次。
- `internal/pg/full.go`：`ActivateModelRelease` 在任何写入前用 `loadModelVersion` 验签；`RollbackModelRelease` 先验证 previous 目标，再改数据。严格模式下未签名包不会先写成 active 再报错。
- `internal/model/model.go`：新增 `ErrSignature`；缺失签名、验签失败统一映射 403。

### 2.2 Grant：多审批、委托链、累计限额

- `internal/eep/eep.go`：`GrantLimits.MaxTotalAmountCents`；`Grant` 增加 `UsedAmountCents/ApprovalIDs/RequiredApprovals/DelegationDepth`；canonical 清零 `UsedAmountCents`。
- `internal/pg/service.go`：
  - `IssueGrant` 支持 `ApprovalIDs/RequiredApprovals`，`requireApprovalsTx` 要求数量足够、审批人不同、审批人 ≠ actor/issuer/owner；`AuthorizerID` 不再在函数开头提前默认成 actor。
  - `validateDelegationTx` / `delegationParentsTx` 校验父 grant 的 actor/issuer、capability/permission/entity、expiry、风险、额度上限、父调用次数与累计金额，链深最多 8。
  - `Execute` 在 `selectGrantTx`（`FOR UPDATE`）后检查 `MaxTotalAmountCents`；成功后同时递增子/父 grant 的 `used` 与 `used_amount_cents`。失败回滚整笔事务，因此不会留下“已扣减但未执行”的残量。
  - 新增 `allowLegacyGrants`，默认 false；无 issuer/无签名旧 grant 默认拒绝，仅 `EOI_ALLOW_LEGACY_GRANTS=1` 放行。
- API `internal/api/api.go` 接受 `approval_ids`、`required_approvals`，保留 `approval_id` 兼容。

### 2.3 Session 异步、重试与失败审计

- `internal/pg/async.go`：`SubmitAsyncExecution` 同事务写 `eep_async_job` 与预建 `eep_session`；`ClaimAsyncJobs` 按租户 `FOR UPDATE SKIP LOCKED` 领取 queued 或租约过期的 running；`RunAsyncJob` 调既有 `Execute`，失败按 attempts 重试，第 3 次置 failed 并写 `eep_failure_audit`；成功清租约并标记 audit `recovered=true`。
- 预建 session 状态为 `requested`（`wait_reason=queued`），成功路径按 `requested → authorized → running → succeeded` 追加事件；失败为 `rejected|denied` 或 `failed`。
- API：`POST/GET /v1/tenants/{tenant}/eep/async`、`GET .../eep/async/{job}`。
- Worker：`-eep-async-worker` / `EOI_EEP_ASYNC_WORKER` 默认 true，`-eep-async-interval` / `EOI_EEP_ASYNC_INTERVAL` 默认 2s。
- `internal/pg/failure_spool.go`：失败审计事务写不进 DB 时追加 `artifacts/failure-spool.jsonl`；`StartFailureSpoolReplay` 启动即重放、之后每 30 秒重试；成功记录从 spool 删除。`TestFailureSpoolAppendAndEmptyReplay` 覆盖持久化格式与空 spool 重放。

### 2.4 经营事实自动归集

- `internal/operating/operating.go`：新增 `MetricBinding`。
- `internal/pg/operating_binding.go`：`PutOperatingMetricBinding` / `ListOperatingMetricBindings`；`recordAutomaticFactsTx` 在 `Execute` 成功事务内按 `event_type` 匹配 `req.Command`、`EntityType.Command`、`EntityType.To`、`*`，支持 `latest/count/sum`；`event_id=requestID` 去重；`automatic=true`、`source=runtime`。
- API：`GET/POST /v1/tenants/{tenant}/operating/metric-bindings`。

### 2.5 模型变更决策、apply、rollback

- `operating.ModelChangeProposal` 增加 `Decision/DecidedBy/DecidedAt/AppliedVersion/Details`。
- `internal/pg/model_change.go`：`DecideModelChangeProposal`、`ApplyModelChangeProposal`、`RollbackModelChangeProposal`。
  - apply 只对 approved；锁 `operating_objective`，从 patch `target` 或推荐值算新 target；更新 objective target；把 previous/applied target、objective_id、actor、时间写入 details；写 `model_draft(kind=objective_target_change, status=applied)`；proposal 置 applied 与 `applied_version=objective:<id>:<ts>`。
  - rollback 恢复 previous target，draft/proposal 置 rolled_back。
- API：`POST .../model-change-proposals/{proposal}/decide|apply|rollback`；apply body 为 `{"patch":{"target":...}}`。

### 2.6 Provider SLO 与回退

- `internal/provider/provider.go`：`Worker` 支持可选 `MetricSink`，HTTP 调用记录成功/失败与 latency。
- `internal/pg/provider.go`：`RecordProviderMetric`、`providerHealthTx`；`enqueueProviderJobsTx` 只选一个 provider，最近 10 次成功率 + 延迟 `>=0.5` 的 selected 优先，否则回退最健康 provider。
- `serve.go` 给 provider worker 设置 `MetricSink: svc`。
- `ProviderSLORow` / `Service.ProviderSLO` 聚合 calls/successes/success_rate/avg_latency/health/last_observed；API `GET /v1/tenants/{tenant}/providers/slo`，权限 `capability.network.read`。

### 2.7 组织策略与配额

- `organization.Policy` 增加 `allowed_capabilities/denied_permissions/max_concurrent_sessions/max_daily_calls/max_amount_cents/allowed_data_classes/environments`。
- `internal/pg/org_policy.go`：策略持久化并校验节点存在；`checkOrganizationPolicyTx` 检查 capability 白名单、permission 黑名单、environment、data class、单次金额、按 `eep_session.request_payload->>'OrgNodeID'` 的当日调用数、并发 session 数。
- `Execute` 在 policy 决策前调用；`SubmitAsyncExecution` 预建 session 前调用。
- API：`GET/POST /v1/tenants/{tenant}/organizations/{node}/policy`。

### 2.8 设备 capabilities/challenge 与离线持久化

- `device.Device` 增加 `Capabilities/Challenge/ChallengeAt`；`RegisterDevice` 写库并在注册时生成随机 challenge；`getDeviceTx/listDevicesTx` 读取新列。
- `internal/pg/device_offline.go`：`IssueDeviceOfflineGrant` / `DeviceOfflineGrants` / `RevokeDeviceOfflineGrant`；`AppendDeviceOutbox` 按 `device_sync_state.cursor` 分配 seq；`SyncDevice` 同事务返回 confirmed grants + pending/retry outbox + cursor，并把设备上报 `LocalResult` 逐条写为 delivered 的 `result` 行；`AckDeviceOutbox` 支持 delivered/retry；`DeviceOfflineState` 提供 pending 计数。
- API：P5 离线授权/撤销写 PG；`offline/sync` 有 store 时走 `SyncDevice`；新增 `POST /devices/{device}/outbox`、`GET /devices/{device}/offline/state`。

### 2.9 企业理解与模型草稿持久化

- `internal/pg/understanding_store.go`：`SaveUnderstanding/GetUnderstanding/ListUnderstandings` 写 `enterprise_understanding`；`SaveModelDraft/GetModelDraft/ListModelDrafts` 写 `model_draft`。
- P5 API 新增可选 `P5IntelligenceStore`；`p5Understand` 写穿 PG，`p5Understanding`/`p5Draft`/`p5Drafts`/`p5DraftGet` 内存未命中时读 PG；草稿创建后写 PG。

### 2.10 迁移与安全配置

- `internal/pg/migrations/016_p9_closure.sql` 已应用：新增 grant/session/device/operating_fact/model_change 列；新表 `operating_metric_binding/eep_async_job/eep_failure_audit/provider_metric/organization_policy/device_offline_grant/device_outbox/device_sync_state/enterprise_understanding/model_draft`，全部 RLS + 授权 `eoi_app`。
- `deploy/local-pilot.env` 设 `EOI_REQUIRE_SIGNED_MODEL=1`；`demo 1.2.1` 由原 `1.2.0` 包 bump 并签名，`clinic 1.0.1` 保持签名 active；`clinic 1.0.0` 仍是未签名 previous，严格模式回滚会被 403 拒绝。

## 3. 对 `46` 第 4 节的闭合对照

| `46` 项 | P9 结果 | 证据 |
|---|---|---|
| ERL 表达力 | 已补算术/函数/时间；仍受白名单约束，不是通用脚本引擎 | `erl_test.go`、step1 `erl_functions_and_validation_tests` |
| 编译器测试 | 复合类型/语义/依赖/策略/结构测试已真实执行；仍非业务场景/迁移测试 | step1、全量 `go test` |
| 双重编译 | 已删除 API 侧重复编译，只保留 service 一次 | `internal/api/full.go`、`compile_*` 检查 |
| 模型签名强制 | 已默认严格；激活/回滚先验签 | step1 `strict_signature_*` |
| Grant 审批/委托/legacy | 多审批、委托链、累计限额、legacy 默认拒绝 | step2、step4 |
| Grant 并发/补偿 | `FOR UPDATE` 串行化 + 单事务扣减/回滚，无跨事务预留残量 | step4 `delegation_parent_child_counters` |
| Session 等待/挂起 | 异步队列、租约、重试、终态；同步路径仍不能自然停在 waiting | step5 |
| Session 失败审计 | `eep_failure_audit` + 本地 spool + 30s 重放 | step5、`TestFailureSpoolAppendAndEmptyReplay` |
| 经营事实 | metric binding 自动归集、去重、来源 runtime | step3 |
| 模型变更 | decide/apply/rollback 真实改 objective target 与 draft | step6 |
| 能力选择 | Provider SLO + 健康回退；未做多能力组合器 | step8 |
| 组织运行时 | 组织策略/配额在同步/异步执行前生效 | step7 |
| P7 残余 | 设备 capabilities/challenge、离线授权/outbox/sync 已 PG 化；理解/草稿已 PG 化 | step9、step10 |

## 4. live 验收

`scripts/verify_p9.ps1` 的 10 步：

1. `step1_signature_and_erl`
2. `step2_grant_multi_approval`
3. `step3_automatic_fact`
4. `step4_grant_delegation_cumulative`
5. `step5_async_session`
6. `step6_model_change_apply_rollback`
7. `step7_organization_policy`
8. `step8_provider_slo`
9. `step9_device_offline_persistence`
10. `step10_understanding_draft_persistence`

关键结果：

- 严格签名：`clinic 1.0.1 / demo 1.2.1` 均为 `key_id=local-model-key-1`；临时把未签名 `clinic 1.0.0` 标 published 后 activate 返回 403，active 仍是 `1.0.1`。
- 多审批：2 个审批签发成功；只给 1 个返回 403；authorizer 为 `clinic-approver-a`；执行后 `approval_ids=2/2`。
- 自动事实：绑定 `ClinicVisit.ConfirmVisit` 后一次执行生成 `1|runtime|true|requestID`，同一 metric 仅 1 条。
- 委托累计：子 grant 执行 2 次累计 200000；第 3 次 300000 超过父 `max_total_amount_cents=250000` 返回 403；父/子计数均为 `2|200000`。
- 异步：成功 job `succeeded/attempts=1`，session `succeeded|success|4`；失败 job 强制第三次尝试后 `failed/attempts=4`，audit `failed|authorization_denied|true`，session `rejected|denied`。
- 模型变更：objective target `100 → 80 → 100`；apply 后 draft `applied`，rollback 后 `rolled_back`；未审批 apply 返回 409。
- 组织配额：`max_daily_calls=1` 时第一次 200，第二次 403 `daily call quota 1 exhausted`。
- Provider SLO：插入 10 条指标（6 成功/4 失败/100ms），API 返回 `calls=10/successes=6/health=0.6`。
- 设备离线：register 带 `capabilities/challenge`，trust，offline grant，execute ack，sync `confirmed_grants`，outbox `delivered|result`，`pending=0`。
- 理解/草稿：understand 写后读回，draft 写后读回，DB 两表各 1 行。

报告摘要：

```json
{"run_id":"p9v-190707","ok":true,"steps":10,"checks":79}
```

全量测试：`artifacts/p9-go-test-full.log`，`go test ./... -count=1` 退出 0；`artifacts/p9-go-vet.log` 为空，`artifacts/p9-go-vet.status` 为 `GO_VET_OK`。

## 5. 仍然不闭合的边界

这些不是本机代码能独立闭合的项，不应被 79 项检查掩盖：

- **Rust Device Runtime / 物理设备驱动**：本机无 `rustc`/`cargo`，无物理设备；当前设备链路是 PG 协议演练，不是现场执行。
- **HSM / 生产 KMS**：当前模型与 grant 用 HMAC 本地密钥；HSM 签名、密钥轮换、托管 KMS 未接。
- **真实企业 IdP**：本机 Dex 是本地 OIDC；企业 IdP 直连、SCIM 同步、跨组织身份未做。
- **外部 on-call / 生产支付凭据**：无外部 on-call URL/secret、无 Stripe 生产密钥；本地 relay/journal 可用。
- **能力组合器**：Provider 级 SLO 与回退已做，但多能力组合、跨 provider 组合契约、成本/质量联合优化未做。
- **物理离线设备密钥挑战验签**：已生成并持久化 challenge，但设备侧签名验证与 Rust 运行时未接。

## 6. 文档与状态

- 新建本报告 `47-EOI-P9闭环报告.md`。
- 新建 `scripts/verify_p9.ps1`，10 步 / 79 检查，可重复执行；`-OnlyStep stepN` 可单步跑。
- `46-EOI-P8五步收口报告.md` 第 4 节保留 P8 时事实，并加 P9 闭合标注。
- `37-EOI应然系统与差距矩阵.md` 追加 `3.10 P9 收口状态`。
- `41-EOI哲学一致性审计与P5计划.md` 追加 P9 边界更新。
- `README.md` 主线摘要与文档入口加入 P9。

## 7. 判断

P9 的价值不是“又多了几张表”，而是把 P8 留下的旁路改成主链路：

- 异步 Session 不再只停在同步成功日志，失败也会终态化并留审计；
- Grant 不再只是单次字段校验，审批、转授、累计额度与 legacy 旁路都有明确行为；
- 经营事实不再靠手工 API，执行成功即按绑定归集；
- 模型变更不再只生成建议，能审批、应用、回滚；
- 组织策略、Provider 健康、设备离线、理解/草稿都不再只存在内存或查询接口。

但必须保持清醒：**P9 是“P8 残余的代码闭环”，不是完整 EOI 的完成声明。** 外部身份、HSM、物理设备、能力组合器仍是下一层；把 79 项检查当成全系统完成，会重复 `45` 号审计批评过的“用模块数量掩盖语义缺口”。
