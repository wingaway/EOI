# 34 · EOI M1–M3 离线验收报告

> 日期：2026-11-29
> 范围：M1 离线演示闭环、M2 内核深度补齐、M3 离线韧性验收，一次性完成，不留分期。
> 结论：**三个里程碑全部落地并通过统一门禁 `scripts/verify_offline.ps1`，11/11 门禁通过。**
>
> 后续：P0/P1 已在 M1–M3 之上一次性收口，统一门禁 `scripts/verify_p0_p1.ps1` 16/16 通过，证据见 [35-EOI-P0-P1试点与运营验收报告.md](./35-EOI-P0-P1试点与运营验收报告.md)。P2 生产运营收口见 [36-EOI-P2生产运营收口报告.md](./36-EOI-P2生产运营收口报告.md)，`scripts/verify_p2.ps1` 10/10 通过。本报告保留为离线阶段的历史验收记录。

## 1. 总体结果

| 里程碑 | 目标 | 状态 | 关键证据 |
|---|---|---|---|
| M1 | 一条命令 `demo-reset`、demo RBAC/临时数据契约、八类工作空间独立页面、UI E2E 与八页截图 | 完成 | `demo-reset` 输出 1.2.0/8 workspaces/2 contracts/2 connectors；`ui_full_e2e.mjs` 9 张截图、8 页可查询可执行 |
| M2 | 模型编译器 v2、体验 Schema v2、治理 PAP/PEP 与审批队列、Agent 本地 Tool Gateway、能力组合与数据质量/血缘 | 完成 | 新增 8 条 API 路径；`model_v2`、`quality`、`portfolio`、`toolgateway`、`approval` 单测通过；API 全量检查 9 项通过 |
| M3 | 006 表逐表 RLS、迁移 replay/回滚、Full EOI 备份恢复、Linux race、三领域包完整 EOI、统一门禁 | 完成 | `TestFullRLSMatrix` 21 表通过；`migrate -replay/-rollback` 实测；备份恢复后模型/实体可读；Linux `go test -race ./...` 全绿；三领域包 PG 全链路通过 |

统一门禁结果（`artifacts/verify_offline.json`）：

| 门禁 | 结果 | 用时 |
|---|---|---|
| build | pass | 31.30s |
| vet | pass | 15.94s |
| go_test（全量） | pass | 38.21s |
| rls_matrix | pass | 7.69s |
| domain_packs | pass | 9.88s |
| migration_replay | pass | 16.51s |
| backup_restore | pass | 16.56s |
| demo_reset | pass | 1.73s |
| api_full | pass | 2.92s |
| ui_e2e | pass | 30.94s |
| linux_race | pass | 0.03s（读取 Linux 报告） |

代码规模基线：44 个 `*_test.go`、115 个 `Test*` 函数；OpenAPI 77 条路径。

## 2. M1 离线演示闭环

### 2.1 一条命令重建

```powershell
cd E:\CodeHub\EOI-Core
.\bin\eoi-core-full.exe demo-reset `
  -dsn 'postgres://eoi_app:eoi_app@127.0.0.1:55432/eoi_core?sslmode=disable'
```

实测输出：`version 1.2.0`、`workspaces 8`、`contracts 2`、`connectors 2`、3 条 SalesOrder、2 个 fixture connector、2 次 sync、经营 goal/activity/task、Agent profile/run/proposal、策略/风险/信任/审批/委派/数据访问。

`demo.Reset` 幂等清空 `demo` 租户后重建，`demo.Verify` 断言 active model、3 条实体与 admin `data.read`。

### 2.2 demo RBAC 与临时数据契约

- admin 角色补 `sales_order.confirm`、`sales_order.fulfill` 等 19 项权限。
- 策略 `allow-data-read` 的 `Risk` 置空，`POST /data/access` 返回 `allowed=true`，PEP 同时校验角色权限与策略决策。
- 临时 connector 改为 `kind=fixture`，数据来自 `domainpacks/fixtures/*.json`；核心 `data` 包不再硬编码行业 fixture，改由 `data.SetFixtureDir` 在运行时注入目录。

### 2.3 八类工作空间独立页面

八种 kind：`executive / manager / employee / agent / capability / model_studio / operations / governance`。每类均由模型包生成 6 个 section：`metric / list / detail / form / actions / timeline`。

- 总览八卡可点击，跳转对应 workspace 并切到“工作区”。
- 工作区页展示 section pill、实体列表、详情字段与可用动作；实体列表自动选中首条实体。
- 支持 hash 恢复 `#ws=<id>`；新增 `GET /workspaces/{workspace}/schema`；新增 `GET /entities?entity_type=...`。
- 实体内列表/详情来自 PostgreSQL，动作点击走 Grant → Execute → 结果面板。

截图（`artifacts/`）：

| 页面 | 文件 |
|---|---|
| 八类总览 | `ui-full-overview.png` |
| Executive | `ui-ws-executive.png` |
| Manager | `ui-ws-manager.png` |
| Employee | `ui-ws-employee.png` |
| Agent | `ui-ws-agent.png` |
| Capability | `ui-ws-capability.png` |
| Model Studio | `ui-ws-model_studio.png` |
| Operations | `ui-ws-operations.png` |
| Governance | `ui-ws-governance.png` |

`scripts/ui_full_e2e.mjs` 断言八卡可点击、8 页 section 非空、实体列表可读、`ConfirmOrder` 可执行，并输出 `artifacts/ui_full_e2e.json`。实测执行 `SO-1003: draft → confirmed`。

## 3. M2 内核深度补齐

### 3.1 模型编译器 v2

- `CompileDetailed`：`validate → dependencies → digest(sha256)` 三阶段报告，含依赖目录与警告。
- `CheckCompatibility`：阻断实体/字段/状态/命令删除、字段类型变更、required 收紧。
- `DiffPackages`：新增 `entity_field`、`data_field`、`data_contract`、`agent`、`policy` 字段级变更。
- `CreateModelRelease` 对比 active model，不兼容发布直接 409。
- `POST /model-compile` 返回 compilation/compatibility/diff/impact。

### 3.2 体验 Schema v2

- `kernel.WorkspaceSection` 增加 list/detail/form/metric/timeline/actions 六类 section，`Validate` 校验字段与动作归属。
- `experience.View` 按权限投影 sections；API workspace 响应带 `kind`、`sections`，新增 schema 端点。
- demo 八工作空间均含 form section；UI 渲染 section pill、列表、详情、动作。

### 3.3 治理 PAP/PEP 与审批队列

- PAP：`POST /policies/simulate` 不落库计算策略决策。
- PEP：`DataAccess` 同时检查角色权限与 `DecidePolicy`，写 policy_decision 后走数据访问判定。
- 审批队列：新增 `POST /approvals/{approval}/decide`；迁移 007 增加 `status` 列，状态机 `pending → approved | rejected`；`ListApprovals` 返回真实状态。

### 3.4 Agent 本地 Tool Gateway / Sandbox

- 工具：`fixture.list`、`fixture.read`、`text.summarize`、`data.profile`。
- `fixture.read` 限定 `domainpacks/fixtures`、1 MiB、禁路径穿越；未知/空参数拒绝。
- `POST /agent-runs/{run}/tools/{tool}` 校验 run 状态、profile 工具白名单、预算，执行后记录 agent step。

### 3.5 能力组合与数据质量/血缘

- `BuildPortfolio`：按 quality → cost → risk 选择 provider，输出 bindings/gaps/total_cost；API `GET /capabilities/portfolio`。
- `Profile`：字段完整率、空值、去重、重复行；`SyncResult.Quality` 回填。
- `DiffContracts`：删除字段、类型变更、required 收紧阻断；`PutDataContract` 拒绝 breaking 变更。
- `BuildLineage`：contract → connector → sync → snapshot 图；API `GET /data/lineage`。

## 4. M3 离线韧性验收

### 4.1 006 表逐表 RLS

`TestFullRLSMatrix` 覆盖 006 的 21 张表，逐表检查 `relrowsecurity`、`relforcerowsecurity`、`tenant_isolation` policy；A/B 两租户各插 1 行后无过滤 `count(*)` 均只看到 1 行。真实 PostgreSQL 17 通过。

### 4.2 迁移 replay / 回滚

临时库 `eoi_verify_replay_*`：

1. `migrate -replay` 从零重建，得到 46 张 `eoi_auth/eoi_core` 表；
2. `migrate -rollback` 后表数 0；
3. 再次 `migrate` 正常重建。

### 4.3 Full EOI 备份恢复

- `pg_dump --format=custom --no-owner` 保留 ACL；SHA256 校验。
- 恢复到全新库后，`model_release_event` 有历史；启动服务读取 `sales_order@1.2.0`、8 workspaces、3 条 SalesOrder。
- 恢复脚本已修正为保留 ACL，避免 `eoi_app` 权限丢失导致启动失败。

### 4.4 Linux race

在 Linux（Go 1.24.0 linux/amd64，gcc 11.4）执行：

```bash
./scripts/verify_offline_linux.sh
```

`go build ./...`、`go vet ./...`、`go test -race -count=1 ./...` 全部通过，报告 `artifacts/linux-race.log` 含 `LINUX_RACE_OK`，无 `DATA RACE`/`--- FAIL`。

### 4.5 三领域包完整 EOI

`TestThreeDomainPacksThroughFullEOI` 对 `sales_order`、`service_ticket`、`equipment_maintenance` 各走完整路径：

model release → publish → activate → create entity → grant → execute → state → audit → 重启 `LoadActive` 后状态恢复。

三包均通过，证明同一核心可运行差异领域包。

### 4.6 统一门禁

```powershell
cd E:\CodeHub\EOI-Core
.\scripts\verify_offline.ps1
```

默认执行 11 项门禁；可选 `-SkipUI`、`-SkipBackup`、`-SkipLinuxRace`。门禁会自行启动临时服务/Chrome，结束后清理端口。

## 5. 新增 API 与 OpenAPI

新增 8 条路径，OpenAPI 已同步并 YAML 校验通过：

1. `GET /v1/tenants/{tenant}/entities`
2. `GET /v1/tenants/{tenant}/workspaces/{workspace}/schema`
3. `POST /v1/tenants/{tenant}/model-compile`
4. `GET /v1/tenants/{tenant}/capabilities/portfolio`
5. `GET /v1/tenants/{tenant}/data/lineage`
6. `POST /v1/tenants/{tenant}/policies/simulate`
7. `POST /v1/tenants/{tenant}/approvals/{approval}/decide`
8. `POST /v1/tenants/{tenant}/agent-runs/{run}/tools/{tool}`

## 6. 关键缺陷与修复

| 问题 | 修复 |
|---|---|
| `demo-reset` 首次失败 `unknown attribute id on SalesOrder` | seed map 删除 `id` |
| `data.access` 返回 false | admin 补 `data.read`；allow 策略 `Risk` 置空 |
| 八工作空间页面重复渲染列表 | `loadEntityList` 增加请求序号，丢弃过期响应 |
| 工作区列表不自动加载详情 | 列表返回后自动选中首条实体 |
| 工作区切换沿用上一个实体 ID | 切换 workspace 时清空 entityId |
| fixture 路径错误 | `SetFixtureDir(filepath.Join(filepath.Dir(basePath), "fixtures"))` |
| 核心 `data` 包含行业 fixture 触发领域中立测试 | 改为运行时加载 `domainpacks/fixtures` |
| 模型注释含 `inventory` 触发禁词测试 | 改为 `catalog` |
| `text.summarize` 空参数未拒绝 | 改为类型断言，空串报错 |
| 审批拒绝被记为 pending | 迁移 007 增加 `status`，决策写 rejected |

## 7. 边界与未纳入项

- Agent Runtime 仍是确定性本地工具，无真实 LLM、外部 Tool Gateway/远程沙箱。
- 八工作空间当前共用 `SalesOrder` 实体类型，以角色字段、section 和动作区分页面；未拆成八个独立实体类型。
- 体验 Schema 的 form section 已由模型包生成并在 schema 中返回，UI 以只读详情为主，尚未做通用表单编辑器。
- 真实 OIDC IdP、Stripe live、自动 failover、PKCS#11/HSM 仍为外部集成项。
- Connector 自定义 header 尚未加密持久化。

## 8. 产物索引

| 产物 | 路径 |
|---|---|
| 统一门禁报告 | `EOI-Core/artifacts/verify_offline.json` |
| API 全量检查 | `EOI-Core/artifacts/api_full_check.json` |
| UI E2E | `EOI-Core/artifacts/ui_full_e2e.json` |
| 八页截图 | `EOI-Core/artifacts/ui-ws-*.png`、`ui-full-overview.png` |
| Linux race | `EOI-Core/artifacts/linux-race.log` |
| 备份文件 | `EOI-Core/artifacts/backups/eoi-core-*.dump` + `.sha256` |
| 门禁脚本 | `EOI-Core/scripts/verify_offline.ps1`、`verify_offline_linux.sh` |
| API 检查脚本 | `EOI-Core/scripts/api_full_check.ps1` |
| UI E2E 脚本 | `EOI-Core/scripts/ui_full_e2e.mjs` |
