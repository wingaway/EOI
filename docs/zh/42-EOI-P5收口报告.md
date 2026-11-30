# EOI P5 收口报告

> 日期：2026-11-30  
> 代码：`E:\CodeHub\EOI-Core`  
> 计划：`41-EOI哲学一致性审计与P5计划.md`  
> 证据：`artifacts/p5_verification.json`、`artifacts/p5-verify-full.log`  
> 服务：`http://127.0.0.1:18100`，P5 二进制 pid `4576`

## 1. 结论

P5-A 与 P5-B 的计划范围已落地并通过 live 门禁：**9 个步骤、42 项检查、`ok=true`**。P5 解决的不是“再加几个页面”，而是把智能层放回 EOI 的责任链，把组织、设备、能力共享放回租户与授权边界。

> P7 更新：本报告验收时组织树/设备 Registry/能力网络仍是运行时内存态。`44-EOI-P7收口报告.md` 已将其 PostgreSQL 化，并通过跨重启/双实例/RLS 验收；P5 的设备离线 Grant/outbox/sync、组织运行时接入、能力网络 SLO/组合器仍是后续边界。

核心结论：

- AI 只能产出 `understanding`、`draft`、`analysis`；草稿状态固定为 `proposed`，不自动发布。
- Agent 提案与模型草稿都要求自然人 `AccountableOwner`；`agent:*`、`bot:*`、`service:*`、`system:*` 一律拒绝。
- 设备离线动作只能使用在线预发的 Grant；五项本地检查、额度耗尽、结果未知不自动重试。
- 跨租户能力只有显式 `Share` 后可见；撤销后立即消失。
- 新增制造、零售两份领域包，核心零行业改动，六份包全部通过八阶段编译/EOM 校验。

## 2. 交付清单

### 2.1 P5-A Enterprise Intelligence

| 工作包 | 代码/交付 | 验证 |
|---|---|---|
| A1 Understanding | `internal/intelligence/enterprise.go`：`Source/Fact/Gap/Understanding`、九域覆盖、来源校验、文档保守抽取 | 缺源事实拒绝；九域覆盖固定 9 项；缺口显式返回 |
| A2 Model Draft | `DraftModel`：九域 EOM + 最小实体/命令/能力/指标/工作空间骨架，调用 `model.CompileDetailed` | 八阶段编译通过；`status=proposed`；`digest` 存在；无发布 API |
| A3 Analysis | `internal/intelligence/analysis.go`：Objective/Actual/Guardrail/Task/Unknown→Findings | 任务完成但实际 80/目标 100 时 `goal_met=false`；发现带 `metric:` 证据 |
| A4 LLM/Evaluation | `internal/intelligence/llm.go` OpenAI-compatible JSON 适配器；`evaluation.go` 6 项行为评估 | 仅 https 或 loopback；假服务测试；评估 6/6，`failed=0` |
| A5 Tool Gateway | `internal/toolgateway/toolgateway.go`：`NewProduction`、开发工具显式开关、外部 HTTP 工具白名单 | 生产 `/tools` 只剩 `data.profile`；非白名单域名/重定向/超限拒绝 |

### 2.2 P5-B 组织、设备、网络与跨行业

| 工作包 | 代码/交付 | 验证 |
|---|---|---|
| B1 组织树 | `internal/organization/tree.go`：Node CRUD、父子继承、循环拒绝、租户隔离、能力 scope | 子节点继承根包；父节点有子时删除 400；跨租户节点 404 |
| B2 设备 Runtime | `internal/device/device.go`：Registry/Trust/Heartbeat、OfflineGrant、LocalAgent、五项检查、ServerSync 幂等 | ack→unknown→budget exhausted；同步 replay 全部 accepted |
| B3 能力网络 | `internal/capability/network.go`：Offer/Share/Revoke、显式可见 | 分享前不可见；分享后可见；撤销后不可见 |
| B4 领域包 | `domainpacks/manufacturing.json`、`retail.json` | 六份包 validate 通过；未知 EOM 引用前缀负例失败 |
| B5 API/门禁 | `internal/api/p5.go`、`scripts/verify_p5.ps1`、`artifacts/p5_verification.json` | 9 步 / 42 检查 / `ok=true` |

### 2.3 修改与删除项落地情况

| ID | 状态 | 说明 |
|---|---|---|
| M6 智能层缺失 | ✅ 已修改 | Understanding/Draft/Analysis/LLM/Evaluation 已落地 |
| M7 Agent 无责任主体 | ✅ 已修改 | `Proposal.AccountableOwner`；`agent_proposal.accountable_owner`；缺省拒绝 |
| M8 EOM 未知前缀放行 | ✅ 已修改 | `validateEOMRef` 改为显式 kind 白名单；负例验证 |
| D1 生产 fixture 工具 | ✅ 已删除 | `NewProduction` 默认不注册 `fixture.*`/`text.summarize` |
| D4 未知 EOM 前缀静默放行 | ✅ 已删除 | 同上 |
| M1 Task/Execution 分离 | ◐ 未闭合 | Task 仍带执行字段；`operating_execution` 表仍只读 |
| M2 Adapter 进入真实执行 | ◐ 未闭合 | `PG Execute` 仍直接执行；Adapter 只在 registry |
| M3 unknown 自动入队 | ◐ 未闭合 | 仍由 API 手动上报 |
| M4 Contract evidence/cost/quality | ◐ 未闭合 | Contract 仍是 I/O + SLA 为主 |
| M5 事件持久化/RoleSchema UI | ◐ 未闭合 | EventLog 仍内存；RoleSchema 未接 UI |
| M9 SCIM/计费 API | ◐ 未闭合 | 仍停留库层与测试 |
| M10 Grafana/on-call | ◐ 未闭合 | 仍本地 receiver |
| D2 Task 执行字段删除 | ◐ 未执行 | 为避免破坏旧 API/UI，保留并标注迁移到 Execution |
| D3 行业页面导航 | ✅ 边界保持 | 核心无行业页面；行业仅领域包/夹具 |

## 3. 门禁与证据

`scripts/verify_p5.ps1` 覆盖：

1. `build`
2. `go_tests_p5`（kernel/model/intelligence/organization/device/capability/toolgateway/api/pg）
3. `p5a_domain_packs`（六包 + 未知 EOM 引用负例）
4. `p5a_understanding_and_draft`
5. `p5a_analysis`
6. `p5a_tools_production_allowlist`
7. `p5b_organization_inheritance`
8. `p5b_device_offline_runtime`
9. `p5b_capability_network`

结果：`artifacts/p5_verification.json` 中 `ok=true`，`steps=9`，`checks=42`；完整输出 `artifacts/p5-verify-full.log`。全量 `go test -count=1 ./...` 与 `go vet ./...` 通过，证据 `artifacts/p5-go-test-full.log`、`artifacts/p5-go-vet.log`。修复了服务运行期间 `pg` 测试与 live provider worker 争抢 outbox 的竞态：`provider.Worker` 增加可选 `TenantID`，`pg.Service.ClaimJobs` 支持租户过滤，生产跨租户路径保持默认。

P5 后回归：`verify_p4.ps1 -SkipBuild -SkipGoTests` 返回 `ok=true`（6 步），证据 `artifacts/p4_verification.json`；`verify_p3b.ps1 -RequireDrill` 返回 `ok=true`（16 步），证据 `artifacts/p3b_verification.json`。日志 `artifacts/p4-regression.log`、`artifacts/p3b-regression.log`。

## 4. 环境与数据变更

- `internal/pg/migrations/011_p5.sql`：`agent_proposal.accountable_owner`。
- `deploy/local-pilot.env` 与 `cmd/eoi-core/serve.go` 静态权限新增 P5 的 `intelligence.*`、`organization.*`、`device.*`、`capability.network.*`。
- `internal/demo/demo.go` 同步新增 P5 权限，保证 `demo-reset` 后演示账号仍可验收。
- demo 租户的 `role_permission` 已补 P5 权限；`allow-demo-actions` 策略同步补充。
- P5 服务二进制已重建并重启；pid `4576`，日志 `artifacts/p5-serve.log`、`artifacts/p5-serve.err.log`。P5 门禁在服务运行时完成 build + 9 包测试 + live，pg 测试与服务 worker 已通过 `Worker.TenantID` 隔离，不再争抢同一 outbox。

## 5. 明确边界

- 未接真实外部 LLM 供应商密钥；只提供 OpenAI-compatible 适配器与假服务评估。
- 未实现 Rust Device Runtime 二进制；先落地 Go 协议层与离线语义。
- 组织树、设备 Registry、能力网络目前是 P5 运行时内存态；服务重启丢失，尚未进 PostgreSQL/多实例共享。
- AI 草稿不会自动发布；仍需人工批准与既有模型发布链路。
- M1/M2/M3/M4/M5/M9/M10 属于 P6 收口，不在本报告宣称“已完成”。

## 6. 哲学对齐

| 原理 | P5 对应 |
|---|---|
| R1 能力为组织基础 | Capability Network 以 Offer/Share 为单位，不以部门为单位 |
| R2 目标先于组织 | Draft 从理解生成 Initiative 与目标骨架；不由固定 TaskSpec 驱动 |
| R3 AI 不能成为责任主体 | Draft/Agent Proposal 强制自然人 owner |
| R4 授权代替审批 | 设备离线仅使用预发 Grant；网络共享是显式授权边 |
| R5 结果衡量价值 | `AnalyzeBusiness` 以 Metric/Target/Actual 判定，任务完成不等于 GoalMet |
| R6 核心抽象、行业进包 | 制造/零售零核心改动通过编译 |
| R7 模型不可变 | 草稿只编译为 `proposed`，不自动发布 |
| R8 结构/行为/目标分离 | Understanding 是事实，Draft 是结构，Analysis 是经营结果，三者不混写 |
| R9 Task/Execution/Session | P5 未关闭 M1/M2，继续在 P6 完成 |
| R10 设备不自动重试、离线不扩权 | LocalAgent 五项检查、unknown 不重试、Grant 额度/过期硬限制 |

## 7. 下一步

P6 优先级建议：

1. M1/M2：`operating_execution` 写入路径 + Adapter 真实分发，把 Task 与 Execution 拆干净。
2. M3/M4：worker unknown 自动入队；Contract 增加 evidence/cost/quality 与 Binding 有效期。
3. P5 运行时持久化：组织树、设备 Registry、Grant、能力网络进 PostgreSQL 并做 RLS/多实例。
4. M5：EventLog 持久化/CDC 边界；RoleSchema 接 UI。
5. P3 残留：Grafana 常驻、真实 on-call、SCIM API/DB/OIDC、HSM/failover。
