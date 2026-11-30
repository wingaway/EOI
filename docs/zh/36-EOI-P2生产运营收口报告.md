# 36 · EOI P2 生产运营收口报告

> 日期：2026-11-29
> 范围：租户生命周期强制、审计链导出、OIDC 角色去重、SLO 告警与运行手册。
> 结论：**P2 全部落地，`scripts/verify_p2.ps1` 10/10 通过，`artifacts/p2_verification.json` 为 `ok=true`；全量 `go test ./...` 通过。**
> 后续进度（2026-11-30）：P3-A/P4-A–E/P3-B–D 已继续落地，见 39/40 号报告与 37 的 `3.5`。

## 1. 总体结果

| 交付项 | 状态 | 关键证据 |
|---|---|---|
| 租户暂停强制生效 | 完成 | demo 暂停后模型 API 与审计导出均 403，平台路由仍 200；恢复后模型 API 200 |
| 审计链导出 | 完成 | JSON / CSV 双格式；5 条真实审计记录，hash 链 `prev_hash` 连续；CSV 表头固定 |
| OIDC 角色去重 | 完成 | claim 合并与会话持久化两处去重；live session `roles=["admin"]`；单测覆盖重复 claim |
| SLO 告警与运行手册 | 完成 | Prometheus scrape、5 条告警、Grafana 5 面板、runbook 已创建；YAML/JSON 语法校验通过 |
| OpenAPI 契约 | 完成 | `api/openapi.yaml` 增加 `/v1/tenants/{tenant}/audit/export` |
| 本机验收脚本 | 完成 | `scripts/verify_p2.ps1` 可重复执行 build、全量测试、live API、OIDC 与配置检查 |

P2 统一门禁结果（`artifacts/p2_verification.json`）：

| 步骤 | 结果 | 用时 |
|---|---|---|
| build | pass | 43.34s |
| go_test_all | pass | 41.21s |
| service_start | pass | 6.80s |
| audit_export_json | pass | 0.19s |
| audit_export_csv | pass | 0.13s |
| audit_export_errors | pass | 0.06s |
| tenant_lifecycle | pass | 0.15s |
| oidc_roles_unique | pass | 20.95s |
| observability_assets | pass | 0.19s |
| openapi_contract | pass | 0.19s |

## 2. 租户生命周期强制

### 2.1 实现

- `internal/pg/service.go` 新增 `TenantStatus(ctx, tenantID)`，在 `TenantTx` 的 RLS 边界内读取 `eoi_core.tenant.status`；
- `internal/api/api.go` 新增可选 `TenantStatusBackend`，在租户匹配之后、权限判断之前执行状态检查；
- 非 `active` 或查询失败统一返回 `403 tenant is suspended or unavailable`，默认失败关闭；
- `platformAuth` 路由不经过租户状态检查，平台可在租户暂停时继续操作并恢复；
- `cmd/eoi-core/serve.go` 注入 `TenantStatus: svc`。

### 2.2 live 验证

| 步骤 | 结果 |
|---|---|
| 暂停前 `GET /v1/tenants/demo/model` | 200 |
| `PATCH /v1/platform/tenants/demo/status` `{"status":"suspended"}` | 200 |
| 暂停后模型 API | 403，body 为 `tenant is suspended or unavailable` |
| 暂停后审计导出 | 403 |
| 暂停期间 `GET /v1/platform/tenants` | 200 |
| 恢复 `{"status":"active"}` | 200 |
| 恢复后模型 API | 200 |

P2 门禁在 `finally` 中强制恢复租户，验收后数据库 `demo` 与 `clinic` 均为 `active`。

## 3. 审计链导出

### 3.1 API

`GET /v1/tenants/{tenant}/audit/export`

- 权限：`audit.read`；租户必须为 `active`；
- `format=json|csv`，默认 `json`；
- `limit=1..1000`，默认 100；
- 响应头 `X-EOI-Audit-Count`；
- CSV 响应头 `Content-Disposition: attachment; filename="eoi-audit.csv"`；
- CSV 固定表头：`seq,tenant_id,actor_id,action,subject,result,prev_hash,hash,at`；
- 时间使用 RFC3339Nano；JSON 保留 `tenant_id`、`exported_at`、`count`、`entries`。

### 3.2 live 验证

- JSON：5 条，`count=5`，`X-EOI-Audit-Count=5`；
- 条目序号 `20 → 16`，相邻条目 `prev_hash` 与下一条 `hash` 连续，链校验为 `true`；
- CSV：5 行数据 + 1 行表头，表头逐字匹配；首行 `tenant_id=demo`，`hash` 为 64 位；
- 非法 `format=xml` 返回 400；`limit=1001` 返回 400；无认证返回 401；
- 暂停租户导出返回 403。

## 4. OIDC 角色去重

### 4.1 实现

- `internal/authn/oidc_config.go` 的 `OIDCRoleClaims` 返回前执行 `MergePermissions(nil, roles)`，合并多个 claim path 后去重；
- `internal/oidc/oidc.go` 在创建 session 前再次去重，避免 store 层保存重复角色；
- 新增 `TestOIDCRoleClaimsDeduplicates`：重复 `groups` 与嵌套 `roles.realm_access.roles` 合并后期望 `["admin","viewer"]`；
- `scripts/clinic_oidc_e2e.mjs` 增加 session `roles` 唯一性断言，并把 `roles_unique` 写入证据 JSON。

### 4.2 live 验证

Dex 授权码登录后：

- `tenant_id=clinic`、`actor_id=clinic-admin`、`method=session`；
- `issuer=http://127.0.0.1:5556/dex`；
- `roles=["admin"]`，`roles_unique=true`；
- 权限含 `clinic.confirm`、`grant.issue`、`execution.request`；
- UI 对 `V-1020` 执行 `ConfirmVisit` 成功，`SCHEDULED → CONFIRMED`；表单 `amount=490` 回读一致；生成 3 张截图。

## 5. SLO 告警与运行手册

新增 `deploy/observability/`：

| 文件 | 内容 |
|---|---|
| `prometheus.yml` | 15s scrape，job `eoi-core`，目标 `127.0.0.1:18100`，加载 `alerts.yml` |
| `alerts.yml` | `EOICoreDown`、`EOIHTTP5xxRateHigh`、`EOIHTTPLatencyP95High`、`EOIHTTP429Burst`、`EOIInflightRequestsHigh` |
| `grafana-dashboard.json` | 请求速率、p95、5xx 比例、inflight、uptime 五个面板 |
| `README.md` | SLO 基线、部署步骤、五类告警的 triage 与 runbook |

告警表达式基于已存在的 `eoi_http_requests_total`、`eoi_http_request_duration_seconds_bucket`、`eoi_http_inflight_requests`、`eoi_process_uptime_seconds`，不引入新的应用指标。

校验结果：

- `alerts.yml`、`prometheus.yml` 通过 `yaml@2.6.1` 解析；
- `grafana-dashboard.json` JSON 解析通过，5 个面板；
- 本机没有 `promtool`，未做 PromQL 编译器级校验；运行手册已给出生产侧 `promtool check config/rules` 命令。该限制写入验收边界。

## 6. P2 后的负载复测

P2 在每次租户 API 调用中增加一次 `tenant.status` 查询，因此重新跑了 600 请求 / 24 并发：

| 指标 | 结果 |
|---|---|
| 吞吐 | 229.6 rps |
| p50 / p95 / p99 / max | 84ms / 157ms / 248ms / 531ms |
| 失败 | 0 |
| 限流 | 0 |
| keyset 分页 | clinic 20 唯一 / demo 3 唯一 |

复测前将 demo/clinic 套餐临时切到 enterprise（rate 200 / burst 400 / quota -1），与 P0/P1 负载口径一致；生产套餐仍需按商业策略确认。

## 7. 文档与契约同步

- `api/openapi.yaml` 增加审计导出路径、`format` 枚举、`limit` 范围、`X-EOI-Audit-Count` 与 CSV 响应；`@redocly/cli@1.34.5 lint` 通过（`artifacts/p2_openapi_lint.log`）；
- `deploy/local-pilot.env` 为本地静态运营 token 增加 `platform.admin` 权限，使租户暂停/恢复可在本机通过平台 API 验收；生产必须使用独立平台管理员身份，不应把该权限授予租户管理员；
- `deploy/README.md` 增加 observability 入口与 runbook；
- `EOI-Core/README.md` 增加 P2 状态与审计导出 API；
- `README.md`、`09`、`31`、`35` 同步 P2 状态；
- P2 时测试基线为 **45 个 Go 测试文件 / 115 个 Go 测试函数**；P3-A 后当时为 **46 个测试文件 / 125 个 Go 测试函数**（`go test -list '^Test'` 与 `go test -json` 一致）；P4/P3-B–D 新增测试后未再固定汇总，以当前 `go test ./...` 为准。

## 8. 复现

```powershell
cd E:\CodeHub\EOI-Core
.\scripts\verify_p2.ps1
```

脚本执行 build、全量 `go test ./...`、服务重启、审计导出 JSON/CSV/错误路径、租户暂停/恢复、OIDC 角色唯一性、observability 配置、OpenAPI 契约，最后写 `artifacts/p2_verification.json`。可用 `-SkipBuild` / `-SkipOidc` 缩短本地迭代；`-Promtool <path>` 可追加 Prometheus 配置与规则校验。

关键证据：

- `artifacts/p2_verification.json`：10/10 门禁，`ok=true`；
- `artifacts/observability_validation.json`：YAML/JSON 语法校验；
- `artifacts/p2_openapi_lint.log`：Redocly OpenAPI 3.1 校验通过；
- `artifacts/clinic_oidc_e2e.json`：OIDC session 与 clinic 动作；
- `artifacts/load_test.json`：P2 后 600/24 负载；
- `artifacts/p2-serve.log`、`artifacts/p2-serve.err.log`：P2 服务日志；
- `deploy/observability/*`：SLO 配置与 runbook。

## 9. 边界与下一步

边界：

- 租户状态检查在 P2 时为每请求一次 PostgreSQL 查询；P3-A 已补 2s TTL 缓存、并发回源合并、LISTEN/NOTIFY 跨实例失效与缓存指标，见 39 号报告。
- Prometheus/Grafana 配置已创建但未在本机常驻运行；没有真实告警投递与 on-call 轮值。
- 审计导出为在线 API，未接对象存储/WORM；大租户导出需要异步任务与分页。
- Dex 仍为内存存储与静态测试用户；未接企业 IdP、SCIM、HSM。
- HA 仍为脚本化单主一备 promote，不是自动 failover/跨区域多活。
- 本地 static token 为验收增加了 `platform.admin`；生产平台管理员必须独立身份与最小权限。

建议 P3（2026-11-30 更新）：

1. ✅ 租户状态缓存与失效广播：P3-A 已完成，2s TTL、双实例传播 10.1–15.0ms，见 39 号报告；
2. 生产 Prometheus/Grafana 常驻、Alertmanager 路由与 on-call 演练；
3. 审计导出异步化、对象存储归档与保留期策略；
4. 企业 IdP/SCIM 与平台管理员独立身份；
5. 托管 KMS/HSM 与自动 failover，再评估跨区域多活。
6. 核心语义 P4：编译器八阶段/EOM、目标驱动编排、EEP Session/Evidence、能力契约与组合，见 37/38 号报告。
