# 35 · EOI P0–P1 试点与运营验收报告

> 日期：2026-11-29
> 范围：P0 真实业务试点闭环、P1 可观测性/负载/HA/备份/安全，一次性完成，不留分期。
> 结论：**P0 与 P1 全部落地，统一门禁 `scripts/verify_p0_p1.ps1` 16/16 通过，`artifacts/verification.json` 为 `ok=true`。**
> 后续进度（2026-11-30）：P2/P3-A/P4-A–E/P3-B–D 已继续落地，见 36/39/40 号报告与 37 的 `3.5`。

## 1. 总体结果

| 优先级 | 交付项 | 状态 | 关键证据 |
|---|---|---|---|
| P0 | 模型驱动可编辑表单 | 完成 | demo 表单 owner 改为 `ui-e2e-owner`；clinic 表单金额改为 `490`；两次均通过 Grant + `UpdateAttributes` 执行 |
| P0 | 八类工作空间真实分化 | 完成 | 8 个 workspace / 8 种实体 / 8 次真实动作；10 张 UI 截图 |
| P0 | 真实只读连接器 | 完成 | PostgreSQL `clinic_raw.visits` 20 条；`clinic_reader` 只读；写入被 `permission denied` 拒绝 |
| P0 | 真实 OIDC 登录 | 完成 | Dex 授权码登录；session `clinic-admin`、tenant `clinic`；UI 审批与执行成功 |
| P0 | 口腔门诊真实业务试点闭环 | 完成 | `pilot-reset` 晋升 20 条真实源记录；审批、目标、活动、任务、审计齐全 |
| P1 | Prometheus / 结构化日志 / Trace | 完成 | 29 个路由模板、31 个计数 series；JSON 日志含 `trace_id`、`request_id` |
| P1 | 负载与分页 | 完成 | 600 请求 / 24 并发；0 失败、0 限流；clinic 20 条与 demo 3 条 keyset 分页均无重复 |
| P1 | HA 自动切换演练 | 完成 | 隔离集群 promote 后 5 行数据完整；`failover_ms=2936`；副本退出 recovery |
| P1 | 定时备份与恢复演练 | 完成 | 每日 02:00 计划任务 Ready；dump 244,133 字节；恢复后 entity 119、tenant 136、clinic 20、ACL 保留 |
| P1 | 连接器凭据加密与安全复查 | 完成 | 连接器密文前缀 `local:v1:`；RLS 双向 0 泄漏；secret scan 0 命中 |

统一门禁结果（`artifacts/verification.json`）：

| 门禁 | 结果 | 用时 |
|---|---|---|
| build | pass | 35.99s |
| vet | pass | 8.41s |
| go_test_all | pass | 43.24s |
| demo_reset | pass | 2.16s |
| pilot_reset | pass | 2.38s |
| enterprise_plan | pass | 0.22s |
| service_start | pass | 2.72s |
| api_demo_and_pilot | pass | 0.48s |
| api_full_check | pass | 0.67s |
| ui_demo_e2e | pass | 29.20s |
| oidc_clinic_e2e | pass | 10.50s |
| observability_load | pass | 4.66s |
| security_review | pass | 2.97s |
| backup_daily | pass | 8.63s |
| backup_restore_drill | pass | 13.56s |
| ha_failover_drill | pass | 77.91s |

## 2. P0：从离线演示到可试点

### 2.1 真实门诊租户与真实数据晋升

新增 `internal/pilot/pilot.go` 与 `domainpacks/clinic_pilot.json`，把门诊真实只读数据源晋升为模型实体，而不是另造一套演示数据。

- 租户 `clinic`，与 demo 的 8 个工作空间完全隔离；
- 模型包 `clinic_pilot@1.0.0`，实体 `ClinicVisit`，状态 `scheduled / confirmed / completed / no_show / follow_up`；
- 动作 `ConfirmVisit`、`CompleteVisit`、`MarkNoShow`、`ScheduleFollowUp`，分别要求 `clinic.confirm / clinic.complete / clinic.mark_no_show / clinic.followup`；
- 工作空间 `clinic-ops`，kind `operations`；
- 连接器 `clinic-pg` 读取 `clinic_raw.visits` 的 20 条真实快照，逐条创建实体，并按源状态推进到对应状态；
- 试点链路：源数据 → 模型实体 → 经营目标 `clinic-followup` → 活动 `activity:clinic-followup` → 任务 `followup-no-show` → 审批 `approval-followup` → `ScheduleFollowUp` 执行 → 审计。

`pilot-reset` 实际输出：`tenant clinic / version 1.0.0 / connector clinic-pg / records 20 / snapshots 20 / visits 20 / approval approved / followup_visit V-1001 / goal clinic-followup / activity activity:clinic-followup / task followup-no-show`。

### 2.2 八类工作空间分化

demo 模型 `1.2.0` 下 8 个工作空间各自拥有独立 kind、实体与操作：

| 工作空间 | kind | 实体 |
|---|---|---|
| Executive | `executive` | `ExecutiveMetric` |
| Manager | `manager` | `TeamTask` |
| Employee | `employee` | `SalesOrder` |
| Agent | `agent` | `AgentProposal` |
| Capability | `capability` | `CapabilityRecord` |
| Model Studio | `model_studio` | `ModelReleaseRecord` |
| Operations | `operations` | `SyncRunRecord` |
| Governance | `governance` | `GovernanceCase` |

UI E2E 实测：8 个 workspace、8 种不同实体、8 次真实动作、10 张截图。每个工作空间都有概览、列表、详情、表单、动作、时间线六个区块，不再是总览页的一张表格。

### 2.3 模型驱动可编辑表单

表单字段来自模型 Schema，不写死在前端。编辑流程为：

1. UI 读取实体当前属性与 Schema 字段；
2. 请求 Grant，权限校验通过后执行 `UpdateAttributes`；
3. 属性写回实体，事件与审计链记录 actor、grant、前后状态；
4. UI 回读并校验新值。

实测两处：

- demo Manager 工作空间把 `owner` 改为 `ui-e2e-owner`，回读一致；
- clinic `V-1020` 把 `amount` 从原值改为 `490`，`UpdateAttributes` 成功，详情显示 490。

### 2.4 真实 OIDC 登录

- 本地 Dex 监听 `127.0.0.1:5556`，issuer `http://127.0.0.1:5556/dex`；
- 静态客户端 `eoi-core`，redirect `http://127.0.0.1:18100/auth/oidc/callback`；
- 用户 `clinic-admin@example.com`，组 `admin`，默认租户 `clinic`；
- 浏览器自动化走完整授权码流程：清 cookie → `/auth/oidc/start` → Dex 登录页 → callback → `/ui/`；
- `/auth/session` 返回 `method=session`、`issuer=http://127.0.0.1:5556/dex`、`tenant_id=clinic`、`actor_id=clinic-admin`；
- 权限包含 `entity.write`、`clinic.confirm`、`clinic.complete`、`clinic.mark_no_show`、`clinic.followup`、`grant.issue`、`execution.request`、`billing.read` 等。

OIDC 会话下，UI 对 `V-1020` 执行 `ConfirmVisit` 成功，状态 `SCHEDULED → CONFIRMED`，并生成 3 张截图。此前 OIDC admin 缺少 `grant.issue` / `execution.request` 导致 `POST /grants` 403，已在 demo 与 pilot 的管理员权限中补齐。

### 2.5 真实只读连接器

- PostgreSQL 中建立 `clinic_raw.visits`，20 条记录 `V-1001..V-1020`；
- 建立只读角色 `clinic_reader`：可登录、不可建库、非 superuser；
- 连接器以 KMS 加密 auth 保存凭据，运行时解密后查询；
- `SELECT` 20 条成功；`INSERT` 返回 `permission denied for table visits`；
- 连接器同步结果进入数据快照，pilot 从最近快照读取并晋升，不暴露 auth。

## 3. P1：运营与韧性

### 3.1 Prometheus、结构化日志与 Trace

- `eoi_http_requests_total` 按 method / route / status 计数；
- `eoi_http_request_duration_seconds` histogram，bucket 从 5ms 到 +Inf；
- route 使用 Go 1.22 `r.Pattern` 模板，例如 `GET /v1/tenants/{tenant}/entities`，避免把真实 tenant 写进标签；
- 实测 29 个路由模板、31 个 series，无原始租户泄漏；
- 访问日志为 JSON：`event / trace_id / method / path / route / status / duration_ms / response_bytes / tenant / remote_ip`；
- 支持外部 `X-Request-ID`，校验后沿用并回写响应头；缺失时生成 trace id。

### 3.2 负载与分页

- `scripts/load_test.mjs`：600 请求、24 并发；
- 结果：162.4 rps、p50 111ms、p95 307ms、p99 603ms、max 782ms、0 失败、0 限流；
- 实体列表支持 `paged=1`、`page_token`，返回 `next_page_token`；
- keyset 分页以 `instance_id > cursor` 为条件，避免 offset 漂移；
- clinic 20 条实体分页得到 20 个唯一 ID；demo `TeamTask` 3 条得到 3 个唯一 ID。

压测前 demo/clinic 套餐为 free，600 请求出现 429；将两租户切到 enterprise（rate limit 200、burst 400、quota -1）后复测通过。该调整仅用于本地压测，生产套餐策略需按商业配置决定。

### 3.3 HA 自动切换

`scripts/ha_failover_drill.py` 在隔离端口 55440/55441 建立主备流复制，不触碰主库 55432：

- 复制前 3 行，复制后 5 行；
- promote 后查询 5 行，`pg_is_in_recovery=f`；
- `failover_ms=2936`，全流程 `total_ms=76987`；
- 结果写入 `artifacts/ha_failover_drill.json`。

Windows 下 `pg_ctl` 子进程会继承控制台并占用日志，已改为 `DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP`，并让 `pg_ctl -l` 自行写日志。

### 3.4 定时备份与恢复演练

- `scripts/backup.ps1`：`pg_dump --format=custom`，保留 owner/ACL，生成 SHA256，保留 14 天，仅清理本脚本的 `eoi-core-*.dump`；
- `scripts/restore.ps1`：`pg_restore --exit-on-error`，保留 owner/ACL；
- `scripts/backup_daily.ps1` 写 `artifacts/backup_daily.log`；
- Windows 计划任务 `EOI-Core-Backup` 状态 Ready，每日 02:00；
- 最新 daily dump `eoi-core-20261129_230335.dump`，244,133 字节；
- 恢复演练：备份 → 建临时库 → 恢复 → 校验 entity / tenant / `clinic_raw.visits` / `eoi_app` SELECT / ACL → 删除临时库；
- 结果：entity 119、tenant 136、clinic visits 20、`app_select=true`、ACL `t|postgres=arwdDxtm/postgres,eoi_app=arwd/postgres`、`ok=true`。

entity/tenant 数量包含测试过程中创建的租户与实体，不是 demo/clinic 业务数据异常；demo 始终为 8 工作空间，clinic 始终为 20 条就诊记录。

### 3.5 连接器凭据加密与安全复查

`scripts/security_review.ps1` 输出 `artifacts/security_review.json`：

- 连接器密文以 `clinic|clinic-pg|local:v1:` 开头，为本地 KMS AES-256-GCM 密文，不含明文；
- 只读角色 `clinic_reader`：可登录、不可建库、非 superuser；
- 写拒绝：`INSERT` 返回 `permission denied for table visits`；
- RLS 跨租户：`demo → clinic` 为 0，`clinic → demo` 为 0；
- 仓库 secret scan 命中 0；
- 总结果 `ok=true`。

## 4. 统一门禁与复现

```powershell
cd E:\CodeHub\EOI-Core
.\scripts\verify_p0_p1.ps1
```

脚本顺序执行 build、vet、`go test ./...`、demo/pilot 重置、enterprise 计划、服务与 Dex 启动、API 检查、demo UI E2E、clinic OIDC E2E、负载与可观测性、安全复查、每日备份、恢复演练、HA 演练，最后写 `artifacts/verification.json`。

P0/P1 当时测试基线为 **45 个测试文件 / 112 个 Go 测试函数**，`go test ./...` 全绿。P2 新增 3 个测试后为 115 个；P3-A 新增缓存/指标测试后当前为 46 个文件 / 125 个函数。历史文档中的 116 为旧计数口径。

关键证据文件：

- `artifacts/verification.json`：16/16 门禁，含 `demo_reset_output`、`pilot_reset_output` 校验；
- `artifacts/api_full_check.json`；
- `artifacts/ui_full_e2e.json` 与 `artifacts/ui-*.png`；
- `artifacts/clinic_oidc_e2e.json` 与 `artifacts/ui-ws-clinic-ops.png`、`ui-clinic-confirmed.png`、`ui-clinic-form.png`；
- `artifacts/load_test.json`；
- `artifacts/security_review.json`；
- `artifacts/backup_daily.log`、`artifacts/backup_restore_drill.json`；
- `artifacts/ha_failover_drill.json`；
- `backups/eoi-core-*.dump`。

## 5. 边界与已知问题

- KMS 为本地 AES-256-GCM，不是 HSM/PKCS#11；生产需替换为托管 KMS 或硬件密钥。
- Dex 使用内存存储与静态测试用户，仅用于本机试点验证；生产需接企业 IdP。
- OIDC 会话的 `roles` 重复问题已在 P2 修复：`MergePermissions` 在 claim 合并与会话持久化两处去重；P2 live 会话已复验为 `["admin"]`，详见 `36-EOI-P2生产运营收口报告.md`。
- HA 演练为脚本化单主一备 promote，不是数据库中间件或跨区域自动多活。
- 备份计划任务为 Windows 计划任务；Linux 生产需换 systemd timer 或 cron。
- `clinic_raw.visits` 为 20 条合成门诊数据，用于验证真实连接器与晋升链路，不是生产患者数据。
- 本轮将 demo/clinic 套餐切到 enterprise 以完成负载验证；生产套餐与配额需按商业策略重新确认。
