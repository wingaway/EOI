# 31 · EOI Core 执行报告

> 2026-11-30。Phase 0–8 行业无关内核已完成；商业基线与**完整 EOI v1（八模块最小闭环）**均已落地。
>
> 后续更新（2026-11-29）：M1–M3 已一次性收口，测试基线当时为 **44 个测试文件**，统一门禁 `scripts/verify_offline.ps1` 11/11 通过。P2 时全量复算为 45 个文件 / 115 个 Go 测试函数。最终结果以 [34-EOI-M1-M3离线验收报告.md](./34-EOI-M1-M3离线验收报告.md) 为准。
>
> 再更新（2026-11-30）：P2 生产运营收口已完成，统一门禁 `scripts/verify_p2.ps1` **10/10 通过**；P3-A 租户状态缓存与双实例传播已完成，`scripts/verify_p3a.ps1` **7/7 通过**。当时测试基线为 **46 个测试文件 / 125 个 Go 测试函数**。
>
> 最新更新（2026-11-30）：P4-A/B/C/D/E 与 P3-B/C/D 已落地核心；P4 门禁 `scripts/verify_p4.ps1` 返回 `ok=true`，P3-B 门禁 `scripts/verify_p3b.ps1 -RequireDrill` 返回 `ok=true`。测试文件/函数数随新增测试增长，不再引用 46/125 作为当前值，以 `go test ./...` 实际结果为准。证据与剩余边界见 [40-EOI-P3-P4收口报告.md](./40-EOI-P3-P4收口报告.md)。

## 结果

`E:\CodeHub\EOI-Core` 当前状态：

- 34 条先写测试用例，覆盖 P0–P8；
- 125 个 Go 测试函数、46 个测试文件（P2/P3-A 时点基线），`go test ./...` 全部通过、0 失败；`go vet ./...` 通过；P4/P3-B–D 新增测试后未重新汇总固定计数，以实际命令为准；
- OpenAPI 3.1 契约通过 Redocly 校验，已覆盖商业基线与完整 EOI 路由；
- 三份初始差异领域包 `sales_order`、`service_ticket`、`equipment_maintenance` 由同一套核心执行；P0 试点新增 `clinic_pilot`，现共四份；
- 真实 PostgreSQL 17 集成测试通过：模型、实体、Grant、幂等执行、事件哈希链、审计链、跨租户拒绝；
- 从空数据库执行 `migrate` + `provision` + 集成测试通过；
- OIDC 授权码 + PKCE + state/nonce 登录、session/CSRF、API Key 已通过 mock IdP 全流程测试；P0/P1 又用本地 Dex 完成真实授权码浏览器登录与 clinic 租户会话；
- 商业控制面：套餐、租户订阅、quota 原子预扣、账单/用量/发票、平台租户/套餐/状态/发票/Provider 作业 API 与 UI 已完成；发票支持 Stripe Checkout 在线支付与签名 Webhook；
- KMS：本地 AES-256-GCM、Vault Transit、AWS KMS SigV4 加解密与轮换测试通过；
- Provider：PostgreSQL outbox、claim、HMAC、幂等、指数退避、终态失败 `dead_letter`、端到端投递测试通过；
- 分布式限流：PostgreSQL 共享令牌桶跨实例测试通过，数据库故障回退本地桶；
- 原生部署：systemd、nginx、Windows 服务脚本；无 Dockerfile/Compose；
- HA/PITR：单主一流复制 standby、WAL 归档、promote、base backup、PITR restore 脚本；本机 PostgreSQL 17 完成实际演练；
- 无头 Chrome UI 冒烟通过：执行 ConfirmOrder、审计、账单/用量、平台运营截图；新增“完整 EOI”控制台截图；
- 完整 EOI v1：模型发布/灰度/激活/回滚、经营运行时、能力地图、数据契约/连接器/同步/访问、Agent Runtime、策略/风险/信任/审批/委派、八类工作空间全部有持久化、HTTP API、UI 与真实 PostgreSQL 集成测试。

## Phase 对照

| Phase | 结果 | 代码 |
|---|---|---|
| P0 冻结与解耦 | C2C 不进入新核心；核心行业词扫描通过 | `internal/acceptance/spec_test.go` |
| P1 通用模型与运行时 | 模型校验、确定性摘要、版本钉住、状态机、事件 | `internal/kernel`、`internal/model`、`internal/runtime` |
| P2 经营运行时与能力网络 | Goal/Task/Outcome；Human/Agent/Software/Device Provider 匹配 | `internal/operating`、`internal/capability` |
| P3 EEP 与治理 | Grant 范围、幂等、人类责任主、Policy、Approval、Delegation、审计链 | `internal/eep`、`internal/governance` |
| P4 数据与集成 | System of Record 唯一权威、Connector 字段映射 | `internal/data` |
| P5 体验平台 | 模型 + 角色驱动的 Workspace 投影与动作过滤 | `internal/experience`、`internal/api`、`internal/ui` |
| P6 智能与 Agent 运行时 | 提案网关；Prompt Injection 只能成为待审提案，不能直接执行 | `internal/intelligence` |
| P7 平台运维 | 租户隔离、每租户独立模型版本、RLS、指标、限流 | `internal/pg`、`internal/observability`、`internal/ratelimit` |
| P8 通用性验收 | 同一核心运行三份初始领域包，零核心改动；P0 起新增 clinic_pilot | `internal/acceptance` |

## 完整 EOI v1（八模块最小闭环）

完整 EOI 不是“把 C2C 做厚”，而是把 30 号蓝图中的八个模块全部接成可运行、可验证的最小闭环。当前实现如下：

| 模块 | 已落地能力 | 主要代码/入口 |
|---|---|---|
| 模型平台 | 包版本、不可变摘要、发布/灰度/激活/回滚、差异与影响子图、八类 Workspace Kind | `internal/model`、`internal/pg/full.go`、`/model-releases`、`/model-diff` |
| 经营运行时 | Goal / Activity / Task / Outcome、优先级、风险、依赖、Ready/Next、计划落库、任务状态机、派发到 Provider 作业 | `internal/operating`、`internal/pg/full.go`、`/operating/*` |
| 能力网络 | Capability Definition、Provider Registry、供给/需求/覆盖率/缺口/优先级、能力评分 | `internal/capability`、`/capabilities/*` |
| 数据与集成 | Canonical Contract、字段分类与必填校验、Connector/映射、HTTP JSON 同步、同步历史、Purpose-bound Data Access | `internal/data`、`/data/*` |
| 智能与 Agent | Agent Profile、Run、Step、预算/步数/工具白名单、Run 生命周期、Agent Proposal 审批后执行 | `internal/intelligence`、`/agents`、`/agent-runs`、`/agent-proposals` |
| 治理 | Policy Rule/Engine（deny 优先、allow fail-closed、risk/trust/environment 匹配）、PDP 决策日志、风险、信任、审批、委派；IssueGrant 与 Execute 两个 PEP | `internal/governance`、`internal/pg/full_platform.go`、`/policies`、`/risks`、`/trust` |
| 体验平台 | 完整 EOI tab：八工作空间、发布/灰度/回滚、经营任务、能力地图、数据网关、Agent 运行、治理策略/风险 | `internal/ui`、`/ui/` |
| 平台运行 | 006 迁移、RLS、真实 PostgreSQL 集成测试、演示种子、OpenAPI 与截图 | `internal/pg/migrations/006_full.sql`、`internal/pg/full_test.go` |

### 完整 EOI 验收

- `TestFullPlatformEndToEnd` 在真实 PostgreSQL 上覆盖模型发布/灰度/激活/回滚、diff/impact、经营计划/依赖/结果、能力定义/Provider/Map、数据契约/Connector/Sync/Access、Agent Run 预算、Policy deny 与 IssueGrant 阻断。
- Demo 租户已激活 `sales_order@1.2.0`：8 个 Workspace Kind、2 个 Capability、2 个 Data Contract、1 个 Connector、1 个 Agent、1 条 Policy、1 条 Risk、1 条 Trust、2 个经营任务、1 次 Agent Run。
- 完整 EOI 控制台截图：`artifacts/ui-console-full.png`；无头 Chrome 实际渲染，八类工作空间与各控制面表格均可见。
- OpenAPI 已加入模型发布、经营、能力、数据、Agent、治理共 35 组路径，`Redocly 1.34.5` lint 通过。

### 明确边界

- Agent Runtime 当前是**确定性运行时**：持久化 Run/Step、预算/步数/工具白名单与提案审批；尚未接真实 LLM 推理与外部 Tool Gateway/Sandbox。
- Policy Engine 已作为 PEP 接入 `IssueGrant` 与 `Execute`；Workspace 动作投影仍按角色权限裁剪。
- 数据 Connector 支持 HTTP JSON 与字段映射；自定义 Header 尚未作为加密凭据持久化。
- 真实 OIDC IdP、Stripe live、自动选主/跨区域多活、直接 PKCS#11/HSM 仍属于外部依赖或后续生产集成项。

## 商业可用增量

### 认证与会话

- `internal/authn/verify.go`：独立 JWT 验签；`session.go`：Composite 认证顺序 API Key → JWT/Static → session cookie。
- `internal/oidc`：`/auth/config`、`/auth/oidc/start`、`/auth/oidc/callback`、`/auth/session`、`/auth/logout`，授权码 + PKCE + state/nonce + 签名 state cookie。
- 非 GET session 请求强制 `X-CSRF-Token`；API Key 前缀 `eoi_sk_`，只存不可猜测哈希。
- `/auth/*` 始终挂载；OIDC 关闭时 `/auth/config` 返回 `enabled:false`，`/auth/session` 返回 JSON 401。

### 计费、配额与平台运营

- `003_commercial.sql`：`plan_catalog`、`tenant_plan`、`tenant_usage`、`invoice`、`provider_connection`、`provider_job`、`platform_directory`、`platform_audit`、`rate_limit_counter`，以及 `eoi_auth.auth_session/api_key`。
- 套餐：`free` 1,000 次/月、3 seats、10 rps、burst 20、$0；`team` 25,000、25 seats、50 rps、burst 100、$299；`enterprise` 不限量、100 seats、200 rps、burst 400。
- `Execute` 在幂等检查之后、实体变更之前原子预扣月度执行额度；耗尽返回 402。
- 租户侧 billing/usage/invoices/api-keys/providers/provider-jobs；平台侧 overview/plans/tenants/plan/status/invoices/pay/void/provider-jobs/retry。
- 发票台账支持平台创建、标记已收、作废；租户管理员可从账单页对 open 发票发起 Stripe Checkout。
- `internal/payment` 实现 Stripe Checkout Session 与 `Stripe-Signature` 校验；Webhook 校验 5 分钟时间窗、金额/币种、幂等回写；未配置密钥时返回 503，手动台账继续可用。
- 仍未包含税务计算、退款、催收和租户自助注册。

### KMS 与 Provider

- `internal/kms`：本地 AES-256-GCM 版本化 key file、Vault Transit、AWS KMS；AAD 绑定 `tenant|provider|kind`；密文前缀 `local:` / `aws:`。
- `internal/provider`：HTTP worker 从 DB claim job，带 `Idempotency-Key`、请求 ID、Job ID、可选 Bearer、HMAC-SHA256；2xx 成功，5xx/408/429 指数退避，其余终态失败；重试耗尽进入 `dead_letter`。
- `internal/pg/provider.go`：Provider 注册/启停、凭据加密、作业 enqueue/claim/complete/retry；claim 按活跃租户配额并轮转起点，避免单租户吃满批次；使用 `TenantTx + FOR UPDATE SKIP LOCKED`，修复了游标未关闭导致的 `conn busy`。
- 作业重放仅允许 `failed`/`dead_letter`，成功的作业不能再次投递；平台/租户 API 与 UI 可查看死信并重放。

### 分布式限流

- `004_rate_limit.sql`：`rate_limit_bucket` + `take_rate_limit` 共享令牌桶；`005_drop_rate_limit_counter.sql` 删除旧固定窗口表。
- `internal/pg/ratelimit.go`：PostgreSQL 共享桶，数据库故障回退进程内桶；`Sweep` 清理 10 分钟前 bucket。
- `internal/ratelimit`：`Decider`/`PlanDecider`；API 按套餐 rate/burst 限流，套餐缓存 30 秒。

### 原生部署与 HA/PITR

- 已删除 `deploy/Dockerfile`、`deploy/docker-compose.yml`、`.dockerignore`。
- `deploy/systemd/eoi-core.service`、`eoi-provision.service`；`deploy/install-linux.sh`；`deploy/windows/install-service.ps1`。
- 原生版本化发布：`deploy/release-linux.sh` 将二进制写入 `/opt/eoi-core/releases/<version>`，切换 `current` 符号链接，健康检查失败自动回滚到上一版本。
- `deploy/nginx.conf`：原生 upstream、TLS 1.2/1.3、HSTS、`/auth/`、`/v1/` edge 限流、私有 metrics；`deploy/mime.types` 随包。
- `deploy/postgres/primary-setup.sh`、`standby-init.sh`、`promote.sh`、`verify-replication.sh`、`backup-base.sh`、`restore-pitr.sh`。
- `deploy/.env.example` 覆盖 DSN、Static/JWT/OIDC、session、KMS local/vault/aws、Provider worker、rate store、Stripe、告警 Webhook、TLS 与租户开通变量。
- `internal/alert`：每 60 秒检查数据库 readiness 与租户 failed/dead_letter 作业，JSON Webhook + 可选 HMAC-SHA256 签名，15 分钟去重冷却。
- CI 改为 runner 原生 PostgreSQL，不再使用 Docker service container；增加 `go test -race`、OpenAPI lint、shellcheck、`nginx -t`。

### 交互式工作台

- 新增 SSO 登录/退出、账单/用量 tab、平台运营 tab、租户/发票/Provider 作业面板。
- UI 冒烟脚本增加清 cookie、billing/platform 截图与断言；最终截图在清理测试租户后重新生成。

## 验证

```powershell
cd E:\CodeHub\EOI-Core
$env:EOI_PG_DSN='postgres://eoi_app:eoi_app@127.0.0.1:55432/eoi_core?sslmode=disable'
go vet ./...
go test ./... -count=1
go test -race ./... -count=1          # Linux/CI；Windows 无 race runtime
npx --yes @redocly/cli@1.34.5 lint api/openapi.yaml
nginx -t -p deploy -c deploy/nginx.conf
node scripts/ui_smoke.mjs http://127.0.0.1:18099 demo <token> ui-o11
```

完整 EOI 本地服务（示例）：

```powershell
$env:EOI_ADDR='127.0.0.1:18100'
$env:EOI_TENANTS='demo'
$env:EOI_AUTH='static'
$env:EOI_STATIC_TOKEN='config-test-token-0123456789abcdef'
$env:EOI_ACTOR='config-operator'
$env:EOI_ROLES='admin'
$env:EOI_PERMISSIONS='model.read,model.manage,entity.read,entity.write,grant.issue,execution.request,audit.read,billing.read,billing.manage,apikey.manage,provider.read,provider.manage,platform.admin,operating.read,operating.manage,capability.read,capability.manage,data.read,data.manage,agent.read,agent.manage,governance.read,governance.manage,governance.decide'
go run ./cmd/eoi-core serve
```

打开 `http://127.0.0.1:18100/ui/`，使用“完整 EOI”tab；截图见 `artifacts/ui-console-full.png`。

HA/PITR 本机演练（PostgreSQL 17，三实例端口 55433/55434/55435）：

- primary 55433，standby 55434 通过 `pg_basebackup -R` 建立，`pg_stat_replication` 显示 `streaming`；
- 主库插入后 standby 回放计数一致；
- `pg_ctl promote` 后 standby `pg_is_in_recovery()=false` 并接受写入；
- 从 base backup + WAL 归档恢复到目标时间，坏事务被排除，恢复库 promote 成功。

## P0/P1 试点与运营

P0/P1 在 M1–M3 之上一次性完成，统一门禁 `scripts/verify_p0_p1.ps1` 16/16 通过（`artifacts/verification.json`，`ok=true`）。

- P0 可编辑表单：表单字段来自模型 Schema；demo 把 `owner` 改为 `ui-e2e-owner`，clinic 把 `V-1020` 的 `amount` 改为 `490`，均通过 Grant + `UpdateAttributes` 回读成功。
- P0 八工作空间：Executive/Manager/Employee/Agent/Capability/Model Studio/Operations/Governance 共 8 种 kind、8 种实体、8 次真实动作，UI E2E 10 张截图。
- P0 真实只读连接器：PostgreSQL `clinic_raw.visits` 20 条，`clinic_reader` 只读，INSERT 被 `permission denied` 拒绝。
- P0 真实 OIDC：Dex 授权码流程，session 为 `clinic-admin` / tenant `clinic`，权限含 `clinic.confirm`、`grant.issue`、`execution.request`，UI 执行 `ConfirmVisit` 成功。
- P0 门诊试点：`pilot-reset` 晋升 20 条真实快照，审批 `approved`、随访 `V-1001`、目标 `clinic-followup`、任务 `followup-no-show`、审计完整。
- P1 可观测性：29 个路由模板、31 个计数 series，JSON 访问日志含 `trace_id`，支持 `X-Request-ID` 回写。
- P1 负载与分页：600 请求 / 24 并发，162.4 rps、p95 307ms、0 失败、0 限流；clinic 20 与 demo 3 条 keyset 分页无重复。
- P1 HA：隔离 55440/55441，promote 后 5 行数据完整，`failover_ms=2936`。
- P1 备份：每日 02:00 计划任务 Ready，dump 244,133 字节；恢复后 entity 119、tenant 136、clinic 20、ACL 保留。
- P1 安全：连接器密文 `local:v1:`，RLS 双向 0，secret scan 0 命中。

完整报告见 [35-EOI-P0-P1试点与运营验收报告.md](./35-EOI-P0-P1试点与运营验收报告.md)。

## P2 生产运营收口

P2 在 P0/P1 之上完成，统一门禁 `scripts/verify_p2.ps1` 10/10 通过（`artifacts/p2_verification.json`，`ok=true`）。

- 租户生命周期：`TenantStatus` 在 RLS 边界内读取状态；暂停后租户模型 API 与审计导出均 403，平台路由仍 200，恢复后模型 API 200。
- 审计导出：`GET /v1/tenants/{tenant}/audit/export` 支持 JSON/CSV、`limit=1..1000`、`X-EOI-Audit-Count`；live 验证 5 条记录，`prev_hash` 与下一条 `hash` 连续。
- OIDC 去重：`OIDCRoleClaims` 与 session 写入两处去重；单测覆盖重复 claim，live session `roles=["admin"]`。
- SLO：`deploy/observability/` 含 Prometheus scrape、5 条告警、5 面板 Grafana 与 runbook；YAML/JSON 语法校验通过，未做 promtool 编译器级校验。
- P2 后 600/24 负载：229.6 rps、p95 157ms、0 失败、0 限流（enterprise 口径）。

完整报告见 [36-EOI-P2生产运营收口报告.md](./36-EOI-P2生产运营收口报告.md)。

## P3/P4/P5 核心语义与智能层

- P4-A/B/C/D/E：八阶段编译/EOM、目标驱动经营、EEP Session/证据/UnknownQueue、能力 Contract、事件 replay/血缘/角色 schema；门禁 `verify_p4.ps1` 返回 `ok=true`（6 步），证据 `artifacts/p4_verification.json`。
- P3-B/C/D：Prometheus/Alertmanager live、审计异步归档、SCIM/商务规则库；`verify_p3b.ps1 -RequireDrill` 返回 `ok=true`（16 步），证据 `artifacts/p3b_verification.json`。
- P5-A：`internal/intelligence` 企业理解（来源/事实/九域缺口）、模型草稿（九域 EOM + 八阶段编译，`status=proposed`）、经营分析（Metric/Target/Actual + 证据发现）、OpenAI-compatible LLM 适配器、6 项行为评估；生产 Tool Gateway 移除 fixture，外部 HTTP 工具仅白名单。
- P5-B：`organization/tree.go` 组织树与模型继承；`device/device.go` Device Registry/Local Agent/离线 Grant/幂等 outbox；`capability/network.go` 显式共享能力网络；新增制造、零售领域包。
- P5 门禁 `verify_p5.ps1` 返回 `ok=true`（9 步 / 42 检查），证据 `artifacts/p5_verification.json`、`artifacts/p5-verify-full.log`；报告见 [42-EOI-P5收口报告.md](./42-EOI-P5收口报告.md)。

## 清理与边界

- 新核心不复制 `internal/c2c`、订单、支付、库存、退货、发票专用表/路由/页面；发票/套餐是行业无关商业控制面。
- 旧 `EOI-Platform` 保留为 C2C 展示/回归证据，不再作为产品主线。
- 根目录 `README.md` 已移除 C2C 专用文档入口，并指向 `EOI-Core`。
- 未完成边界：
  - 无税务计算、退款、催收自动化与租户自助注册；在线支付依赖外部 Stripe 账号与 Webhook 可达；
  - 无直接 PKCS#11/HSM 适配器；HSM 需 Vault Transit 或云 KMS 承载；
  - HA 为手动 fencing + promote，无自动选主/跨区域多活；
  - Provider worker 为单进程跨租户轮询，已按租户配额/轮转公平 claim 并进入 `dead_letter`；尚无按租户独立 worker、批量死信重放和自动死信策略；
  - OIDC 已用本地 Dex 完成真实授权码全流程；企业 IdP 选型、claim 映射与生产会话策略待部署时确认；
  - P5 的组织树、设备 Registry、能力网络为运行时内存态，重启丢失，未进 PostgreSQL/多实例；真实 LLM 密钥、Rust Device Runtime、HSM、跨区域多活未接；M1/M2/M3/M4/M5/M9/M10 与 D2 转 P6；
  - Windows 本机无 gcc，`go test -race` 只在 Linux CI 执行。

