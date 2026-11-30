# EOI 应然系统、现有程序与差距矩阵

> 版本：2026-11-30  
> 文档依据：`00` 管理范式、`01` 架构总纲、`02` 企业元模型、`03` 模型编译与运行、`04` EEP、`05` 能力架构、`06` EOM、`07` 运行时与设备平台、`08` 技术栈、`10` 产品架构、`13/14` 安全治理、`30` 完整系统重规划。  
> 对照代码：`E:\CodeHub\EOI-Core`（2026-11-30 当前工作区，P3/P4 核心批次已落地；逐项状态见 `3.5`）。

## 0. 结论

**EOI 的目标不是“再写一套行业 ERP”，而是一套能运行企业模型的通用操作系统。**

它必须同时具备三种能力：理解并表达企业的模型能力、按模型确定性运行交易的运行时能力、基于经营事实持续改进企业的智能能力。三者共享同一套语义，不能拆成三个互不相通的产品。

**当前程序是一个可信的 EOI Kernel v1 + 试点运营基线 + P3/P4 核心语义批次，不是完整 EOI。**

它已经跑通了“模型包 → 八阶段编译 → 发布 → 运行时 → 命令执行 → Grant/Session/证据 → 经营对象/工作空间”的主闭环，并在口腔门诊试点、OIDC、RLS、KMS、计费、HA、备份、SLO 上做了真实工程收口。P4-A/B/C/D/E 的核心语义已经落地并通过 live 验证；P3-B 已完成 Prometheus/Alertmanager live 告警投递，P3-C 已完成审计异步归档，P3-D 已落地 SCIM 与商务规则库。P6 已闭合 Execution 持久化、Adapter 真实分发、unknown 自动入队、事件持久化、角色 schema UI、能力 Binding 持久化、Grafana 常驻与 on-call relay、SCIM API；P7 已闭合 P5 组织树、设备 Registry、跨租户能力网络的 PostgreSQL 持久化、跨重启与双实例一致性、租户 RLS（见 `3.8`）。P8 已按 `45` 的五步把模型语义、编译器验证、Grant 授权链、EEP Session 生命周期、目标→能力→结果闭环落进运行时并通过 live 验收（见 `3.9` 与 `46-EOI-P8五步收口报告.md`）。P9 继续把 P8 的代码残余接进主链路：Grant 多审批/委托/累计限额、异步 Session/失败审计、自动事实、模型变更 apply/rollback、Provider SLO、组织策略/配额、设备离线与理解/草稿持久化（见 `3.10` 与 `47-EOI-P9闭环报告.md`）。剩余缺口集中在 Rust Device Runtime 与物理驱动、设备侧密钥挑战验签、企业 IdP/SCIM、HSM/生产 KMS、自动 failover、多能力组合器与外部 on-call/计费生产凭据。

## 1. EOI 应然系统

### 1.1 一句话定义

> **核心足够抽象，模型足够表达，执行足够确定，治理足够可审计，体验足够可配置，行业足够可插拔。**

EOI 的核心只认识通用原语：EntityType、Attribute、RelationType、Lifecycle、Command、Rule、StateMachine、EventContract、Objective、Activity、Task、Orchestration、Outcome、Capability、Provider、Manifest、Binding、Evaluation、Request、Grant、Session、Result、Evidence、Accountability。行业词只能出现在领域包，不能进入核心 schema。

### 1.2 三个核心，缺一不可

| 核心 | 负责 | 缺了会怎样 |
|---|---|---|
| **Enterprise Model** | 让系统理解企业的结构、行为与经营方式；编译、验证、发布不可变模型包 | 只是一个建模工具，不能运行 |
| **Enterprise Runtime** | 按已发布模型运行交易、流程、能力与界面；目标→能力→任务→授权→执行→结果 | 只是一个可配置软件，无法自适应 |
| **Enterprise Intelligence** | 理解企业、生成模型、发现问题、提出改进；AI 只提案，不直接写交易库 | 只是一个依赖对话的助手，没有可靠交易基础 |

三者不是三个产品，是同一系统的三种能力。模型变更必须重新走编译、验证、批准、灰度，不能由 AI 直接改生产模型。

### 1.3 一条自适应闭环

```text
企业信息与经营事实
      │ ① 理解
      ▼
企业模型（Structural / Behavioral / Operational）
      │ ② 编译与验证
      ▼
不可变模型包（依赖、版本、摘要）
      │ ③ 人工批准 + 灰度发布
      ▼
运行时执行（经营编排 + EEP + 三执行环境）
      │ ④ 业务事件与经营结果
      ▼
结果评价与差异识别
      │ ⑤ 模型变更建议
      └──── 回到 ①，但必须重新走 ②③
```

三条硬约束：

1. **AI 对生产模型只能走到“建议”为止。** 生成、优化、变更建议都可以；进入生产必须编译器验证 + 责任人批准。
2. **每个模型包不可变。** 发布后只能新增版本，不能原地修改。
3. **每条业务实例记住自己的模型版本。** 升级模型不等于重写历史交易。

### 1.4 八个模块组的完成判据

| 模块组 | 应然职责 | “做完了”的判据 |
|---|---|---|
| **Enterprise Model Platform** | 任意对象/属性/关系/生命周期/命令/规则/状态机/事件；目标、活动、任务、编排、能力需求；八阶段编译；版本/依赖/影响/发布/灰度/回滚 | 产出不可变 Enterprise Model Package；八阶段编译报告完整；新增领域包不改核心代码 |
| **Enterprise Operating Runtime** | Objective / Activity / Task / Execution 四层对象；目标分解、活动生成、任务编排、调度、异常升级；Outcome 归集与验证 | 给定目标和经营约束，系统能生成可执行活动与任务图，而不是要求人预先列出 TaskSpec |
| **Capability Network** | Capability Registry、Provider Registry、Manifest、绑定、发现、匹配、组合、监控、评价；Capability Map / Portfolio / Strategy | 能力契约有输入/输出/证据/风险/成本；绑定可持久化、可解释、可监控；缺口与投资建议可计算 |
| **EEP Execution Platform** | Request / Grant / Session / Result / Event / Evidence / Accountability；Human / Agent / Software / Device 四类 Adapter；幂等、重试、补偿、unknown-result | 每次执行有独立 Session 与证据链；执行成功与业务结果成立分开判定；四类执行者走同一协议 |
| **Governance & Accountability** | Identity / Policy / Authorization / Risk / Data Protection / Trust；PDP/PAP/PEP；审批、转授、委托链、职责分离；决策记录、审计、责任视图 | 任一高风险动作可回答“谁授权、依据哪条策略、执行了什么、结果是否成立、谁负责” |
| **Enterprise Intelligence** | 企业理解、模型草稿、影响预览、优化建议；目标规划、异常分析、结果评价；Agent 生命周期/上下文/工具/预算/评估/隔离；Tool Gateway + Sandbox | AI 能生成模型草稿和经营建议，但只能通过 Grant 与确定性 Handler 改业务状态 |
| **Enterprise Data & Integration** | Canonical Data Model、Connector Registry、API/Data Access Gateway、字段/语义映射、事件接入、双向同步、质量、SoR Registry、用途/脱敏/外发边界 | 每类数据有唯一权威源；数据进入运行时前有契约、质量与血缘；连接器不改核心 |
| **Experience Platform** | Executive / Manager / Employee / Agent / Capability / Model Studio / Operations / Governance 八工作空间；页面/表单/列表/详情/动作由模型和角色动态生成 | 同一业务对象在不同角色下展示不同字段与动作；核心 UI 无行业页面 |

### 1.5 五层技术架构与三执行环境

| 技术层 | 内容 |
|---|---|
| L1 Enterprise Model | 元模型、Structural / Behavioral / Operational 三层模型、EOM |
| L2 Enterprise Intelligence | 企业理解、模型生成、差异识别、模型进化 |
| L3 Enterprise Orchestration | 目标、能力发现、任务分解、动态编排、结果评价 |
| L4 Enterprise Execution | EEP、Business / AI / Device 三运行时、外部连接器 |
| L5 Enterprise Infrastructure | 数据、事件、存储、部署、同步、密钥、审计存储 |

治理与安全不是“第六层”，而是横跨五层的 Security Control Plane：身份、策略、执行授权、风险、数据保护、信任；各执行点由 PEP 强制执行。

三种执行环境分工：

- **Business Runtime（Go）**：强一致交易、库存、财务、合同、权限，确定性优先。
- **AI Runtime（Python）**：理解、生成、规划、建议；不直接写交易库。
- **Device Runtime（Rust）**：设备侧独立环境，离线执行受 Grant 与时间窗口约束。

### 1.6 六个不可妥协的工程判断

1. **结构不决定行为。** 有字段不等于能改；改的权限由行为模型与规则决定。
2. **行为不决定经营目标。** `ConfirmOrder` 只负责确认，不判断“该不该接这个客户”。
3. **经营活动不直接改业务库。** 必须通过已注册命令与能力接口。
4. **AI 不直接成为交易执行器。** AI 可以理解、规划、提案、发起请求；交易必须经 Grant 与确定性 Handler。
5. **模型可动态变化，交易语义必须稳定。** 财务、库存、合同、权限变更必须做兼容性检查。
6. **责任不可转移。** AI 可以是 Actor，不能是 Owner；责任链末端必须是自然人。

## 2. 现有程序画像

### 2.1 已经真实成立的部分

- **模型与运行时最小闭环**：模型包、版本、摘要、依赖、兼容性、发布/灰度/回滚；业务对象实例持久化；命令执行、状态迁移、事件、活动任务生成。
- **执行与治理主干**：Grant、幂等执行、审计哈希链、RLS、OIDC/JWT/mTLS、PDP/PEP、审批、委派检查、平台租户暂停。
- **经营与能力对象**：Goal / Activity / Task / Outcome、Capability Catalog / Provider Registry / Map / Portfolio、数据契约/连接器/同步/质量、Agent 提案与工具白名单。
- **P4 核心语义批次（2026-11-30）**：
  - P4-A：八阶段编译器、EOM 九域校验、编译报告 Tests/Artifact/EOMDomains、HMAC-SHA256 包签名；四份领域包全部通过，`clinic_pilot 1.0.0` 摘要 `048f0d57d96d`。
  - P4-B：`PlanFromObjective` 目标→活动→任务图、能力 provider 质量/成本/风险选择、Outcome Metric/Target/Actual/Variance、guardrail 与 attribution；live 规划 `verify-grow-20261130_101143`，actual 1200 / target 1000，goal_met=true。
  - P4-C：EEP Session 四事件 + runtime_event 证据、UnknownQueue 人工兜底、四类 Adapter registry、变更四眼审批与 SoD 400 阻断；live `session:demo:verify-p4c-exec-20261130_101143` succeeded、4 events、1 evidence。
  - P4-D：能力 Contract（I/O schema、SLA、重试、依赖）持久化到 `capability_definition.contract`，同 major 破坏性变更返回 400；live `sales.confirm` 9.0.0 写入、9.0.1 删除 order_id 被拒。
  - P4-E：数据变更事件 upsert/delete/snapshot、序列号、确定性 replay、字段血缘、角色 schema 字段/动作投影；live `verify-event-20261130_101143` replay count 1。
- **P3 运营轨道**：
  - P3-B：Alertmanager 路由/抑制、`start_observability.ps1`、`verify_p3b.ps1`、on-call 手册；三组件未 live 常驻。
  - P3-C：审计异步导出 Job/Worker、SHA-256、WORM 标记、最多 3 次重试、202 返回；live `audit-export-1` succeeded，WORM=true。
  - P3-D：SCIM Directory（过滤/用户/组/停用）与税务/退款/催收/注册校验规则库；未接 API/DB/HSM/自动 failover。
- **体验与运营**：八类工作空间、模型驱动 section、可编辑表单、真实门诊试点、OIDC 登录、套餐/配额/计费、Stripe、KMS、Provider outbox、共享限流、HA/PITR、备份恢复、Prometheus 指标、SLO 告警与运行手册。
- **P3-A 已收口**：租户状态 2s TTL 缓存、并发回源合并、PostgreSQL LISTEN/NOTIFY 跨实例失效、失败关闭、缓存指标；双实例暂停/恢复传播实测 10.1–15.0ms。

### 2.2 当前阶段判断

| 维度 | 当前状态 | 判断 |
|---|---|---|
| 通用内核 | 有模型、八阶段编译、EOM、运行时、Grant/Session、审计、RLS、八工作空间 | **Kernel v1.x 成立** |
| 领域包 | `sales_order`、`service_ticket`、`equipment_maintenance`、`clinic_pilot` 四份包，全部通过八阶段编译 | **差异领域包验证成立，跨行业矩阵仍不足** |
| 经营闭环 | `PlanFromObjective` 目标→活动→任务，Task 仅计划字段，dispatch 建 Execution，Outcome 按实际值判定 | **目标驱动与计划/执行分离成立** |
| 执行协议 | Grant/Execute/Result/Accountability + Session/Event/Evidence + 四类 Adapter 真实分发 + unknown 自动入队 | **协议闭环成立** |
| 能力契约 | Contract evidence/cost/quality 持久化与兼容性检查；Binding 持久化并记录理由/有效期 | **核心契约成立；组合/监控/战略视图仍缺** |
| 智能 | 确定性 Agent Runtime + 固定 Tool Gateway | **Enterprise Intelligence 仍是骨架** |
| 生产运营 | 单区域、单集群、审计异步导出内存态、可观测三组件未常驻 | **可试点，不是完整 SaaS** |

## 3. 完整 20 项差距矩阵

级别定义：**核心阻断** = 不补就不能称为完整 EOI；**规模化** = 能试点但难以多租户/多行业规模化；**运营** = 生产运营与商业化缺口。  
状态：下表为批次启动基线；2026-11-30 本轮收口后的逐项状态见 `3.5`。P3-A 已单独收口，不占这 20 项。

### 3.1 模型与经营（G01–G06）

| ID | 模块 | 应然能力 | 当前实现与证据 | 差距 | 级别 | 关闭标准 | 批次 |
|---|---|---|---|---|---|---|---|
| **G01** | Model | EOM 九域、企业级模型包、价值创造图谱 | `internal/kernel/kernel.go` 的 `Package` 只有实体/命令/能力/目标/工作空间/关系/度量/数据契约/Agent/策略；`domainpacks/*.json` 是领域包，不是 EOM | 没有 EOM 包、九域校验、组织/治理/价值图谱；经营对象未进入模型包 | 核心阻断 | 九域 EOM schema 可校验；EOM 缺口报告；四份领域包编译不新增核心代码 | P4-A |
| **G02** | Model | 编译器八阶段：解析、类型、语义、依赖、策略、兼容、测试、打包 | `internal/model/model.go` 的 `CompileDetailed` 只记录 `validate / dependencies / digest`；`CheckCompatibility` 是独立函数 | 缺类型检查、语义验证、策略检查、测试生成、不可变打包与签名；编译报告不能证明模型可生产 | 核心阻断 | 八阶段固定输出 `passed/failed/skipped`；类型/语义/策略负例全部拒绝；四份领域包全部通过 | P4-A |
| **G03** | Model | 模型演化：迁移计划、影响子图、测试基线、签名验签、历史实例版本钉住 | 有 `Diff`、`Impact`、`CheckCompatibility`、内容摘要；发布/灰度/回滚已落地 | 无包签名/验签、迁移计划、自动测试基线；历史实例版本钉住缺少专门回归 | 规模化 | 包签名接口与验签拒绝篡改；兼容性变更生成迁移/测试计划；历史实例版本不回写 | P4-A |
| **G04** | Operating | Objective → Activity → Task → Execution 四层；目标分解、能力匹配、调度、异常升级 | `internal/operating/operating.go` 的 `Planner.Plan(goal, specs)` 仍要求调用方传入 `TaskSpec`；`Ready/Next/Apply` 只做任务级推进 | 无目标分解、活动生成、能力匹配、调度器、异常升级；目标驱动未成立 | 核心阻断 | `PlanFromObjective(goal, constraints, capabilities)` 可生成任务图；无需调用方传 TaskSpec；3 个经营场景通过 | P4-B |
| **G05** | Operating | Task 与 Execution 分离；每次执行有独立 Session/Event | `operating.Task` 带 `Assignee/ProviderID/Outcome/Attempts`，任务状态与执行记录混在一起；`internal/eep/eep.go` 只有 `Result`，没有 Session | 无独立 Execution 对象、Session 状态机、执行事件流 | 核心阻断 | Task 只描述“做什么”；Execution 记录“谁在什么授权下怎么做”；Task 可关联多次 Execution | P4-B |
| **G06** | Operating | Outcome 归集目标实际值、偏差、归因、护栏指标 | `operating.Evaluate` 只统计 `Total/Completed/Failed/Blocked`，`GoalMet` 等于“全部任务完成” | 无 Metric/Target/Actual、偏差分析、经营结果验证；任务完成不等于目标达成 | 规模化 | Outcome 含 Metric/Target/Actual/Variance/Guardrail；`GoalMet` 由目标实际值判定；可归因到任务/能力 | P4-B |

### 3.2 能力、执行与治理（G07–G10）

| ID | 模块 | 应然能力 | 当前实现与证据 | 差距 | 级别 | 关闭标准 | 批次 |
|---|---|---|---|---|---|---|---|
| **G07** | Capability | Manifest 契约：输入/输出/证据/风险/成本/质量；绑定可校验、可解释 | `internal/capability/capability.go` 的 `Manifest` 有 capabilities/environments/permissions/risk/quality/cost/utilization/enabled；`BuildPortfolio` 在内存中选择 | 无 I/O schema、证据契约；Provider 注册不校验契约；绑定无持久化/版本/有效期 | 核心阻断 | Manifest 四类 schema 必填；不兼容 Provider 被拒绝；Binding 持久化并记录选择理由 | P4-D |
| **G08** | Capability | Capability Map / Portfolio / Strategy 三视图；组合、监控、评价、缺口投资建议 | 有 `BuildMap`、`BuildPortfolio` 与基础评分；无独立 Strategy/Evaluation/Monitor 结构 | 缺组合器（串行/并行/条件）、运行监控、质量评价、战略/投资建议；跨租户能力网络未做 | 规模化 | 三视图共用契约数据；绑定可监控成功率/时延/成本；评价可回写能力分；缺口建议可解释 | P4-D |
| **G09** | EEP | Request/Grant/Session/Result/Event/Evidence/Accountability；四类 Adapter；幂等/补偿/unknown-result | `internal/eep/eep.go` 有 Grant/Request/Result/Accountability 与幂等；PG API 有执行、审计、Provider outbox | 无 Session、Event、Evidence；无 Human/Agent/Software/Device 统一 Adapter；unknown-result 无人工兜底队列 | 核心阻断 | 每次执行有 Session 状态机与证据记录；四类 Adapter 同协议；unknown-result 进入人工队列且不自动重试 | P4-C |
| **G10** | Governance | PDP/PAP/PEP、审批、转授、委托链、职责分离、风险、模型变更治理、WORM | `PolicyEngine`、`ApprovalStore`、`CheckDelegation`、`AuditLog`；PG 有 policy/risk/trust/delegation 持久化与决策日志 | 缺 SoD/四眼规则、模型变更独立审批、委托撤销/范围约束、审计 WORM/对象存储；PAP 只有策略 CRUD | 规模化 | SoD/四眼策略可配置并阻断冲突；模型发布有独立审批与签署；审计可归档 WORM；委托撤销可追溯 | P4-C |

### 3.3 智能、数据、体验、设备与组织（G11–G15）

| ID | 模块 | 应然能力 | 当前实现与证据 | 差距 | 级别 | 关闭标准 | 批次 |
|---|---|---|---|---|---|---|---|
| **G11** | Intelligence | 企业理解、模型草稿、影响预览、经营分析；Agent Runtime + Tool Gateway + Sandbox + 评估 | `internal/intelligence/intelligence.go` 是确定性 Run/Proposal；`internal/toolgateway` 只有 fixture/text/data 固定工具；无 LLM | 无企业理解/模型生成/经营分析；无外部 LLM、外部 Tool Gateway、Agent 评估与隔离；AI 仍是骨架 | 核心阻断 | 三类能力（理解/草稿/分析）有评估集；AI 只产出 Proposal；全部经 Grant；无直接写交易库路径 | P5-A |
| **G12** | Data | Canonical Model、Connector/API/Data Access Gateway、事件接入、CDC、字段血缘、质量、SoR | `internal/data/data.go` 有 Contract/Registry/Mapping/Access；`connector.go` 支持 HTTP/fixture/PostgreSQL 同步；`quality.go` 有质量报告 | 无事件接入/CDC、API Gateway、字段级血缘、用途审计闭环；连接器以轮询为主 | 规模化 | 事件接入与 CDC 可回放；字段级血缘可查；每次数据访问有 purpose/decision/audit；SoR 冲突拒绝 | P4-E |
| **G13** | Experience | 八工作空间；页面/表单/列表/详情/动作完全由模型与角色生成 | `internal/experience/experience.go` 做 workspace section 投影与动作过滤；UI 仍有控制台模板/固定字段 | 未达到“同一对象不同角色不同字段/动作”；页面仍有硬编码痕迹 | 规模化 | 角色级字段/动作 schema 可配置；八工作空间全部由模型投影；核心 UI 零行业页面 | P4-E |
| **G14** | Device/Offline | Device Runtime、设备 Registry、现场 Local Agent、离线 Grant 窗口、边缘同步 | `capability.KindDevice` 只是枚举；没有独立设备运行时、Registry 或 Local Agent | 设备协议、离线执行、边缘同步未实现；设备只是 Provider 类型 | 规模化 | 设备注册/心跳/能力上报；Local Agent 可离线执行 Grant 窗口内动作；恢复后幂等同步 | P5-B |
| **G15** | Multi-org | 多组织租户、组织树、模型继承、组织级策略/配额 | 只有单层 `tenant` 与平台租户目录；无组织树/继承 | 无多组织、父子模型继承、组织级策略与配额；集团场景不可用 | 规模化 | 组织树 CRUD；子组织继承/覆盖模型；组织级策略/配额生效；跨组织隔离测试 | P5-B |

### 3.4 平台、商务与验收（G16–G20）

| ID | 模块 | 应然能力 | 当前实现与证据 | 差距 | 级别 | 关闭标准 | 批次 |
|---|---|---|---|---|---|---|---|
| **G16** | Platform | 企业 IdP/SCIM、HSM/PKCS#11、自动 failover、多可用区 | Dex OIDC、本地/Vault/AWS KMS、HA 脚本与隔离集群 promote 演练；`deploy/README.md` | 无企业 IdP/SCIM、HSM、leader election、自动 failover、跨区域多活；平台管理员仍可复用租户 admin | 运营 | Keycloak/AD + SCIM 联调；HSM 或托管 HSM；自动 failover 演练；平台管理员独立身份 | P3-D |
| **G17** | Platform | Prometheus/Alertmanager/Grafana 常驻、on-call、SLO 演练、promtool 校验 | `deploy/observability/*` 有 scrape、5 条告警、5 面板、runbook；YAML/JSON 校验通过；未常驻 | 未实际部署；无 promtool 编译器级校验；无 on-call 值班与真实告警投递演练 | 运营 | 三组件常驻；告警真实投递；一次 on-call 演练；`promtool check config/rules` 通过 | P3-B |
| **G18** | Platform | 审计异步归档、对象存储、WORM、导出任务化、保留期 | `auditExport` 同步 JSON/CSV；哈希链连续；暂停租户 403 | 无异步任务、对象存储/WORM、重试/权限分离、保留期策略；大租户会阻塞请求 | 运营 | 导出任务 API 不阻塞；对象存储归档可重试；WORM/保留期生效；导出权限独立 | P3-C |
| **G19** | Commercial | 税务、退款、催收、租户自助注册、生产套餐策略、对账 | 套餐/配额/计费/Stripe 发票支付；demo/clinic 曾临时切 enterprise 做负载 | 税务/退款/催收/自助注册未做；生产套餐策略未确认；收入确认与对账边界未闭合 | 运营 | 税务/退款/催收规则落地；自助注册可审计；生产套餐策略确认；月结对账通过 | P3-D/商务 |
| **G20** | Acceptance | 多行业差异领域包矩阵、模型变更回归、核心零行业词、新增包不改核心 | 四份领域包、`CORE-001` 扫描、八工作空间 E2E；已有 C2C/门诊/服务/设备维护 | 缺制造/零售等跨行业矩阵；缺模型变更回归套件；领域包数量与差异度仍不足 | 规模化 | 4+ 行业矩阵通过；模型变更回归套件通过；新增领域包零核心改动 | P4-A/P5-B |

### 3.5 2026-11-30 P3/P4 收口状态

原表“当前实现与证据”保留为批次启动时基线；本轮实际状态以下表为准。状态口径：**已完成** = 关闭标准全部满足并有可重复门禁；**核心完成** = 主链路已落地并 live 验证，仍有明确残留；**部分完成** = 库/配置已落地，外部集成未完成；**open** = 未进入本轮。

| ID | 本轮状态 | 证据 | 剩余边界 |
|---|---|---|---|
| G01 | ✅ 已完成（P4-A） | `internal/kernel/eom.go` 九域 EOM；`domainpacks/clinic_pilot.json` 10 条价值图谱链接；四包 validate 输出摘要 | 无 |
| G02 | ✅ 已完成（P4-A） | `internal/model/compiler.go` 固定八阶段；`all_packs_test.go` 四包全通过；`p4_verification.json` domainpacks_validated | 无 |
| G03 | ◐ 核心完成（P4-A） | `signing.go` HMAC-SHA256 签名/验签、canonical JSON、artifact SHA/immutable；兼容性阶段真实执行 | 迁移计划自动生成、历史实例版本钉住回归未补 |
| G04 | ✅ 已完成（P4-B） | `objective.go` `PlanFromObjective`；live 生成 2 任务依赖图；`POST /operating/objectives/plan` 返回 201 | 调度器就绪队列/优先级动态调度仍简化为静态依赖 |
| G05 | ✅ 已完成（P6） | `Task` 仅计划字段；dispatch 建 `operating_execution`、request id、attempt、provider job session/execution 关联；PATCH `assigned` 与执行字段均 400 | 无 |
| G06 | ✅ 已完成（P4-B） | Outcome Metric/Target/Actual/Variance/Direction/Guardrail/Attribution；live actual 1200 target 1000 goal_met=true | 无 |
| G07 | ✅ 已完成（P6） | `contract.go` evidence/cost/quality；Binding 输出 contract version/score/reason/24h expires_at；`capability_binding` PG 持久化（RLS）并由 API 读取；live `p6.contract.test`，重启后 reason/expires_at 保持 | 绑定评分当前按静态 quality/cost/risk，未接实时 SLO 反馈自动重绑 |
| G08 | ◐ 部分完成 | 既有 Map/Portfolio 评分；Contract 作为共同数据源 | 组合器、运行监控、评价回写、Strategy 视图未做 |
| G09 | ✅ 已完成（P6） | `PG Execute` 按 actor kind 路由 human/agent/software/device Adapter；adapter 返回 evidence 落库；worker 终态自动入 unknown 并回写 execution | 外部厂商补偿策略仍按各 Provider 契约执行，无统一补偿 DSL |
| G10 | ◐ 核心完成（P4-C） | `governance/change.go` 四眼审批、重复决策拒绝；审批 requester=approver 400；审计异步归档 WORM 标记 | 委托撤销/范围约束、模型发布签署、真实对象存储 WORM 未接 |
| G11 | ◐ 核心完成（P5-A） | `intelligence/enterprise.go` Understanding/Draft、`analysis.go` 证据发现、`llm.go` OpenAI-compatible 适配器、`evaluation.go` 6/6；live 草稿 `status=proposed`、`goal_met=false` | 真实 LLM 供应商密钥未接；提示注入/越权由评估集覆盖，未做在线红队平台 |
| G12 | ✅ 已完成（P6） | `data_change_event` PG 持久化、bigserial 序列、`ListDataEvents`、API replay 基于 DB；live sequence=1 重启可读 | 未接 CDC/外部消息总线；用途审计仍由 API 层记录 |
| G13 | ✅ 已完成（P6） | `role_schema` PG 持久化；Full UI 角色视图保存/刷新；live `SalesOrder/finance` 字段/隐藏/动作 | 角色 schema 仍由管理端维护，未从模型包自动生成 |
| G14 | ◐ 核心完成（P5-B） | `device/device.go` Registry/Trust/Heartbeat、OfflineGrant、LocalAgent 五项检查、ack/unknown/rejected、ServerSync 幂等；live 额度耗尽/不重试/3 条 replay accepted | Go 协议层已落地，Rust Device Runtime 二进制与真实物理设备驱动未做 |
| G15 | ◐ 核心完成（P5-B） | `organization/tree.go` 组织树/模型继承/能力 scope/跨租户隔离；`capability/network.go` 显式共享 Offer；live 继承、循环删除 400、跨租户 404、分享/撤销可见性 | 组织/网络仍是运行时内存态，未进 PG/多实例；组织级策略继承未做 |
| G16 | ◐ 部分完成（P6） | SCIM 2.0 Users/Groups API、filter、deactivate、PG 持久化；live 用户/组/停用 | 外部 IdP 直连与 SCIM bearer 轮换未配置；HSM/PKCS#11、自动 failover/多可用区未做 |
| G17 | ✅ 已完成（P6，本地 live） | Prometheus 3.5.0 + Alertmanager 0.28.1 + Grafana 12.4.2 live；dashboard `eoi-core-slo` 5 panels；Alertmanager→`/alerts/relay`→journal live；证据 `p6_verification.json`、`oncall-relay.jsonl` | 外部 on-call URL/secret 未提供；Grafana 生产部署与值班轮换未固化 |
| G18 | ◐ 核心完成（P3-C） | `auditarchive` Job/Worker、202 异步、SHA-256、WORM=true、3 次重试；live `audit-export-1` succeeded | Store 为 MemoryStore，重启丢失；未接对象存储/WORM/持久队列/保留期 |
| G19 | ◐ 部分完成（P3-D） | `billing/rules.go` 税务/退款/催收/注册校验；测试通过 | 未接真实计费链路与租户自助注册 API；生产套餐策略未确认 |
| G20 | ◐ 核心完成（P5-B） | 六包八阶段全通过：`sales_order`、`service_ticket`、`equipment_maintenance`、`clinic_pilot`、`manufacturing`、`retail`；新增两包零核心改动 | 行业矩阵仅覆盖 6 个包，跨行业回归套件与包间价值图谱业务细化未完成 |

### 3.6 统计与依赖

完整性校验：G01–G20 共 20 项，无重复；每项均有“当前实现与证据 / 差距 / 级别 / 关闭标准 / 批次”五要素。P6 新增完成 G05、G07、G09、G12、G13、G17；当前统计为 **4 项核心阻断 + 7 项规模化 + 3 项运营**。

| 级别 | 数量 | 编号 |
|---|---:|---|
| 核心阻断 | 4 | G01、G02、G04、G11 |
| 规模化 | 7 | G03、G06、G08、G10、G14、G15、G20 |
| 运营 | 3 | G16、G18、G19 |

依赖关系：

- **G01/G02 → G03/G04/G07/G09**：模型包和编译报告是经营编排、能力契约、执行协议的上游。
- **G04 → G05/G06**：没有目标分解，Execution 与 Outcome 只能停在任务级。
- **G07/G08 → G11**：AI 需要可校验的能力契约，不能直接调用未声明工具。
- **G09/G10 → G11**：AI 必须经 Grant、Session、Evidence 才能产生可追责结果。
- **G12/G13 → G20**：跨行业验收需要数据接入与体验投影同时成立。
- **G16–G19 可并行**：不阻塞核心语义批次，但不能在对外生产承诺前缺失。

### 3.7 2026-11-30 P5 收口状态

P5-A/B 计划范围已完成，`verify_p5.ps1` 返回 `ok=true`（9 步 / 42 检查），证据 `artifacts/p5_verification.json`、`artifacts/p5-verify-full.log`。状态变化：

| ID | P5 后状态 | 关键证据 | 剩余边界 |
|---|---|---|---|
| G11 | ◐ 核心完成 | Understanding 九域/缺口、Draft `proposed` + 八阶段、Analysis `goal_met=false`、6/6 评估、生产 fixture 移除 | 真实 LLM 密钥未接；在线红队平台未做 |
| G14 | ◐ 核心完成（P5/P7） | Device Registry/Trust/Heartbeat、离线 Grant 五项检查、ack/unknown/rejected、幂等 sync；P7 已 PG 化并跨实例/重启验证 | Rust Runtime/物理设备驱动、设备能力上报、密钥挑战验签、离线 Grant/outbox/sync 持久化未做 |
| G15 | ◐ 部分完成（P5/P7） | 组织树继承/循环拒绝/租户隔离、显式共享/撤销；P7 已 PG 化并跨实例/重启验证 | 组织树未接入运行时模型选择/组织级策略/配额；多组织运行时仍未成立 |
| G20 | ◐ 核心完成 | 六份领域包 validate/八阶段通过；制造/零售零核心改动 | 跨行业回归套件、价值图谱业务细化未做 |

P5 未闭合的 M1/M2/M3/M4/M5/M9/M10 与 D2 见 `41` 第 7 节、`42` 第 5/7 节，统一转 P6，不在 G11/G14/G15/G20 的“核心完成”中混算。

### 3.8 2026-11-30 P7 收口状态

P7 关闭的是 P5 的“运行时内存态 / 重启丢失 / 不能多实例”，不是 G14/G15 的全部语义。`verify_p7.ps1` 返回 `ok=true`（6 步 / 19 检查），证据 `artifacts/p7_verification.json`、`artifacts/p7-verify-full.log`、`artifacts/p7-go-test-full.log`、`artifacts/p7-go-vet.log`；详见 `44-EOI-P7收口报告.md`。

| ID | P7 后状态 | 关键证据 | 仍然缺什么 |
|---|---|---|---|
| G14 | ◐ 核心完成（持久化已闭合） | `device_registry` PG 表；跨重启/双实例一致；RLS clinic 读 demo 为 0 | 设备 capabilities、密钥挑战/验签、Rust Device Runtime、物理驱动、离线 Grant/outbox/sync 持久化 |
| G15 | ◐ 部分完成（持久化已闭合） | `organization_node` PG 表；模型继承/scope/环检测复用领域校验；跨重启/双实例一致；RLS 0 行 | 运行时仍按 tenant 级 `active_model`；组织节点不决定执行模型；组织级策略/配额/身份未做 |
| 能力网络 | ◐ 核心完成（持久化已闭合） | `capability_network_offer/share` PG 表；owner + 未过期 share 可见性；跨租户共享/撤销 | 无 SLO/评价回写、无组合器、无执行侧 Binding 选择；offer/share 无 DB 级 RLS |
| 理解/草稿 | ○ 未持久化 | `P5Runtime.understandings/drafts` 仍为内存 map | 重启丢失；不在 P7 范围 |

P7 的关键判断：**“记得住”不等于“参与经营”。** 下一步不是继续加持久化表，而是把组织/设备/能力网络接入运行时模型、授权与执行选择。

### 3.9 2026-11-30 P8 收口状态

P8 按 `45` 的五步执行“语义闭环”，不新增模块：模型包承载规则/事件/活动/编排，运行时在事务内消费；编译器做真类型/语义/依赖/策略/测试/签名；Grant 具备 issuer/scope/limits/risk/approval/signature；EEP Session 覆盖失败/等待/挂起/取消与四角色；Objective 从 active model 推导 Needs，Outcome 从经营事实归集。`scripts/verify_p8.ps1` 返回 `ok=true`（6 步 / 24 检查），证据 `artifacts/p8_verification.json`；全量 `go test ./...` 36 包通过，`go vet ./...` 通过；详见 `46-EOI-P8五步收口报告.md`。

| ID | P8 后状态 | 关键证据 | 仍然缺什么 |
|---|---|---|---|
| G02 | ✅ 完成（P8 强化） | `checkTypes/checkSemantics/checkDependencies/checkPolicies`；`TestResults` 真执行；`compiler_semantics_test.go` 负例 | 结构测试不是业务场景/迁移测试；类型覆盖仍有限 |
| G03 | ◐ 核心完成（P8） | `CompileDetailedSigned`、`model_package.signature`、`verifyStoredModel`、重启验签、篡改拒绝 | 迁移计划自动生成、历史实例版本钉住回归未补；生产是否强制签名未拍板 |
| G04 | ✅ 完成（P4-B/P8） | `DeriveCapabilityNeeds`、`PlanFromObjectiveWithBlueprint`；live 从 clinic active model 推导 1 能力 / 1 活动 / 2 任务 | 动态调度、优先级抢占、异常升级仍简化 |
| G06 | ✅ 完成（P4-B/P8） | `operating_fact` + `RecomputeOperatingOutcome`；live fact 92 / target 90 / variance 2 / goal_met=true | 事实仍手工写入；未从 event/metric 自动归集 |
| G09 | ✅ 完成（P6/P8） | Session 状态机、四角色、失败补记、transition API；live succeeded/rejected/409 | 同步 Execute 无法 live 停在 waiting；补偿/独立审计链路未做 |
| G10 | ◐ 核心完成（P4-C/P8） | Grant issuer/scope/limits/risk/approval/signature；高风险无审批 403；篡改签名拒绝 | 完整多级审批工作流、转授/委托链端到端强制、legacy 无签名 grant 旁路 |
| G15 | ◐ 部分完成（P5/P7/P8） | `Request.OrgNodeID` 可按 `organization_node.model_package_id` 选择模型，无模型回退租户 active | 组织级策略/配额/身份未生效；不是完整多组织运行时 |

P8 的关键判断：**语义进入主链路，比新增页面重要；但闭环 v1 不等于完整 EOI。** 下一步应补组织级治理、异步 Session、经营事实自动归集、设备物理执行与能力网络智能，而不是把 24 项检查当作全系统完成。

### 3.10 2026-11-30 P9 收口状态

P9 把 `46` 第 4 节的代码可闭合项接进主链路：ERL 补算术/函数/时间并保留白名单；API 删除重复编译、激活先验签；Grant 支持多审批/委托链/累计金额/legacy 默认拒绝；EEP 异步 job 有租约、重试、失败审计与本地 spool；经营事实按 metric binding 自动归集；模型变更可 decide/apply/rollback；Provider 有 SLO 与健康回退；组织策略/配额在同步/异步执行前生效；设备 capabilities/challenge 与离线授权/outbox/sync 落 PG；理解/草稿写穿 PG。`scripts/verify_p9.ps1` 返回 `ok=true`（10 步 / 79 检查，run `p9v-190707`），证据 `artifacts/p9_verification.json`；全量 `go test ./... -count=1` 与 `go vet ./...` 通过；详见 `47-EOI-P9闭环报告.md`。

| ID | P9 后状态 | 关键证据 | 仍然缺什么 |
|---|---|---|---|
| G02/G03 | ✅ 完成（P8/P9） | ERL 函数/算术/时间测试；发布只编译一次；严格签名激活/回滚先验签；`strict_signature_*` 403 | 结构测试仍非业务场景；HSM/生产 KMS 未接 |
| G06 | ✅ 完成（P9） | metric binding 在 `Execute` 事务内写 `operating_fact`，`automatic=true`、按 request_id 去重；step3 `1|runtime|true|requestID` | 事实质量/来源可信度治理仍简化为 binding |
| G09 | ✅ 完成（P9 强化） | 异步 job 租约/重试/终态；成功 `succeeded|success|4`；失败 `rejected|denied` + audit；本地 spool 兜底 | 跨实例 fencing/压测仍基本版 |
| G10 | ◐ 核心完成（P9 强化） | 多审批、委托链、累计限额、legacy 默认拒绝；父/子 `2|200000`；超限 403 | 完整多级审批工作流、审批委托撤销仍简化 |
| G15 | ◐ 部分完成（P9 强化） | 组织策略持久化；capability/permission/env/data class/金额/日调用/并发检查；第二次 403 | 组织身份/角色继承、跨组织身份未做 |
| G14/G20 | ◐ 部分完成（P9 强化） | 设备 capabilities/challenge、离线 grant/outbox/sync/ack 落 PG；理解/草稿 PG 读写 | Rust Runtime、物理驱动、设备侧密钥挑战验签未接 |

P9 的关键判断：**这是 P8 残余的代码闭环，不是完整 EOI 的完成声明。** 能力组合器、物理设备、HSM、真实企业 IdP、外部 on-call/支付凭据仍是下一层；把 79 项检查当作全系统完成，会重复 `45` 号审计批评过的“用模块数量掩盖语义缺口”。

## 4. 最优先的五件事

1. **补齐模型编译八阶段与 EOM 包（G01/G02/G03）**：这是“模型平台”能否成立的地基。没有类型/语义/策略/测试/打包，模型包只是 JSON。
2. **把经营运行时从“调用方给 TaskSpec”改成“目标驱动生成活动与任务图”（G04）**：这是 EOI 与普通工作流引擎的分水岭。
3. **拆出 Execution/Session/Evidence（G05/G09）**：Task 是“要做什么”，Execution 是“谁在什么授权下怎么做、结果是什么”；不拆开，责任链无法闭合。
4. **把能力 Manifest 变成可执行契约（G07/G08）**：输入/输出/证据/风险/成本/质量必须可校验，绑定必须可持久化、可解释、可监控。
5. **智能层只做“提案 + 工具沙箱”（G11）**：在 Grant/EEP 未闭合前，不接真实 LLM 写交易库；先把 AI 提案→Grant→确定性 Handler 的通路做稳。

> P7 后的重排：上述五项已有“接口/批次完成”的外壳，但语义仍未闭合。按 `45-EOI理解与现有程序偏差审计.md`，下一批应改为“模型语义接入 → 编译器真验证 → Grant 真授权 → EEP 责任协议 → 目标/结果闭环”，不再以“新增模块”为主。P8 已按这一重排执行并完成 6 步 / 24 检查，状态见 `3.9`；`45` 的五步不再是“下一步”，而是“已交付的 v1 基线”。

## 5. 与现有 P3 建议的关系

`09` 与 `36` 中的 P3 五步（租户状态缓存、可观测常驻、审计归档、企业身份/HSM、自动 failover）是**生产运营轨道**，解决“能不能安全地多租户运营”。本文件补充的是**核心语义轨道**，解决“这套系统是否真的叫 EOI”。

两条轨道不冲突，但优先级不同：

- **P3-A 已完成**：租户状态缓存与跨实例传播，属于运营正确性，先收口。
- **P4 核心语义批次已完成主体**：编译器/EOM、经营编排、EEP/治理、能力契约、数据/体验（P4-A→E），见 `3.5`。
- **P3-B/C/D 与 P6 已落地当前可落地边界**：可观测性三组件 live、审计异步归档、SCIM API/PG、商务规则库；P6 补齐 Execution 持久化、Adapter 分发、unknown 自动入队、事件持久化、角色 schema UI、Grafana/relay。
- **P7 已关闭 P5 持久化**：组织/设备/能力网络 PG 化、跨重启/双实例/RLS 验收；但组织运行时接入、Device Runtime、能力网络执行侧仍开放。
- 下一批应转入 **P8 语义闭环**：模型承载规则/事件/活动并被运行时消费、编译器执行测试/验签、Grant 真授权、EEP 全生命周期、目标→能力→结果闭环；外部 IdP/HSM/on-call/Stripe 与自动 failover 作为并行生产轨道。
