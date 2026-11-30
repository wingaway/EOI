# EOI · Enterprise Operating Intelligence

> **用一套元模型描述所有企业，用 AI 理解具体企业，用编译器验证模型，用统一运行时执行业务。**
>
> 从「为每个行业写一套 ERP」，走向「一套架构运行所有企业模型」。

当前版本 **v3.1（2026-11-30）**：通用内核 `E:\CodeHub\EOI-Core` 已从 0 建立，完成 Phase 0–8，并推进到**无 Docker 的原生商业基线 + EOI Kernel v1.1（八模块最小闭环，语义闭环 v1 由 P8 补齐、P9 闭合残余，见 47 号报告）+ M1–M3 离线演示与韧性验收 + P0/P1 真实试点与运营验收 + P2 生产运营收口 + P3-A 租户状态缓存 + P3/P4 核心语义与运营收口**。当前全量 `go test ./...`、`go vet ./...` 通过；测试文件/函数数随批次增长，主线以命令结果为准。真实 PostgreSQL 17 持久化、RLS、Grant、幂等执行、审计链与干净数据库迁移已验收；OIDC 授权码登录、套餐/配额/计费/平台运营、Stripe 发票支付、KMS、Provider outbox worker（公平 claim + dead_letter）、PostgreSQL 共享限流、版本化发布/回滚、告警 Webhook、nginx 与 systemd 原生部署、HA/PITR 脚本已完成；完整 EOI 的模型发布/灰度/回滚、经营运行时、能力地图、数据契约/连接器/同步/访问、Agent Runtime、策略/风险/信任/审批/委派、八类工作空间均有 PostgreSQL 持久化、HTTP API、UI 与集成测试；同一套核心运行 `sales_order`、`service_ticket`、`equipment_maintenance` 三份初始差异领域包，P0 试点新增 `clinic_pilot`，现共四份，核心零行业语义。M1–M3 已一次性收口：`demo-reset` 一条命令重建演示、八工作空间独立页面与八页 UI E2E、模型编译器 v2/体验 Schema v2/治理 PAP-PEP/本地 Tool Gateway/能力组合与数据血缘、006 表逐表 RLS、迁移 replay 回滚、Full EOI 备份恢复、Linux race 与三领域包完整 EOI，统一入口为 `scripts/verify_offline.ps1`（11/11 门禁通过）。P0/P1 已一次性收口：模型驱动可编辑表单、八类工作空间真实分化、真实只读 PostgreSQL 连接器、Dex 真实 OIDC 登录、口腔门诊 20 条真实数据试点闭环；Prometheus 指标与结构化 Trace、keyset 分页与 600/24 负载、隔离集群 HA promote、每日备份与恢复演练、KMS 凭据加密与安全复查，统一入口为 `scripts/verify_p0_p1.ps1`（16/16 门禁通过），详见 [35-EOI-P0-P1试点与运营验收报告.md](./35-EOI-P0-P1试点与运营验收报告.md)。P2 已收口租户暂停强制生效、审计链 JSON/CSV 导出、OIDC 角色去重与 SLO 告警/运行手册，统一入口为 `scripts/verify_p2.ps1`（10/10 门禁通过），详见 [36-EOI-P2生产运营收口报告.md](./36-EOI-P2生产运营收口报告.md)。P3-A 已收口租户状态 2s TTL 缓存、并发回源合并、PostgreSQL LISTEN/NOTIFY 跨实例失效与缓存指标，双实例暂停/恢复传播 10.1–15.0ms，统一入口为 `scripts/verify_p3a.ps1`（7/7 门禁通过），详见 [39-EOI-P3-A租户状态缓存与传播SLO报告.md](./39-EOI-P3-A租户状态缓存与传播SLO报告.md)。P4-A/B/C/D/E 与 P3-B/C/D 已按 [38-EOI-P3-P4开发计划.md](./38-EOI-P3-P4开发计划.md) 落地核心：八阶段编译/EOM、目标驱动经营、EEP Session/证据、能力契约、数据事件回放/字段血缘/角色 schema、审计异步归档、Prometheus/Alertmanager 告警投递、SCIM/商务规则库；P4 门禁 `verify_p4.ps1` 返回 `ok=true`，P3-B 门禁 `verify_p3b.ps1 -RequireDrill` 返回 `ok=true`，详见 [40-EOI-P3-P4收口报告.md](./40-EOI-P3-P4收口报告.md)。P5-A/B 已按 [41-EOI哲学一致性审计与P5计划.md](./41-EOI哲学一致性审计与P5计划.md) 落地企业理解/模型草稿/经营分析、OpenAI-compatible LLM 适配器与 6 项评估、外部 Tool Gateway 白名单、组织树与模型继承、跨租户能力网络、Device Registry/Local Agent 离线协议、制造/零售领域包；`verify_p5.ps1` 返回 `ok=true`（9 步 / 42 检查），证据 `artifacts/p5_verification.json`，详见 [42-EOI-P5收口报告.md](./42-EOI-P5收口报告.md)。P6 已闭合审计项 M1/M2/M3/M4/M5/M9/M10，并执行 D2：Task 删除全部执行字段，执行事实归 `operating_execution`；PG 执行适配器、worker 终态 unknown 自动入队、契约 evidence/cost/quality 与 Binding 持久化（理由/版本/有效期）、持久化 EventLog 与 RoleSchema、SCIM API、Grafana 与 on-call relay 均 live。`scripts/verify_p6.ps1` 返回 `ok=true`（8 步 / 36 检查），全量 `go test -count=1 ./...` 与 `go vet ./...` 通过，详见 [43-EOI-P6收口报告.md](./43-EOI-P6收口报告.md)。P7 已把 P5 的组织树、设备 Registry、跨租户能力网络 offer/share 持久化到 PostgreSQL，通过跨重启、双实例一致性与租户 RLS 验收；`scripts/verify_p7.ps1` 返回 `ok=true`（6 步 / 19 检查），详见 [44-EOI-P7收口报告.md](./44-EOI-P7收口报告.md)。P7 关闭的是持久化，不是组织/设备/能力网络的完整语义；对 EOI 的理解与程序偏差审计见 [45-EOI理解与现有程序偏差审计.md](./45-EOI理解与现有程序偏差审计.md)。P8 已按 45 的五步把模型语义、编译器真验证/签名、Grant 授权链、EEP Session 全生命周期、目标→能力→结果闭环落进运行时；`scripts/verify_p8.ps1` 返回 `ok=true`（6 步 / 24 检查），全量 `go test ./...`（36 包）与 `go vet ./...` 通过，详见 [46-EOI-P8五步收口报告.md](./46-EOI-P8五步收口报告.md)。P8 是语义闭环 v1，不是完整 EOI；组织级治理、异步 Session、事实自动归集、设备物理执行与能力网络智能仍未闭合。P9 已把 46 第 4 节的代码可闭合项接进主链路：ERL 函数/时间、发布单次编译、严格签名先验签、Grant 多审批/委托链/累计限额、异步 Session 与失败审计 spool、经营事实自动归集、模型变更 apply/rollback、Provider SLO/健康回退、组织策略/配额、设备 capabilities/challenge 与离线 PG、理解/草稿持久化；`scripts/verify_p9.ps1` 返回 `ok=true`（10 步 / 79 检查，run `p9v-190707`），全量 `go test ./... -count=1` 与 `go vet ./...` 通过，详见 [47-EOI-P9闭环报告.md](./47-EOI-P9闭环报告.md)。P10 已把 P9 后审计的 P0–P2 代码缺口接进主链路：执行闭环回写/依赖解锁/目标重算、能力契约双端校验、EOM 语义源、企业理解与模型草稿接 LLM 并回退、Agent 自治循环、审计 WORM 文件存储与 RLS 补表、Provider/async 租约 fencing、模型变更派生 release 与实例版本迁移、组织成员、设备 Ed25519 challenge 单次验签、席位/feature/订阅发票门禁与测试库隔离；`scripts/verify_p10.ps1` 返回 `ok=true`（10 步 / 20 检查，run `p10-20261130223921`），全量 `go test ./...`（36 包）与 `go vet ./...` 通过，P9 门禁复跑仍为 10 步 / 79 检查，详见 [48-EOI-P10执行闭环报告.md](./48-EOI-P10执行闭环报告.md)。P11 已关闭三项工程债：试点库从 394 个租户清理到只剩 `clinic`、`demo`（删除 392 个测试前缀租户，删除前全库备份）；`provider_connection` 成为唯一传输事实源并自动投影能力 offer，`020` 迁移回填并清理 orphan http offer；新增 `eoi-core preflight` 生产配置门禁，`serve` 在 `EOI_ENV=production` 时拒绝默认令牌/本地 KMS/未签名模型/缺失审计归档等不安全配置；同时修复 P9 重复 apply 的模型版本主键冲突。`scripts/verify_p11.ps1` 返回 `ok=true`（7 步 / 19 检查，run `p11-20261130234614`），全量 `go test ./...`（37 包）与 `go vet ./...` 通过，P9 复跑 10 步 / 79 检查，详见 [49-EOI-P11试点洁净与生产门禁报告.md](./49-EOI-P11试点洁净与生产门禁报告.md)。

> **路线调整**：C2C 不再作为产品主线，只保留为展示/回归领域包。完整 EOI 按 [30-EOI完整系统重规划.md](./30-EOI完整系统重规划.md) 重建；执行结果见 [31-EOI-Core执行报告.md](./31-EOI-Core执行报告.md)。C2C 历史文档已迁至 `EOI-Platform/docs/c2c-legacy/`，不再进入主线文档目录。

## 一句话理解

EOI 不是再写一套行业 ERP，而是把企业的实体、状态、命令、能力、目标、治理和数据边界编译成模型，再由统一运行时执行。行业差异放在领域包、Provider 与连接器里，核心只保留通用原语。

## 主线文档

| 文档 | 内容 | 读者 |
|---|---|---|
| [00-EOI管理范式.md](./00-EOI管理范式.md) | 六个转变、五大理念、七项原则 | 所有人，先读 |
| [01-架构总纲.md](./01-架构总纲.md) | 五层架构、三个核心、一条闭环、术语与边界 | 架构、产品 |
| [02-企业元模型.md](./02-企业元模型.md) | 八个模型域、核心对象、关系与类型系统 | 架构、后端 |
| [03-模型编译与运行.md](./03-模型编译与运行.md) | 编译器八阶段、版本发布、运行时组件、事件与治理 | 架构、后端 |
| [04-执行协议-EEP.md](./04-执行协议-EEP.md) | Request/Grant/Session/Result/Event/Accountability | 架构、集成 |
| [05-能力架构与组合.md](./05-能力架构与组合.md) | 能力地图、组合、成熟度、缺口 | 经营、产品 |
| [06-企业经营模型-EOM.md](./06-企业经营模型-EOM.md) | 九个模型域、价值创造图谱、模型进化 | 架构、经营 |
| [07-运行时与设备平台.md](./07-运行时与设备平台.md) | 三运行时、双模编排、设备外设、离线执行 | 架构、交付 |
| [08-技术栈与工程结构.md](./08-技术栈与工程结构.md) | Go/Python/Rust/TS 分工、模块化单体、目录 | 技术负责人 |
| [09-演进路线与开放问题.md](./09-演进路线与开放问题.md) | 管理关、成熟度 L0–L4、反模式、开放问题 | 决策者 |
| [10-产品架构蓝图.md](./10-产品架构蓝图.md) | 七个产品层、八个模块组、依赖边界、MVP | 产品、架构、研发 |
| [12-规则表达式语法.md](./12-规则表达式语法.md) | ERL/1.0 语法、类型、三值逻辑、错误码 | 架构、后端 |
| [13-统一安全架构.md](./13-统一安全架构.md) | 八道防线、Security Control Plane、执行授权与韧性 | 架构、安全 |
| [14-安全与治理技术规范.md](./14-安全与治理技术规范.md) | Identity/Policy/Grant/Risk/Delegation 模型与 API | 架构、安全、后端 |
| [30-EOI完整系统重规划.md](./30-EOI完整系统重规划.md) | 核心/领域包边界、八模块、通用原语、Phase 0–8 | 决策者、架构、产品 |
| [31-EOI-Core执行报告.md](./31-EOI-Core执行报告.md) | 测试、代码、工作台、清理与生产边界 | 决策者、架构、研发 |
| [32-EOI离线实施计划.md](./32-EOI离线实施计划.md) | 不接外部 API/真实数据的下一阶段里程碑、工作包与验收门禁 | 决策者、架构、研发 |
| [33-EOI-隐私网关与LLM模拟接入计划.md](./33-EOI-隐私网关与LLM模拟接入计划.md) | PrivaGate 契约模拟、外部 LLM 假 Provider、Agent 五阶段隐私流程 | 决策者、架构、安全、研发 |
| [34-EOI-M1-M3离线验收报告.md](./34-EOI-M1-M3离线验收报告.md) | M1–M3 一次性落地、统一门禁、证据与边界 | 决策者、架构、研发 |
| [35-EOI-P0-P1试点与运营验收报告.md](./35-EOI-P0-P1试点与运营验收报告.md) | P0 真实试点闭环、P1 可观测性/负载/HA/备份/安全，16/16 门禁 | 决策者、架构、研发、运维 |
| [36-EOI-P2生产运营收口报告.md](./36-EOI-P2生产运营收口报告.md) | 租户暂停强制、审计导出、OIDC 去重、SLO 告警与运行手册，10/10 门禁 | 决策者、架构、研发、运维 |
| [37-EOI应然系统与差距矩阵.md](./37-EOI应然系统与差距矩阵.md) | EOI 应然系统画像、八模块完成判据、G01–G20 完整 20 项差距矩阵（证据/级别/关闭标准/批次） | 决策者、架构、产品、研发 |
| [38-EOI-P3-P4开发计划.md](./38-EOI-P3-P4开发计划.md) | P3/P4/P5 批次、P4-A 编译器/EOM 工作分解、验收与不做项 | 决策者、架构、研发 |
| [39-EOI-P3-A租户状态缓存与传播SLO报告.md](./39-EOI-P3-A租户状态缓存与传播SLO报告.md) | 缓存、LISTEN/NOTIFY、双实例传播时延与证据 | 架构、研发、运维 |
| [40-EOI-P3-P4收口报告.md](./40-EOI-P3-P4收口报告.md) | P4-A/B/C/D/E 与 P3-B/C/D 的交付、live 证据、测试与剩余边界 | 决策者、架构、研发、运维 |
| [41-EOI哲学一致性审计与P5计划.md](./41-EOI哲学一致性审计与P5计划.md) | R1–R10 根本原理、M/D/A 审计清单、P5 计划与执行状态 | 决策者、架构、产品 |
| [42-EOI-P5收口报告.md](./42-EOI-P5收口报告.md) | P5-A/B 交付、9 步 / 42 检查 live 证据、哲学对齐与 P6 残留 | 决策者、架构、研发、运维 |
| [43-EOI-P6收口报告.md](./43-EOI-P6收口报告.md) | M1/M2/M3/M4/M5/M9/M10 与 D2 的代码改造、Binding 持久化、live 证据、8 步 / 36 检查验收与剩余边界 | 决策者、架构、研发、运维 |
| [44-EOI-P7收口报告.md](./44-EOI-P7收口报告.md) | P5 组织/设备/能力网络 PostgreSQL 化、跨重启/双实例/RLS、6 步 / 19 检查与残余边界 | 决策者、架构、研发、运维 |
| [45-EOI理解与现有程序偏差审计.md](./45-EOI理解与现有程序偏差审计.md) | EOI 的应然理解、当前程序真实定位、关键语义偏差、文档声明与代码事实对照、P0–P2 缺失清单 | 决策者、架构、产品、研发 |
| [46-EOI-P8五步收口报告.md](./46-EOI-P8五步收口报告.md) | 模型语义/运行时消费、编译器真验证与签名、Grant 授权链、Session 全生命周期、目标→能力→结果闭环；6 步 / 24 检查与残余边界 | 决策者、架构、研发、运维 |
| [47-EOI-P9闭环报告.md](./47-EOI-P9闭环报告.md) | 把 P8 第 4 节残余接进主链路：ERL/签名、Grant 多审批/委托/累计限额、异步 Session/失败审计、自动事实、模型变更 apply/rollback、Provider SLO、组织策略/配额、设备离线、理解/草稿持久化；10 步 / 79 检查与外部边界 | 决策者、架构、研发、运维 |
| [48-EOI-P10执行闭环报告.md](./48-EOI-P10执行闭环报告.md) | P0–P2 代码缺口：执行回写/契约门禁、EOM/LLM/Agent、审计 WORM/RLS、租约 fencing/模型 release、组织成员/设备验签、席位/feature/发票与测试隔离；10 步 / 20 检查与外部边界 | 决策者、架构、研发、运维 |
| [49-EOI-P11试点洁净与生产门禁报告.md](./49-EOI-P11试点洁净与生产门禁报告.md) | 试点库清理、Provider 单一事实源与回填、生产 preflight 硬门禁、模型版本冲突修复；7 步 / 19 检查与剩余边界 | 决策者、架构、研发、运维 |

## 代码入口

```text
E:\CodeHub\EOI-Core
```

```powershell
cd E:\CodeHub\EOI-Core
go test ./...
go run ./cmd/eoi-core validate
go run ./cmd/eoi-core demo

$env:EOI_PG_DSN='postgres://eoi_app:eoi_app@127.0.0.1:55432/eoi_core?sslmode=disable'
go run ./cmd/eoi-core provision -tenant demo -pack domainpacks/sales_order.json
go run ./cmd/eoi-core serve -addr 127.0.0.1:8099 -tenants demo `
  -auth static -token local-dev-token-0123456789abcdef -actor local-operator -roles sales
```

离线演示与统一验收：

```powershell
cd E:\CodeHub\EOI-Core
.\bin\eoi-core-full.exe demo-reset -dsn $env:EOI_PG_DSN
.\scripts\verify_offline.ps1
```

生产工作台：`http://127.0.0.1:8099/ui/`。无 Docker 原生部署、HA/PITR、OIDC/KMS/Provider/计费口径见 `EOI-Core/deploy/README.md`。

核心模块：`kernel`、`model`、`runtime`、`operating`、`capability`、`governance`、`eep`、`data`、`experience`、`intelligence`、`platform`。领域包：`domainpacks/*.json`。

## 边界

- 核心源码不出现行业词；`CORE-001` 自动扫描。
- 领域包不改核心表、API、页面；六份差异领域包（`sales_order`、`service_ticket`、`equipment_maintenance`、`clinic_pilot`、`manufacturing`、`retail`）零核心改动验收。
- C2C 只作为展示/回归用例，不再是产品主线。
- 当前是**原生商业基线 + EOI Kernel v1（八模块最小闭环，P8 语义闭环 v1、P9 残余代码闭合，见 46/47 号报告）+ P0/P1/P2 可试点版本 + P3-A 租户状态缓存 + P4 核心语义 + P5 企业智能与组织/设备/能力网络 + P3-B/C/D 当前边界**，不是完整 SaaS。已内置 OIDC 登录（本地 Dex 授权码全流程）、套餐/配额/发票台账、Stripe 在线支付、云 KMS、Provider 执行器（公平 claim + dead_letter）、共享限流、版本化发布/回滚、告警 Webhook、HA/PITR 脚本与隔离集群 promote 演练、每日备份与恢复演练、租户暂停强制、审计 JSON/CSV 导出、SLO 告警/运行手册、租户状态缓存与跨实例失效、八阶段编译/EOM、目标驱动经营、EEP Session/证据、能力 Contract、数据事件 replay/血缘/角色 schema、审计异步归档、Prometheus/Alertmanager live 告警、SCIM/商务规则库、企业理解/模型草稿/经营分析、OpenAI-compatible LLM 适配器与行为评估、外部 Tool Gateway 白名单、组织树/模型继承、跨租户能力共享、Device Registry/Local Agent 离线协议、制造/零售领域包；P6 已闭合 M1/M2/M3/M4/M5/M9/M10 与 D2，Execution 持久化、Adapter 真实分发、worker unknown 自动入队、事件持久化、角色 schema UI、能力 Binding 持久化、Grafana 常驻、SCIM API 与 on-call relay 均有 live 证据。按 [37-EOI应然系统与差距矩阵.md](./37-EOI应然系统与差距矩阵.md) 的 `3.5`/`3.7`/`3.8`/`3.9`/`3.10` 收口状态，P7 已关闭 P5 组织/设备/能力网络的运行时 PG 化与多实例；P8 已把模型语义、编译器验证、Grant 授权链、Session 全生命周期、目标→能力→结果接入运行时；P9 已把 Grant 多审批/委托/累计限额、异步 Session/失败审计、自动事实、模型变更 apply/rollback、Provider SLO、组织策略/配额、设备 capabilities/challenge 与离线 PG、理解/草稿持久化接入主链路。仍未闭合的是 Rust Device Runtime/物理驱动、HSM 内验签与生产 KMS、真实企业 IdP/SCIM、自动 failover/跨区域多活、Stripe 生产密钥与税务、WORM 对象存储、外部 on-call 目标与多能力组合器。完整审计见 [45-EOI理解与现有程序偏差审计.md](./45-EOI理解与现有程序偏差审计.md)。边界与路径见 `EOI-Core/deploy/README.md`、31 号报告、35/36/39/40/42/43/44/46/47 号报告与 37/38 号规划。

