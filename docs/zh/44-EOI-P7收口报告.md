# EOI P7 收口报告：P5 运行时状态 PostgreSQL 化与多实例

> 日期：2026-11-30  
> 代码：`E:\CodeHub\EOI-Core`  
> 前置：`42-EOI-P5收口报告.md`、`43-EOI-P6收口报告.md`  
> 证据：`artifacts/p7_verification.json`、`artifacts/p7-verify-full.log`、`artifacts/p7-go-test-full.log`、`artifacts/p7-go-vet.log`  
> 服务：`http://127.0.0.1:18100`，pid `65204`；第二实例 `http://127.0.0.1:18101`，pid `59772`（验证后已停止）

## 1. 结论

P5 遗留的“组织树、设备 Registry、跨租户能力网络是运行时内存态，重启丢失，不能多实例”已经关闭。

- 三类状态全部写入 PostgreSQL：`organization_node`、`device_registry`、`capability_network_offer`、`capability_network_share`。
- API 通过 `P5Store` 自动注入 PG 实现；没有 PG 的测试/嵌入式后端仍保留内存实现。
- 组织树写入继续复用原有领域校验：父子存在、环检测、重挂拒绝、模型继承、能力 scope。
- 设备注册继续复用原 `Registry.Register` 语义：指纹、信任状态、心跳状态。
- 能力网络显式区分 owner offer 与 share 边；跨租户表故意不加租户 RLS，由 API 的 owner/share 可见性校验控制。
- live 验证：6 步 / 19 检查，`ok=true`；跨重启、双实例写读删一致、租户 RLS 隔离均通过。
- 全量 `go test -count=1 ./...` 与 `go vet ./...` 通过。

**边界：这次关闭的是“持久化与多实例一致性”，不是“组织/设备/能力网络的完整语义”。** 组织树尚未接入运行时模型选择与组织级策略/配额；设备仍是 Go 协议层，离线 Grant/outbox/同步幂等表尚未持久化，Rust Device Runtime 与物理驱动未做；能力网络仍缺 SLO 反馈、组合器与执行侧绑定。

## 2. 代码改造

### 2.1 数据库迁移

新增 `internal/pg/migrations/014_p5_persistence.sql`：

| 表 | 主键 | 说明 | 租户隔离 |
|---|---|---|---|
| `organization_node` | `tenant_id + node_id` | 节点名、父节点、类型、模型包、能力列表 | RLS + `tenant_isolation` |
| `device_registry` | `tenant_id + device_id` | 设备名、类型、公钥、指纹、信任、状态、心跳 | RLS + `tenant_isolation` |
| `capability_network_offer` | `offer_id` 全局 | owner tenant/node、能力、环境、可见性、质量、价格、契约 | 故意不加租户 RLS |
| `capability_network_share` | `offer_id + to_tenant` | 显式共享边、授权人、过期时间 | 故意不加租户 RLS |

`eoi_app` 获得四表 SELECT/INSERT/UPDATE/DELETE。offer/share 跨租户，因此不使用租户 RLS；可见性由 `ListVisibleOffers` / `GetVisibleOffer` / `ShareNetworkOffer` / `RevokeNetworkShare` 的 owner/share 校验保证。

### 2.2 领域对象复用

- `internal/organization/tree.go`：新增 `NewTreeFromNodes([]Node) *Tree`。PG 读取整棵租户树后重建 `Tree`，继续使用原有 `Add/Update/Delete/Chain/ResolveModel/CapabilityScope`，避免把校验规则复制成两套。
- `internal/device/device.go`：新增 `NewRegistryFromDevices([]Device) *Registry`。PG 读全量设备后重建 Registry，注册时继续使用原有 `Registry.Register` 生成 fingerprint/status。

### 2.3 PG 持久化服务

新增 `internal/pg/p5_persistence.go`：

| 领域 | 方法 | 关键语义 |
|---|---|---|
| Organization | `AddOrganizationNode` / `GetOrganizationNode` / `UpdateOrganizationNode` / `DeleteOrganizationNode` / `ListOrganizationNodes` | `TenantTx` 内加载整棵树，走领域校验后再写表；保留父子存在、环检测、重挂拒绝 |
| Device | `RegisterDevice` / `GetDevice` / `ListDevices` / `TrustDevice` / `HeartbeatDevice` | 注册复用 `Registry.Register`；信任与心跳直接更新 PG |
| Network | `PublishNetworkOffer` / `ListVisibleOffers` / `GetVisibleOffer` / `ShareNetworkOffer` / `RevokeNetworkShare` | 发布复用 `capability.Network.Publish` 校验；可见列表用 owner + 未过期 share 的 SQL union；Get 先判 owner，再查 share 过期；Share/Revoke 校验 owner |

### 2.4 API 接线

`internal/api/p5.go` 增加可选接口 `P5Store`，`P5Runtime` 增加 `store P5Store` 字段。所有组织、设备、能力网络 handler 都走同一模式：

```text
if s.p5.store != nil -> PG
else                 -> 原内存实现
```

`internal/api/api.go` 在 `cfg.P5.store == nil && cfg.Full != nil` 时自动注入 `cfg.Full.(P5Store)`。这样生产 `serve` 自动使用 PG，测试/嵌入式后端保持兼容。

组织节点的 model/scope 查询通过 `p5OrgTree` 从 PG 全量节点重建树后计算；设备 grant/offline execute 读取设备时改为 `p5GetDevice`，避免跨实例读不到另一实例刚注册的设备。

## 3. live 验收

环境：临时 PostgreSQL `127.0.0.1:55432`，本地 Dex `127.0.0.1:5556`，主服务 `127.0.0.1:18100`（pid 65204），第二实例 `127.0.0.1:18101`（pid 59772）。

### 3.1 数据

| 类型 | 数据 |
|---|---|
| 组织 | `p5-root`（group，`clinic-core`）、`p5-branch`（business_unit，parent `p5-root`，`sales.confirm`）、`p5-multi`（parent `p5-root`，`inventory.read`） |
| 设备 | `p5-edge`（trusted，heartbeat 后 online）、`p5-edge-2` |
| 能力网络 | `p5-offer-sales`（demo→clinic，`sales.confirm`，quality 88，1200 CNY）、`p5-offer-clinic`（clinic→demo，`clinic.confirm`） |

数据库行数：`organization_node` demo=3、`device_registry` demo=2、`capability_network_offer`=2、`capability_network_share`=2。

### 3.2 重启

服务在 14:25 重启为 pid 65204。14:24 写入的组织、设备、offer/share 在重启后仍可读取：组织 3、设备 2、clinic 可见 `p5-offer-sales`，模型继承仍为 `clinic-core` / `inherited_from=p5-root`。

### 3.3 双实例

- 通过 18101 创建 `p5-multi`，18100 立即可见，组织数 3。
- 通过 18101 注册 `p5-edge-2`，18100 设备数 2。
- 通过 18101 以 clinic 发布 `p5-offer-clinic` 并 share 给 demo；18100 以 demo 可见。
- 验证脚本通过第二实例创建临时节点 `p5-cross-<stamp>`，第一实例读到；第二实例删除，第一实例变 404。

### 3.4 RLS

`eoi_app` 设置 `tenant=clinic` 后读取 `organization_node` / `device_registry`，均为 0 行；demo 的 P5 组织与设备不跨租户泄漏。

### 3.5 门禁

`scripts/verify_p7.ps1` 6 步 / 19 检查：

1. `service_health`
2. `organization_tree_persisted`
3. `device_registry_persisted`
4. `capability_network_persisted`
5. `multi_instance_consistency`
6. `tenant_rls_isolation`

结果：

```json
{"ok":true,"steps":6,"checks":19,"report":"E:\\CodeHub\\EOI-Core\\artifacts\\p7_verification.json"}
```

全量测试：`artifacts/p7-go-test-full.log`，34 个包 `ok` / `no test files`；`go vet ./...`：`artifacts/p7-go-vet.log`，`GO_VET_OK`。

## 4. 仍未闭合

| 项 | 事实 | 影响 |
|---|---|---|
| 离线 Grant | `device.OfflineGrantStore` 仍是内存 map | 重启后离线授权丢失；多实例不一致 |
| LocalAgent outbox | `LocalAgent` 仍是 API 进程内对象 | 重启后待同步动作丢失 |
| ServerSync 幂等表 | `ServerSync` 仍是内存 map | 跨实例幂等无法保证 |
| 设备能力上报 | `Device` 无 capabilities 字段 | Registry 不能按设备能力路由 |
| 设备密钥证明 | 公钥只做指纹，不做签名验真 | 设备身份是声明式的，不是密码学的 |
| Rust Device Runtime | 未实现 | 无真实驱动、无物理设备执行；`offline execute` 返回 `protocol_rehearsal` |
| 组织运行时接入 | `organization_node` 只被 P5 组织 API 读取 | 运行时仍按 tenant 的 `active_model`，不按组织节点模型；组织级策略/配额未生效 |
| 能力网络 | 无 SLO/评价回写、无组合器、无执行侧绑定 | 仍是目录 + 静态排序 |
| 能力网络 RLS | offer/share 故意无租户 RLS | 依赖 API 校验；数据库层没有 owner/share 约束 |
| Understanding/Draft | `P5Runtime.understandings` / `drafts` 仍是内存 map | 重启丢失；不在本批范围 |

## 5. 文档与状态

- `37-EOI应然系统与差距矩阵.md`：新增 `3.8 P7 收口状态`；G14/G15 的“内存态”描述改为 P7 已持久化，同时明确组织运行时接入与设备运行时仍未闭合。
- `41-EOI哲学一致性审计与P5计划.md`：P5 边界段更新为 P7 已关闭持久化，残余改为语义接入。
- `README.md`：加入 P7 报告与 45 号审计文档，边界段更新。
- 新建 `45-EOI理解与现有程序偏差审计.md`：回答“对 EOI 的理解”和“程序偏差与缺失”。

## 6. 判断

P7 是一次正确的“地基修复”：它把 P5 从“单进程演示”推进到“可重启、可多实例、可租户隔离”的运行基线。  
但它不改变一个更大的事实：**组织树、设备 Registry、能力网络现在“记得住”，还没有“真正参与经营”。** 组织节点不决定运行时模型，设备不承载真实物理动作，能力网络不驱动执行选择。下一步应做的是把这些对象接入运行时语义，而不是继续加表。
