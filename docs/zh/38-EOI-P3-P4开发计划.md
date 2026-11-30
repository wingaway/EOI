# EOI P3/P4 开发计划

> 版本：2026-11-30  
> 前置：`37-EOI应然系统与差距矩阵.md`  
> 原则：**先收口已暴露的运营正确性，再补核心语义；每个批次独立验收，不把“能演示”当成“已完成”。**

## 0. 当前基线

- 代码：`E:\CodeHub\EOI-Core`；文档：`E:\CodeHub\EOI`。
- P0/P1 门禁 16/16；P2 门禁 10/10；P3-A 门禁 7/7。
- 2026-11-30 本轮已落地 P4-A/B/C/D/E 与 P3-B/C/D 的当前可落地核心，`verify_p4.ps1 -SkipBuild -SkipGoTests` 返回 `ok=true`，证据 `artifacts/p4_verification.json`；P3-B `verify_p3b.ps1 -RequireDrill` 返回 `ok=true`，证据 `artifacts/p3b_verification.json`。
- 2026-11-30 P5-A/B 计划范围已落地并 live 验收：`verify_p5.ps1` 返回 `ok=true`（9 步 / 42 检查），证据 `artifacts/p5_verification.json`、`artifacts/p5-verify-full.log`；详见 `42-EOI-P5收口报告.md`。
- 当前测试基线以 `go test ./...` / `go vet ./...` 为准；本轮新增测试函数未重新汇总为固定计数，文档不再引用旧“46 文件 / 125 函数”作为当前值。
- 18100 服务运行 P5 二进制（pid 4576）；PostgreSQL 55432、Dex 5556 正常。
- P3-A 证据：双实例暂停传播 15.0ms / 10.4ms，恢复传播 10.1ms / 10.4ms，SLO 2.5s。

## 1. 排期逻辑

| 轨道 | 目标 | 批次 |
|---|---|---|
| **运营正确性** | 多租户可安全运营 | P3-A/B/C 已完成核心；P3-D 部分完成 |
| **核心语义** | 让 EOI 真正成为“模型驱动的经营系统” | P4-A/B/C/D/E 为主线 |
| **智能与规模化** | 企业理解、跨组织、设备与离线 | P5 |

优先级判断：

1. **核心阻断优先于运营优化**：编译器/EOM、经营编排、EEP、能力契约决定产品是否成立。
2. **已暴露的运营缺陷先收口**：P3-A 是 P2 留下的每请求查询与传播不确定问题，已先行完成。
3. **外部依赖后置**：企业 IdP/SCIM、HSM、真实 LLM、跨区域多活需要外部环境与采购，不阻塞核心语义批次。
4. **每批必须有一个可重复门禁**：脚本 + 证据 JSON + 文档，不接受“手工点过”。

## 2. 批次总表

| 批次 | 状态 | 范围 | 交付物 | 验收 |
|---|---|---|---|---|
| **P3-A** | ✅ 已完成 | 租户状态 TTL 缓存、并发回源合并、LISTEN/NOTIFY 跨实例失效、失败关闭、缓存指标 | `internal/tenantstatus`、`verify_p3a.ps1`、`p3a_verification.json` | 7/7；双实例暂停/恢复 ≤2.5s |
| **P4-A** | ✅ 已完成 | 编译器八阶段、EOM 包、类型/语义/策略/测试/打包、模型包签名边界 | `internal/kernel/eom.go`、`internal/model/compiler.go`、`signing.go`、`all_packs_test.go` | 八阶段报告完整；四份领域包全部通过；签名/验签与打包通过 |
| **P4-B** | ✅ 已完成（核心） | Objective → Activity → Task；目标分解、能力匹配、Outcome 实际值、护栏、归因 | `internal/operating/objective.go`、`operating_objective.go`、`008_p4b.sql`、objectives/actual API | 输入目标 + 约束生成任务图；Outcome 由实际值判定；live goal_met=true |
| **P4-C** | ✅ 已完成（核心） | EEP Session/Event/Evidence；四类 Adapter registry；unknown-result 人工兜底；SoD/四眼 | `internal/eep/session.go`、`service_eep.go`、`009_p4c.sql`、`governance/change.go`、EEP API | 每次执行有 Session/证据；unknown 可上报/resolve；SoD 400 可验证 |
| **P4-D** | ✅ 已完成（核心） | Capability Contract I/O schema、SLA、重试、依赖、兼容性 | `internal/capability/contract.go`、`010_p4d.sql`、capability definitions API | 契约可校验并持久化；同 major 破坏性变更拒绝；live 9.0.1 400 |
| **P4-E** | ✅ 已完成（核心） | 数据事件接入/replay、字段血缘；角色级体验 schema | `internal/data/events.go`、`internal/experience/experience.go`、data events API | 事件可回放；字段血缘可查；角色 schema 单测通过 |
| **P3-B** | ✅ 核心完成 | Prometheus/Alertmanager/Grafana 常驻、SLO 告警演练、on-call 手册 | `alertmanager.yml`、`start_observability.ps1`、`verify_p3b.ps1`、`alert_receiver.ps1`、README；Prometheus 3.5.0 + Alertmanager 0.28.1 | promtool/amtool 通过；target up；drill firing→resolved 已投递；服务重启后 target 仍 up；Grafana 导入待验证 |
| **P3-C** | ✅ 已完成（核心） | 审计异步归档、WORM 标记、重试、导出任务 API | `internal/auditarchive`、`api/archive.go`、audit exports API | 202 不阻塞；job succeeded + WORM=true；Store 仍为内存 |
| **P3-D** | ◐ 部分完成 | 企业 IdP/SCIM、HSM/PKCS#11、自动 failover；税务/退款/催收/自助注册 | `enterprise/scim.go`、`billing/rules.go` 及测试 | SCIM 与商务规则库完成；API/DB/HSM/failover 未接 |
| **P5-A** | ✅ 已完成（核心） | 企业理解、模型草稿、经营分析；OpenAI-compatible LLM 适配器、评估集、外部 Tool Gateway 白名单 | `intelligence/enterprise.go`、`analysis.go`、`llm.go`、`evaluation.go`、`toolgateway` 外部工具、P5 API | 九域缺口/八阶段草稿/证据发现；评估 6/6；生产 fixture 移除；`verify_p5.ps1` 通过 |
| **P5-B** | ✅ 已完成（核心） | 组织树与模型继承、跨租户能力网络、Device Registry/Local Agent 离线、制造/零售领域包、P5 API/门禁 | `organization/tree.go`、`device/device.go`、`capability/network.go`、`manufacturing.json`、`retail.json`、`api/p5.go` | 组织继承/隔离；离线 ack/unknown/budget/幂等；显式共享可见；六包八阶段通过；9 步 / 42 检查 `ok=true` |

## 3. P4-A 模型编译器与 EOM（已完成实施记录）

> 本节保留批次设计，状态已由“下一批”更新为“已完成”；实际交付与证据见 `37` 的 `3.5` 和 `artifacts/p4_verification.json`。

### 3.1 为什么先做

当前 `CompileDetailed` 只记录 `validate / dependencies / digest` 三个阶段，`CheckCompatibility` 是独立函数；这不足以支撑文档中的“八阶段编译”。没有类型/语义/策略/测试/打包，模型包只是一个带摘要的 JSON，无法承担生产模型变更。

### 3.2 工作分解

| 工作包 | 内容 | 验收 |
|---|---|---|
| A1 阶段框架 | `CompileDetailed` 输出固定八阶段，状态 `passed/failed/skipped`，失败即拒绝编译 | 四份领域包八阶段全部可见；失败阶段有可读原因 |
| A2 类型检查 | 属性/关系/命令输入/枚举/表达式类型；非法类型、未知实体、未知状态、未知能力引用 | 新增负例：错误类型、悬空关系、命令目标不存在 |
| A3 语义验证 | 初始状态可达、命令 From/To 合法、状态可达性、重复命令、目标/能力引用 | 负例：不可达状态、非法迁移、目标引用缺失 |
| A4 治理检查 | 高风险命令是否要求审批、通配权限、Agent 工具/预算、策略引用 | 负例：高风险无审批、通配权限、未知策略 |
| A5 兼容性与测试 | 复用 `CheckCompatibility`；生成模型测试基线（类型/状态/命令/目标/权限） | 基线版本可比较；破坏性变更被拒绝 |
| A6 打包 | 规范 JSON、SHA-256、包元数据、签名边界（先留接口，不接 HSM） | 重复编译同摘要；篡改包被拒绝 |
| A7 EOM 包 | 九域最小 schema：战略、客户、产品、供应、生产、营销、组织、财务、治理；与 `kernel.Package` 的映射 | EOM 包可校验；九域缺口报告；不把行业词写入核心 |

### 3.3 不在本批

- 不接真实 HSM/PKCS#11；只定义签名接口与验签边界。
- 不做模型自动生成（P5-A）；只做确定性编译与校验。
- 不重写四份领域包；先保证现有包全部通过新增阶段。

## 4. 后续批次的关键设计

### P4-B 经营运行时

- 新增 `Objective / Activity / Task / Execution` 四层对象，Task 只描述“要做什么”，Execution 描述“谁在什么授权下怎么做”。
- `Planner` 增加 `PlanFromObjective(goal, constraints, capabilities)`：按能力和依赖生成任务图，不再要求调用方传 TaskSpec。
- 增加调度器：就绪任务、优先级、SLA、重试、异常升级、人工接管。
- Outcome 记录 Metric/Target/Actual/Variance，不只统计任务数量。

### P4-C EEP + 治理

- 增加 `Session` 状态机：requested → granted → running → succeeded/failed/unknown → compensated。
- 增加 `Event` 与 `Evidence`：每次执行有输入摘要、Grant、Handler、输出、证据引用。
- 四类 Adapter 共用一套接口：Human / Agent / Software / Device；Adapter 只负责执行，不负责授权。
- unknown-result 必须进入人工兜底队列，不能自动重试写操作。
- 治理同批补齐 SoD/四眼、模型变更独立审批、委托撤销与范围约束、审计 WORM 边界。

### P4-D 能力网络

- Manifest 增加 `input_schema / output_schema / evidence_schema / risk / cost / quality`。
- Binding 持久化，记录选择理由、版本、有效期、降级策略。
- 增加组合器（串行/并行/条件）、运行监控（成功率/时延/成本）、评价（质量/覆盖率/缺口）。
- 能力 Map/Portfolio/Strategy 三视图共用同一份契约数据。

### P4-E 数据与体验

- 数据侧补事件接入/CDC、API Gateway、字段级血缘、访问用途审计；连接器从轮询扩展到事件驱动。
- 体验侧补角色级字段/动作 schema，八工作空间全部由模型投影，核心 UI 去掉行业页面与固定字段。
- 验收：事件可回放；字段血缘可查；同一对象在不同角色下展示不同字段/动作。

## 5. 执行规则

1. **一个批次一个门禁**：新增 `scripts/verify_p4a.ps1` 等，证据写 `artifacts/*_verification.json`。
2. **先负例后正例**：编译器/EEP/能力契约必须先证明“坏模型会被拒绝”，再证明“好模型能运行”。
3. **不破坏历史实例**：模型包不可变；升级只新增版本；历史实例保留原版本。
4. **核心零行业词**：新增 schema/API 必须通过 `CORE-001` 扫描；行业词只进领域包。
5. **外部依赖不阻塞**：HSM、企业 IdP、真实 LLM、跨区域多活可后置；不以“外部没到位”为由跳过核心语义。
6. **文档与代码同批**：每批完成后更新 `README`、`31`、`37` 和本计划的状态列。

## 6. 本轮执行记录

- 已完成 P3-A：`internal/tenantstatus`（缓存、并发合并、LISTEN/NOTIFY、指标）、`verify_p3a.ps1`、`p3a_verification.json`。
- 双实例 live 验证：暂停 15.0ms / 10.4ms，恢复 10.1ms / 10.4ms；SLO 2.5s。
- 已完成 P4-A：八阶段编译器、EOM 九域、canonical artifact + SHA-256 + immutable、HMAC-SHA256 签名/验签；四份领域包全部通过（`clinic_pilot 1.0.0 048f0d57d96d`、`equipment_maintenance 1.0.0 8962f3615aaf`、`sales_order 1.0.0 31a1e3241be6`、`service_ticket 1.0.0 953d16c68aa3`）。
- 已完成 P4-B：`PlanFromObjective` 目标→活动→任务图、provider 质量/成本/风险选择、Outcome Metric/Target/Actual/Variance、guardrail/attribution、持久化与 API；live `verify-grow-20261130_101143` 生成 2 任务，actual 1200 / target 1000，goal_met=true。
- 已完成 P4-C：Session 四事件 + runtime_event 证据、UnknownQueue、四类 Adapter registry、变更四眼审批与 SoD；live `session:demo:verify-p4c-exec-20261130_101143` succeeded，unknown open→resolve。
- 已完成 P4-D：Contract schema/SLA/retry/dependency 持久化与同 major 兼容性阻断；live `sales.confirm` 9.0.0 写入，9.0.1 删除 order_id 返回 400。
- 已完成 P4-E：事件 upsert/delete/snapshot + 序列号 + replay、字段血缘、角色 schema；live `verify-event-20261130_101143` replay count 1。
- 已完成 P3-C：审计异步导出 Job/Worker、202 返回、SHA-256、WORM=true、最多 3 次重试；live `audit-export-1` succeeded。
- P3-B：Prometheus 3.5.0 + Alertmanager 0.28.1 已 live 常驻；`promtool check config`/`check rules`、`amtool check-config` 通过，target up=1；drill 告警 firing→resolved 已真实投递本地 webhook，eoi-core 重启后 target 仍 up；证据 `p3b_verification.json`、`p3b-alert-receiver.jsonl`。Grafana server 导入仍待验证。
- P3-D：已补齐 SCIM Directory 与税务/退款/催收/注册规则库；API/DB/HSM/自动 failover 未接。
- 门禁：`verify_p4.ps1 -SkipBuild -SkipGoTests` 返回 `ok=true`，证据 `artifacts/p4_verification.json`。
- 已完成 P5-A：`intelligence/enterprise.go` 理解（来源/事实/九域缺口）、`DraftModel` 九域 EOM + 八阶段编译（`proposed`）、`AnalyzeBusiness` 证据发现；`llm.go` OpenAI-compatible 适配器；`evaluation.go` 6 项评估全通过；`toolgateway` 生产 fixture 移除 + 外部 HTTP 白名单。
- 已完成 P5-B：`organization/tree.go` 父子模型继承与租户隔离；`device/device.go` Registry/LocalAgent/离线 Grant/幂等 outbox；`capability/network.go` 显式共享网络；新增 `manufacturing.json`、`retail.json`；`api/p5.go` 暴露全部 P5 路由。
- P5 门禁：`verify_p5.ps1` 返回 `ok=true`，9 步 / 42 检查，证据 `artifacts/p5_verification.json`、`artifacts/p5-verify-full.log`；报告 `42-EOI-P5收口报告.md`。
- P5 后回归：`verify_p4.ps1 -SkipBuild -SkipGoTests` 6 步 `ok=true`；`verify_p3b.ps1 -RequireDrill` 16 步 `ok=true`。
- 下一步（P6）：M1 Execution 持久化、M2 Adapter 真实分发、M3 worker unknown 自动入队、M4 Contract evidence/cost/quality、M5 EventLog 持久化/角色 UI、P5 运行时 PG 化、P3-B Grafana/on-call、P3-D SCIM/HSM。
