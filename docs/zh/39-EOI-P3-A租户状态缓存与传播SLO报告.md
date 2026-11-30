# EOI P3-A 租户状态缓存与传播 SLO 报告

> 日期：2026-11-30  
> 范围：P3-A 租户状态缓存、并发回源合并、PostgreSQL LISTEN/NOTIFY 跨实例失效、失败关闭、缓存指标与双实例验收。

## 1. 背景

P2 的租户暂停已能强制阻断，但 `authn` 在每次租户作用域请求中都会执行一次 `tenant.status` PostgreSQL 查询。这样有两个问题：

1. 每请求一次数据库查询，租户数量与流量上升后会把状态检查变成热点。
2. 暂停/恢复的传播依赖下一次查询，缺少明确的缓存失效与传播时延口径。

P3-A 目标：在保持失败关闭的前提下，把状态检查从“每请求查库”变为“短 TTL 缓存 + 提交后广播失效”，并给出可复现的传播 SLO。

## 2. 实现

| 组件 | 位置 | 行为 |
|---|---|---|
| 缓存 | `internal/tenantstatus/cache.go` | 2s TTL；并发 miss 对同一租户合并为一次回源；错误不缓存；`Invalidate/InvalidateAll` |
| 监听器 | `internal/tenantstatus/listener.go` | 专用 PostgreSQL 连接 `LISTEN eoi_tenant_status`；断线后清空缓存并重连 |
| 通知 | `internal/pg/commercial.go` | `SetTenantStatus` 在同一事务内 `pg_notify('eoi_tenant_status', tenant_id)`，提交后投递 |
| 接线 | `cmd/eoi-core/serve.go` | `-tenant-status-ttl`、`-tenant-status-listen`；缓存包装 `api.TenantStatusBackend`；启动监听器 |
| 指标 | `internal/observability/metrics.go` | `AddCollector` 追加缓存指标块，保持核心 registry 与缓存解耦 |
| 指标项 | `internal/tenantstatus/cache.go` | hits/misses/loads/errors/invalidations/entries/oldest_age/ttl |

失败关闭语义不变：缓存读不到或回源失败时返回错误，API 继续返回 403 `tenant is suspended or unavailable`，不会因为缓存故障放行。

## 3. 验收

统一入口：

```powershell
cd E:\CodeHub\EOI-Core
.\scripts\verify_p3a.ps1
```

结果：**7/7 步骤通过，`artifacts/p3a_verification.json` 为 `ok=true`。**

| 检查 | 结果 |
|---|---|
| 双实例 18100 / 18101 健康与就绪 | 均 ok / ready |
| 缓存指标 | 两实例均暴露 `eoi_tenant_status_cache_entries=2` |
| 暂停传播 18100 | 15.0ms |
| 暂停传播 18101 | 10.4ms |
| 恢复传播 18100 | 10.1ms |
| 恢复传播 18101 | 10.4ms |
| 暂停期间审计导出 | 403 |
| 缓存 loads / invalidations | 两实例均 ≥4 / ≥2 |

SLO 口径：**暂停/恢复在 2.5s 内生效**；实测跨实例传播 10.1–15.0ms，硬上限由 2s TTL 兜底。

## 4. 边界

- 当前是单区域、双实例验证；跨可用区/跨区域多活未验证。
- `LISTEN/NOTIFY` 依赖 PostgreSQL；若监听器断开，缓存 TTL 仍保证 2s 内收敛，但会短暂增加回源压力。
- 缓存指标是进程级，不区分租户；租户维度传播时延需要后续在审计/事件中补时间戳。
- 企业 IdP/SCIM、HSM、自动 failover 仍属 P3-D，不在本批。

## 5. 证据

- `E:\CodeHub\EOI-Core\artifacts\p3a_verification.json`
- `E:\CodeHub\EOI-Core\artifacts\p3a-serve-18100.log`
- `E:\CodeHub\EOI-Core\artifacts\p3a-serve-18101.log`
- `E:\CodeHub\EOI-Core\scripts\verify_p3a.ps1`
