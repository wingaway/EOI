# 43・EOI P6 收口报告

日期：2026-11-30

范围：审计项 M1 / M2 / M3 / M4 / M5 / M9 / M10，以及 D2 Task 执行字段删除。

结论：**P6 范围已闭合**。`scripts/verify_p6.ps1` 返回 `ok=true`，8 步 / 36 检查；全量 `go test -count=1 ./...` 与 `go vet ./...` 通过；服务、PostgreSQL、Prometheus、Alertmanager、Grafana 均 live。

## 1. 收口结论



| 项       | 完成内容                                                                                                               | live 证据                                                                                                                                               |
| ------- | ------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| M1 / D2 | Task 只保留计划字段；执行身份、尝试、结果全部归 `operating_execution`；dispatch 建 execution 并关联 provider job                             | Task 表 12 个计划列、0 个执行列；PATCH `assigned` 返回 400；PATCH 携带 `outcome` 返回 400；`execution:task-b:1` 与 `job-d7828c…` 关联                                       |
| M2      | `PG Execute` 按 actor kind 路由 `ExecutionAdapter`，human/agent/software/device 四类；adapter 在调用方事务内改状态、追加事件、返回 evidence | clinic `V-1019` 执行 `ConfirmVisit` → `confirmed`；`evidence:p6-m2-exec:adapter` 落库；session `session:clinic:p6-m2-exec`                                  |
| M3      | provider worker 终态失败自动写 unknown；execution 状态回写 failed；provider job 携带 session/execution                            | job `dead_letter`；unknown `unknown:task:task-b:1`；execution `failed` + outcome + finished\_at                                                         |
| M4      | Contract 增 evidence/cost/quality；Binding 输出并持久化选择理由、contract version、score、24h 有效期                                 | `p6.contract.test` 契约含 receipt/CNY/0.95/800ms；Binding reason `selected quality=90 cost=5 risk=low from 1 candidates`；`capability_binding` 11 行，重启后仍可读 |
| M5      | `data_change_event` 持久化 EventLog；`role_schema` 持久化并由 Full UI 管理                                                    | RoleSchema `demo/SalesOrder/finance`；data event `p6-event-1` sequence=1；重启后仍可读                                                                        |
| M9      | SCIM 2.0 Users/Groups API、filter、deactivate、PG 持久化；计费真实链路沿用既有 Stripe / 发票实现                                        | SCIM 用户 filter totalResults=1；组 `P6 Finance` 落库；删除用户后 `active=false`                                                                                  |
| M10     | Grafana 12.4.2 live、provisioning 数据源与 SLO dashboard；Alertmanager 指向 EOI relay；relay 先 journal 后可选转发                | Grafana health `12.4.2`；dashboard `eoi-core-slo` 5 panels；Prometheus 代理查询 `success`；`P6AlertmanagerRelay` 进入 `oncall-relay.jsonl`                     |

## 2. M1 / D2：Task 计划与执行分离



* `internal/operating/operating.go`：`Task` 删除 `Assignee/ProviderID/ProviderKind/Outcome/Attempts`，只保留 `ID/ActivityID/Name/Owner/Capability/DependsOn/Status/Priority/Risk/MaxAttempts/UpdatedAt`。

* `internal/operating/operating_test.go`：断言改为 plan-only，`Capability == "sales.confirm"`、`Status == "ready"`。

* `internal/pg/full.go`：


  * `UpdateOperatingTask(ctx, tenantID, taskID, status)` 只改计划状态；`assigned/running` 返回 `operating.ErrInvalid`。

  * `DispatchOperatingTask` 按历史 execution 计数生成 attempt；插入 `operating_execution`，只把 Task 置 `assigned`。

  * provider payload 带 execution\_id；provider job 写 `session_id=operating:<execution>`、`execution_id`。

* `internal/api/full.go`：PATCH handler 只接收 `status`；`internal/ui/app.js` 完成任务只发送 `{"status":"completed"}`。

* `internal/pg/migrations/012_p6.sql`：删除 `operating_task` 的五个执行列，新增 execution request 索引。

Live 结果：



* `PATCH {"status":"assigned"}` → 400，错误为 “execution state must be created through dispatch, not PATCH”。

* `PATCH {"status":"completed","outcome":"x"}` → 400 “invalid JSON body”，证明执行字段不再被接收。

* `operating_task` 实际列：`tenant_id, task_id, activity_id, name, owner, capability, depends_on, status, priority, risk, max_attempts, updated_at`。

* `operating_execution` 记录 `execution:task-b:1`，请求 `task:task-b:1`，provider `p6-http`；`provider_job` 的 session 为 `operating:execution:task-b:1`，execution 为 `execution:task-b:1`。

## 3. M2：Adapter 进入 PG Execute



* 新增 `internal/pg/execution_adapters.go`：`ExecutionAdapter` 接收调用方 `pgx.Tx`，负责事务内状态 / 属性写入、事件追加与 adapter evidence；不执行授权。

* `Service.Execute` 在 Grant、权限、策略、状态校验之后按 `req.Actor.Kind` 选择 adapter；未注册直接 `eep.ErrPolicy`。

* evidence 统一写入 `eep_evidence`；EEP session 仍由 service 记录。

Live 结果：clinic `V-1019` 经 human adapter 执行 `ConfirmVisit`，实体状态 `confirmed`；`eep_evidence` 有 `evidence:p6-m2-exec:adapter`，kind `adapter_result`；`eep_event` 计数 4。

## 4. M3：worker 终态 unknown 与 execution 回写



* `internal/provider/provider.go`：`Job` 增 `SessionID/ExecutionID`；`UnknownSink` 在终态 `failed/dead_letter` 后记录 unknown。

* `internal/pg/provider.go`：provider job 读写 session/execution；`CompleteJob` 在 execution 非空时回写状态：succeeded→completed、failed/dead\_letter→failed、retry→running，并写 outcome/finished\_at。

* `cmd/eoi-core/serve.go`：worker 注入 `UnknownSink: svc`。

Live 结果：失败 provider job `job-d7828…` 最终 `dead_letter`；unknown `unknown:task:task-b:1` 状态 `open`；`execution:task-b:1` 状态 `failed`，outcome 为 connection refused，`finished_at` 非空。

期间修复：`operating_execution` 实际没有 `updated_at` 列，`CompleteJob` SQL 曾回滚；已移除该列写入并重新 live 验证。

## 5. M4：Contract evidence/cost/quality 与 Binding



* `internal/capability/contract.go`：新增 `EvidenceRequirement`、`CostModel`、`QualitySLA`；`Validate` 校验 evidence id/kind、cost 非负与 ISO-4217、quality 范围。

* `internal/capability/capability.go`：`Binding` 增加 `ContractVersion/Score/SelectedAt/ExpiresAt`；`BuildPortfolio` 写入具体选择理由、contract version、score 与 24h 有效期。

* `013_capability_binding.sql`：新增 `capability_binding` 表，主键 tenant+capability，存 providers/selected/reason/contract\_version/score/selected\_at/expires\_at，启用 RLS 与 `tenant_isolation` 策略。

* `internal/pg/capability_bindings.go`：`SaveCapabilityBindings`（幂等 upsert）、`ListCapabilityBindings`；`FullBackend` 与方法接入 API。

* `GET /v1/tenants/{tenant}/capabilities/portfolio` 计算出 Binding 后立即落库；新增 `GET /v1/tenants/{tenant}/capabilities/bindings` 读取持久化结果。

Live 结果：`p6.contract.test` 契约 `1.0.0`，evidence `receipt`，cost `CNY fixed=100 per_call=5`，quality `min_success_rate=0.95 / max_p95_latency_ms=800 / 5m`；portfolio binding reason 为 `selected quality=90 cost=5 risk=low from 1 candidates`，expires\_at 为次日同一时刻。API 返回 11 条持久化 binding；`capability_binding` 中 demo 租户 11 行；服务重启（pid 18052→65264→57532）后仍返回同一 reason/expires\_at，证明不是内存重算。RLS 复核：`eoi_app` 绑定 `clinic` 租户后读 `capability_binding` 返回 0 行，demo 数据不泄漏。

## 6. M5：EventLog 持久化与 RoleSchema UI



* `012_p6.sql` 新增 `data_change_event`（sequence bigserial）与 `role_schema`；补充 sequence 与表权限。

* 新增 `internal/pg/data_events.go`、`internal/pg/experience.go`；API `data_events.go` 从进程内日志改为直接读写 PG，replay 基于 DB 事件重算。

* Full UI 新增 “角色视图（Role Schema）” 卡片，支持保存、刷新和列表展示。

Live 结果：RoleSchema `demo/SalesOrder/finance`，fields `amount,state`，hidden `customer_id`，actions `ConfirmOrder`；data event `p6-event-1` contract `party.v1` sequence=1，重启后仍可读。

## 7. M9：SCIM 与计费



* `012_p6.sql` 新增 `scim_user`、`scim_group`；新增 `internal/pg/scim.go`。

* API 提供 SCIM 2.0 结构的 Users/Groups：list/filter、create/update、delete（deactivate）、group upsert。

* 修复 SCIM body 的 camelCase 兼容：用户接受 `userName/externalId`；组接受 `displayName`。

Live 结果：`scim-test@example.com` filter totalResults=1；组 `scim-group-1 / P6 Finance` 落库；`scim-delete@example.com` 删除后 active=false。计费真实链路（Stripe checkout、webhook、invoice 支付 / 作废、平台发票）沿用 P4/P5 既有实现，本轮未改。

边界：SCIM 当前由平台 admin 静态 token 授权；外部 IdP 的生产凭据与 SCIM bearer token 轮换未配置。

## 8. M10：Grafana live 与 on-call relay

### Grafana



* 使用 Grafana 12.4.2 Windows amd64 包，解压到 `tools/observability/grafana/grafana-12.4.2`。

* `deploy/observability/grafana/provisioning/` 提供 Prometheus 数据源（uid `eoi-prometheus`）与 dashboard provider。

* `grafana-dashboard.json` 绑定 `eoi-prometheus`；dashboard uid `eoi-core-slo`，5 个 panel。

* live：`GET :3000/api/health` 返回 database ok /version 12.4.2；`/api/search` 返回 dashboard；`/api/datasources/proxy/uid/eoi-prometheus/api/v1/query` 返回 `success`。

### on-call relay



* 新增 `internal/oncall/relay.go`：先追加 JSONL journal（received\_at + 原始 payload），再按需转发 `TargetURL` 并加 HMAC；目标必须 https 或 loopback，journal 路径必填。

* `POST /alerts/relay` 仅允许 loopback；未配置 relay 返回 503；成功返回 202 `{"status":"journaled"}`。

* `serve.go` 创建 `oncall.NewRelay` 并传入 `api.Config.OnCall`；`deploy/observability/alertmanager.yml` 已改指向 `http://127.0.0.1:18100/alerts/relay`。

* live：向 Alertmanager 注入 `P6AlertmanagerRelay`，Alertmanager 经配置转发后，`artifacts/oncall-relay.jsonl` 出现完整 payload；`P6Verify-*` 亦成功 journal。

边界：未提供外部 on-call URL/secret，当前 relay 为 journal-only；Grafana 包为本地验收用 Windows 包，生产需按合规发行版部署。

## 9. 验收



| 门禁                        | 结果                                                   | 证据                                                              |
| ------------------------- | ---------------------------------------------------- | --------------------------------------------------------------- |
| P6 live 验收                | `ok=true`，8 步 / 36 检查                                | `artifacts/p6_verification.json`、`artifacts/p6-verify-full.log` |
| 全量 Go 测试                  | 全部 package `ok`                                      | `artifacts/p6-go-test-full.log`                                 |
| Go vet                    | 通过                                                   | `artifacts/p6-go-vet.log`                                       |
| 服务                        | `http://127.0.0.1:18100`，pid 57532，`{"status":"ok"}` | `artifacts/p6-service.pid`                                      |
| Grafana                   | `http://127.0.0.1:3000`，pid 67048                    | `artifacts/grafana.pid`、`artifacts/p3b-grafana.log`             |
| Prometheus / Alertmanager | pid 2692 / 67244                                     | `artifacts/p3b_observability_pids.json`                         |
| P6 迁移                     | `012_p6.sql`、`013_capability_binding.sql` 已应用        | 迁移日志 `migrations applied`                                       |

复验命令：



```
cd E:\CodeHub\EOI-Core
.\scripts\verify_p6.ps1
go test -count=1 ./...
go vet ./...
```

## 10. 剩余边界



* P5 的组织树、设备 Registry、跨租户能力网络仍是运行时内存态，重启丢失，尚未 PG 化 / 多实例。

* 真实 LLM 密钥、Rust Device Runtime 二进制、企业 IdP 直连、HSM、自动 failover / 跨区域多活不在本批。

* M9 外部 IdP/SCIM 凭据与 M10 外部 on-call 目标未提供。

* Grafana 本地包与进程监督为验收态，生产需纳入正式部署单元。

## 11. 主要变更文件



* `internal/operating/operating.go`、`objective.go`、`operating_test.go`

* `internal/pg/full.go`、`provider.go`、`service.go`、`execution_adapters.go`、`data_events.go`、`experience.go`、`scim.go`、`capability_bindings.go`

* `internal/pg/migrations/012_p6.sql`、`013_capability_binding.sql`

* `internal/capability/contract.go`、`capability.go`、`capability_test.go`

* `internal/provider/provider.go`、`provider_test.go`

* `internal/api/api.go`、`full.go`、`data_events.go`、`experience.go`、`scim.go`、`oncall.go`

* `internal/oncall/relay.go`、`relay_test.go`

* `internal/ui/index.html`、`app.js`

* `cmd/eoi-core/serve.go`

* `internal/pg/migrations/012_p6.sql`

* `deploy/observability/alertmanager.yml`、`README.md`、`grafana/provisioning/*`

* `scripts/start_observability.ps1`、`scripts/verify_p6.ps1`