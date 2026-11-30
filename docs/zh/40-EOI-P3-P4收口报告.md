# EOI P3/P4 收口报告

> 日期：2026-11-30  
> 代码：`E:\CodeHub\EOI-Core`  
> 计划：`38-EOI-P3-P4开发计划.md`  
> 差距矩阵：`37-EOI应然系统与差距矩阵.md` 的 `3.5` 收口状态  
> 范围：P4-A/B/C/D/E 与 P3-B/C/D 的当前可落地边界

## 1. 结论

P4 五批与 P3 三批均已落地可运行、可测试、可重复验证的核心实现：

- P4-A：编译器固定八阶段、EOM 九域、不可变 artifact、HMAC-SHA256 签名/验签；四份领域包全部通过。
- P4-B：`PlanFromObjective` 目标→活动→任务图、能力 provider 匹配、Outcome 实际值/偏差/护栏/归因、PostgreSQL 持久化与 API。
- P4-C：EEP Session/Event/Evidence、UnknownQueue、四类 Adapter registry、变更四眼审批与 SoD。
- P4-D：Capability Contract schema/SLA/重试/依赖、持久化与同 major 破坏性变更阻断。
- P4-E：数据事件 upsert/delete/snapshot + 序列号 + replay、字段血缘、角色 schema 字段/动作投影。
- P3-B：Prometheus + Alertmanager live 常驻，promtool/amtool 校验通过，drill 告警 firing→resolved 已真实投递。
- P3-C：审计异步导出 worker、202 返回、SHA-256、WORM 标记、最多 3 次重试。
- P3-D：SCIM Directory 与税务/退款/催收/注册规则库。

P4 门禁 `scripts/verify_p4.ps1 -SkipBuild -SkipGoTests` 返回 `ok=true`，证据 `artifacts/p4_verification.json`；P3-B 门禁 `scripts/verify_p3b.ps1 -RequireDrill` 返回 `ok=true`，证据 `artifacts/p3b_verification.json`。

## 2. P4-A：编译器八阶段与 EOM

### 2.1 交付

- `internal/kernel/eom.go`：`EOMElement/EOMLink/EnterpriseModel`，九域 `strategy_model`、`market_customer_model`、`value_proposition_model`、`business_model`、`value_creation_model`、`capability_architecture`、`operating_structure`、`governance_model`、`performance_evolution_model`。
- EOM 校验：九域非空、元素 ID/name 唯一、引用前缀合法、Links From/To 指向已声明元素、Kind 限定八种、至少一条价值图谱链接、禁止重复边。
- `internal/kernel/kernel.go`：`Package.EOM`，`Package.Validate()` 联动 EOM。
- `domainpacks/clinic_pilot.json`：`eom.clinic.pilot` 九域最小元素 + 10 条价值图谱链接。
- `internal/model/compiler.go`：固定八阶段 `parsing/type_checking/semantic_validation/dependency_analysis/policy_validation/compatibility_analysis/test_generation/packaging`；失败阶段 `failed`，后续 `skipped`；无 base 时兼容性 `skipped`。
- 编译报告 `Tests/Artifact/EOMDomains`；`packaging` 生成 canonical JSON、SHA-256、size、`application/vnd.eoi.model+json`、`immutable=true`。
- `internal/model/signing.go`：`HMACSigner/Verifier`、`CanonicalPackage`、`SignArtifact`、`VerifyArtifact`；生产可替换 KMS/HSM。
- `internal/model/all_packs_test.go`：加载四包并断言八阶段顺序、无 failed、Artifact SHA/immutable。

### 2.2 证据

`verify_p4.ps1` 的 `domainpacks_validated`：

```text
clinic_pilot 1.0.0 048f0d57d96d
equipment_maintenance 1.0.0 8962f3615aaf
sales_order 1.0.0 31a1e3241be6
service_ticket 1.0.0 953d16c68aa3
```

`go test ./internal/model -run TestAllDomainPacks -count=1` 通过。

## 3. P4-B：目标驱动经营运行时

### 3.1 交付

- `internal/operating/objective.go`：`Objective/Guardrail/CapabilityNeed/CapabilityOffer/Execution/Evidence/GuardrailResult/Attribution`。
- `PlanFromObjective(obj, offers)`：按 Needs 选择 enabled provider，质量优先、成本次之、风险再次；生成一个 Activity 与多个 Task，任务 ID `task:<objectiveID>:<capability>`，依赖映射 `task:<objectiveID>:<dep>`；无 provider 返回 `ErrObjectiveInvalid`。
- `EvaluateObjective`：任务计数 + Metric/Target/Actual/Variance/Direction；`GoalMet` 由实际值和 direction 决定，guardrail 失败阻断；生成 attribution。
- `internal/operating/operating.go`：`Task.ProviderKind`、`Outcome` 指标字段、`Plan.Objective/Executions`；旧 `Plan(goal,specs)`/`Evaluate` 兼容。
- `internal/pg/migrations/008_p4b.sql`：`operating_task.provider_kind`、`operating_outcome` 指标字段、`operating_objective`、`operating_execution`，含 RLS 与 `eoi_app` 授权。
- `internal/pg/operating_objective.go`：从 `capability_provider` 加载 offer，事务内持久化 goal/objective/activity/tasks/outcome；`SetOperatingActual` 重算并写回；`ListOperatingObjectives`。
- API：`POST /v1/tenants/{tenant}/operating/objectives/plan`、`POST /v1/tenants/{tenant}/operating/activities/{activity}/actual`，权限 `operating.manage`。

### 3.2 live 证据

- objective `verify-grow-20261130_101143`
- activity `activity:verify-grow-20261130_101143`
- tasks `task:verify-grow-20261130_101143:sales.confirm`、`task:verify-grow-20261130_101143:sales.fulfill`
- actual 1200 / target 1000 / variance 200 / `goal_met=true`

## 4. P4-C：EEP Session、证据与治理

### 4.1 交付

- `internal/eep/session.go`：`Session/Event/Evidence/AdapterResult/Adapter/AdapterRegistry/UnknownResult/UnknownQueue`。
- Adapter 四类 kind `human/agent/software/device`；重复注册/未知 kind 拒绝；UnknownQueue `Add/List/Resolve`，重复 resolve 返回 `ErrUnknownResultResolved`。
- `internal/eep/eep.go`：`Result.SessionID`；成功执行生成 4 个事件（requested/granted/running/succeeded）与 runtime_event 证据（SHA-256），Session 状态 `succeeded`。
- `internal/pg/migrations/009_p4c.sql`：`eep_session/eep_event/eep_evidence/eep_unknown_result/eep_adapter`，均启用 RLS。
- `internal/pg/service_eep.go`：事务内记录 Session/4 事件/证据；API 查询与 unknown 上报/resolve。
- API：`GET .../eep/sessions`、`GET .../sessions/{session}`、`GET/POST .../unknown-results`、`POST .../unknown-results/{unknown}/resolve`，权限 `governance.read/manage`。
- `internal/governance/change.go`：`CheckSeparation`、`ChangeRequest`、`ChangeStore`（模型变更四眼审批、重复决策拒绝）；`api.putApproval` 增加 requester=approver 的 SoD 400。

### 4.2 live 证据

- session `session:demo:verify-p4c-exec-20261130_101143`，succeeded，4 events，1 evidence。
- unknown `unknown:verify-p4c-exec-20261130_101143`，open→resolve。
- 破坏性审批冲突返回 400。

## 5. P4-D：能力契约

### 5.1 交付

- `internal/capability/contract.go`：`Contract` 含 ID/Capability/Version/InputSchema/OutputSchema/LatencyMS/Availability/MaxRetries/DependsOn/BackwardCompatible/Status；`Validate` 校验必填、semver-like、schema、SLA、重试范围。
- `CheckContractCompatibility`：检查删除输入/输出、新增 required input；同 major 破坏性变更报错，跨 major 允许 breaking；同 major 非 backward-compatible 报错。
- `capability.Definition.Contract`；`migrations/010_p4d.sql` 增加 `contract jsonb`。
- `PutCapabilityDefinition` 补全 contract ID/capability、校验、读取旧 contract 做兼容性检查；`ListCapabilityDefinitions` 读取 contract。

### 5.2 live 证据

- `sales.confirm` contract `9.0.0` 写入并持久化。
- `9.0.1` 删除 `order_id` 返回 400。

## 6. P4-E：数据与体验

### 6.1 交付

- `internal/data/events.go`：`ChangeEvent/EventLog`，支持 `upsert/delete/snapshot`、序列号、按 tenant/contract/after 查询、`Replay` 确定性回放。
- `FieldLineage` 与 `BuildFieldLineage`：connector mapping → contract 字段，标出缺失字段。
- `internal/experience/experience.go`：`RoleSchema`、`Projector.PutRoleSchema/RoleSchema`；`Project` 按角色过滤字段/动作/隐藏字段。
- API：`POST/GET .../data/events`、`GET .../data/events/replay`、`GET .../data/lineage/fields?contract=&connector=`。

### 6.2 live 证据

- event `verify-event-20261130_101143`，contract `sales_order`，replay count 1。
- sales/finance 角色 schema 单测通过，同一实体不同角色可见字段不同。

## 7. P3-B：可观测性常驻

### 7.1 交付

- `deploy/observability/alertmanager.yml`：critical 路由、eoi-core-down 抑制、本地 webhook receiver。
- `deploy/observability/prometheus.yml`：增加 `alerting.alertmanagers` 指向 `127.0.0.1:9093`。
- `scripts/start_observability.ps1`：检查二进制、渲染 target 与绝对 rule path、启动 Prometheus/Alertmanager、记录 pid、支持 `-Stop`。
- `scripts/alert_receiver.ps1`：本地 webhook 接收器，JSONL 落盘。
- `scripts/verify_p3b.ps1`：配置、promtool/amtool、dashboard JSON、drill 投递、healthz/readyz、指标、target、rules、Alertmanager status。
- `deploy/observability/README.md`：native 启动/监督、告警演练、on-call checklist。

### 7.2 live 证据

- Prometheus 3.5.0、Alertmanager 0.28.1 运行于 9090/9093；target `127.0.0.1:18100` up=1。
- `promtool check config` 通过；`promtool check rules` 5 条通过；`amtool check-config` 通过。
- drill `p3b-drill-firing` 从 firing 到 resolved，已投递 `artifacts/p3b-alert-receiver.jsonl`。
- eoi-core 从 pid 64232 重启为 64460 后，healthz/readyz 恢复，Prometheus target 仍 up=1，`verify_p3b.ps1 -RequireDrill` 再次 `ok=true`。
- `verify_p3b.ps1 -RequireDrill` 返回 `ok=true`。
- Grafana dashboard JSON 可解析（title `EOI Core · SLO`）；Grafana server 常驻导入仍待验证。

## 8. P3-C：审计异步归档

### 8.1 交付

- `internal/auditarchive/archive.go`：`Source/Artifact/Store/MemoryStore/Job/Worker`；`Enqueue` 立即返回 queued，`ProcessOne` 异步执行；JSON/CSV、SHA-256、`WORMLocked=true`、最多 3 次重试、失败终态。
- API：`POST .../audit/exports`（202）、`GET .../audit/exports`、`GET .../audit/exports/{job}`。
- `api_test.go`：异步导出 + WORM。

### 8.2 live 证据

- job `audit-export-1` succeeded，artifact `memory://audit-export-1.json`，sha256 `ab5f7a700d55a8c3ab0fe45d4b486cb18727c6d05b16d0d4deb807de55f56987`，size 11321，`worm_locked=true`，attempts 1。

## 9. P3-D：企业身份、韧性与商务

### 9.1 交付

- `internal/enterprise/scim.go`：`SCIMUser/SCIMGroup/Filter/ParseFilter/Directory`，支持 userName/externalId/active/emails 的 eq/co 过滤、PutUser/ListUsers/Deactivate/PutGroup/Group。
- `internal/billing/rules.go`：`TaxRule/CalculateTax`、`RefundPolicy/QuoteRefund`、`DunningPolicy/DunningState`、`Registration.Validate`。
- 测试：`scim_test.go`、`rules_test.go` 通过。

### 9.2 边界

- SCIM 未接 API/PostgreSQL/OIDC；HSM/PKCS#11、自动 failover/多可用区未实现；税务/退款/催收/自助注册未接真实计费链路。

## 10. 验证与测试

```powershell
cd E:\CodeHub\EOI-Core
go test ./...
go vet ./...
.\scripts\verify_p4.ps1 -SkipBuild -SkipGoTests
.\scripts\verify_p3b.ps1 -RequireDrill
```

- P4 门禁覆盖 P4-A 四包 validate、P4-B objective/actual、P4-C session/events/evidence/unknown、P4-D contract/破坏性拒绝、P4-E event/replay、P3-C archive job。
- P3-B 门禁覆盖配置语法、promtool/amtool、target、drill 投递、服务指标、Alertmanager status。

## 11. 剩余边界（不冒充完成）

1. **P4-B Execution 持久化**：`operating_execution` 表已建，尚无写入路径；Task 与 Session 未强关联。
2. **P4-C Adapter 分发**：`PG Execute` 仍直接执行确定性路径；unknown 由 API 手动上报，provider worker 未自动入队。
3. **P4-D Binding/组合/监控**：Contract 已持久化；evidence/cost/quality schema、Binding 选择理由/有效期、串并行组合、成功率/时延/成本监控未完整。
4. **P4-E 持久 CDC/角色 UI**：EventLog 为进程内内存；RoleSchema 未接 PG/UI。
5. **P3-B Grafana**：Prometheus/Alertmanager 已 live；Grafana server 常驻与 dashboard 导入未验证；webhook 为本地 receiver，不是真实 on-call relay。
6. **P3-C 持久化/WORM**：Store 为 MemoryStore，重启丢失；未接对象存储/WORM/持久队列/保留期。
7. **P3-D 外部集成**：SCIM/计费规则为库级；API/DB/OIDC/HSM/自动 failover/真实计费链路未接。
8. **G20 跨行业矩阵**：四份领域包通过；制造/零售等行业矩阵与模型变更回归套件未补。

## 12. 下一步

- P5-A 智能层：企业理解、模型草稿、经营分析、真实 LLM/外部 Tool Gateway/评估集。
- 并行收口：Execution 持久化、Adapter 分发、事件持久 CDC、角色 schema UI、Grafana 常驻、企业 IdP/HSM、计费链路。
