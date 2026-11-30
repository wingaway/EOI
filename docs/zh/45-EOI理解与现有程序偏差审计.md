# EOI 理解与现有程序偏差审计

> 日期：2026-11-30  
> 文档依据：`00` 管理范式、`01` 架构总纲、`02` 企业元模型、`03` 模型编译与运行、`04` EEP、`05` 能力架构、`06` EOM、`07` 运行时与设备平台、`08` 技术栈、`09` 演进路线、`10` 产品架构、`12` ERL、`13/14` 安全治理、`30` 完整系统重规划、`31` 执行报告、`37` 差距矩阵、`41/42/43` 批次报告、`README`。  
> 代码依据：`E:\CodeHub\EOI-Core` 当前工作区（P7 后，主服务 pid 65204）。  
> 目的：不是再列一遍功能清单，而是判断“这套程序是否仍然是 EOI”，以及偏差发生在哪一层。

## 0. 结论

**我对 EOI 的理解，一句话：**

> EOI 不是“更大的 ERP”，也不是“会聊天的业务系统”。它是把企业本身编译成可执行、可追责、可进化的经营操作系统；它的核心产品不是模块，而是从“目标”到“能力”到“授权”到“执行”到“结果”再到“模型进化”的语义闭环。

**现有程序的真实定位：**

> 一个工程质量不错的确定性内核 + 可试点运营基线。它已经跑通“模型包 → 命令执行 → 事务/幂等/审计/租户隔离”的骨架；但 EOI 的三条主链还没有接通：模型没有成为运行的因果源，目标没有真正推导能力，授权没有形成责任链。

最关键的偏差不是“功能少”，而是“语义断”：

1. **模型 → 经营**：EOM 是说明性元数据，运行时只消费实体/命令子集；改模型不会改变目标、活动、规则或授权。
2. **目标 → 能力**：`PlanFromObjective` 仍要求调用方提交 capability needs；系统不做能力识别，只把已列出的能力排成任务图。
3. **授权 → 责任**：Grant 由执行者自己签发，没有 issuer/authorizer 分离、没有 scope/limits/risk/approval/signature；审批记录没有进入执行判定。
4. **智能 → 进化**：企业理解是关键词分类，模型草稿是固定 `Initiative` 模板，LLM 适配器没有接入生产，Agent Runtime 是手工 CRUD。
5. **能力网络 → 执行**：Binding 只用于展示；真实执行把所有匹配 capability 的 Provider 全部 fan-out，可能重复副作用。

所以：**当前程序是“可信的 EOI Kernel v1”，不是“完整 EOI”。** 它值得保留，但不能把“接口存在、编译通过、live 返回 200”当成“EOI 语义成立”。

## 1. 我对 EOI 的理解

### 1.1 它解决的问题

传统 ERP 假设“企业应该按软件里写好的流程运行”，于是把行业、组织、岗位、审批、单据都写进软件结构。EOI 反过来假设：

> 企业是一个可以被描述、验证、运行和进化的模型；软件只是这个模型的编译器与运行时。

因此 EOI 的第一性问题不是“有哪些功能”，而是：

- 企业由哪些对象、关系、状态、行为、目标、能力、责任构成？
- 这些定义能否被编译成一份无歧义、不可变、可验证的模型包？
- 运行时能否只按模型执行，而不是靠代码里的 if/else？
- 每次执行能否回答“谁授权、依据什么、做了什么、结果是否成立、谁负责”？
- 经营结果能否反过来推动模型进化，而不是靠人改代码？

### 1.2 三层模型与九域 EOM

EOI 把企业模型分三层：

| 层 | 回答 | 内容 |
|---|---|---|
| Structural | 企业有什么 | 对象、属性、关系、生命周期、约束 |
| Behavioral | 对象能做什么 | 命令、前置条件、状态转换、规则、事件 |
| Operational | 企业如何经营 | 目标、活动、任务、能力需求、编排、结果 |

EOM 再提供九个经营域：战略、市场客户、价值主张、商业模式、价值创造、能力架构、运营结构、治理、绩效进化。三层模型与九域 EOM 的关系不是“两套文档”，而是同一套企业语义的结构层与经营层。

我理解的关键点是：**EOM 不是企业介绍，而是运行时目标/活动/能力需求的来源。** 如果 EOM 只存在于模型包里做展示，它就退化成“企业简历”，不是操作系统的一部分。

### 1.3 模型必须被编译，不是被保存

模型包不是 JSON 配置。它必须经过：

```text
解析 → 类型检查 → 语义验证 → 依赖分析 → 治理检查
→ 兼容性分析 → 测试执行 → 不可变打包/签名
```

其中“测试”必须是确定性测试框架执行，不是 AI 声称通过；“治理检查”必须能拒绝 AI 同时拥有 propose/approve/execute、拒绝无对象/法人/金额范围的权限、拒绝明文秘密、拒绝未签名生产包；“兼容性”必须覆盖字段、状态机、权限、指标、数据契约和历史实例。

我理解 EOI 的“编译器”不是代码编译器的隐喻，而是**企业模型的真理门槛**：没有经过它，模型不能进入生产。

### 1.4 运行时以目标为起点，以能力为单位

EOI 的运行链应该是：

```text
Objective → Capability Needs → Activity → Task → Execution
→ Grant → Result → Evidence → Outcome → Model Change Proposal
```

这里的能力不是“部门”或“岗位”，而是企业完成目标所需的可评价、可组合、可替换的供给。一个能力可以由人、Agent、软件、设备、外部机构共同提供；责任组织与能力网络是两张独立但关联的地图。

我理解的关键点是：**目标分解与能力识别是 EOI 的经营智能，不是调用方的责任。** 如果调用方还要先列出“我需要哪些能力”，系统就只是工作流引擎，不是 EOI。

### 1.5 人机分工：AI 是智能与执行力量，不是责任主体

EOI 对 AI 的定位非常克制：

- AI 可以理解企业、生成模型草稿、提出经营建议、规划任务、执行有边界的动作。
- AI 不能成为责任 Owner；责任链末端必须是自然人。
- AI 对生产模型只能到“建议”为止；进入生产必须编译器验证 + 责任人批准。
- AI 不能绕过 Grant 直接改业务状态；所有有副作用的动作走 EEP + 确定性 Handler。

我理解这不是“安全合规附加项”，而是 EOI 能成立的前提：**AI 越强，越需要把授权、执行、责任三件事分开。**

### 1.6 治理是运行时，不是外挂合规

EOI 把治理写成三条不可交换的不变量：

1. **身份不等于权限**：登录成功不代表能做任何事。
2. **能力不等于授权**：Provider 声明能做，不代表这次可以做。
3. **执行成功不等于业务结果成立**：Provider 返回 success，不代表库存/财务/合同事实已经正确。

因此 Grant 不是角色权限，而是对**一次具体执行**的约束：谁授权、给谁、做什么、对象/金额/地点/数据分类范围、有效时间、风险等级、是否需要审批、是否允许转授、对应哪条策略决策。执行前必须复验，Grant 不能替代实时检查。

### 1.7 EEP 是责任协议，不是 RPC 封装

我理解 EEP 的八个对象——Request、Grant、Session、Result、Event、Evidence、Accountability、Adapter——不是“多几个表”，而是让执行可追责的最小协议：

- Session 要能承载毫秒级软件调用，也要能承载几天的人/外部/设备任务；`Waiting`、`Suspended`、`Cancelled` 都是正常状态。
- Result 要分三层：执行状态、业务结果、证据质量；`success: true` 不是业务成立。
- Accountability 必须同时定位 Requester、Actor、Authorizer、Owner；四者不可为空，Owner 必须是自然人。
- 执行可以外包，责任不能外包；争议处理从责任记录开始，不从聊天记录开始。

### 1.8 能力网络是“能力资产”，不是 Provider 列表

我理解的能力网络至少有三层视图：

- **Capability Map**：企业需要什么能力（L1 领域 → L2 能力组 → L3 能力 → L4 组件）。
- **Capability Portfolio**：企业实际拥有什么（提供者结构、成熟度、质量、容量、成本、风险、未来方向）。
- **Capability Strategy**：建设、增强、自动化、购买、合作、保留、退出。

能力契约要有输入/输出/证据/风险/成本/质量；绑定要可解释、可监控、可评价；缺口要分 Coverage / Quality / Capacity / Availability / Resilience / Governance，而不是“数量相减”。

### 1.9 进化闭环

EOI 的最终差异不是“能跑”，而是“能进化”：

```text
经营结果 → 偏差/异常/归因 → 模型变更建议
→ 编译器验证 → 人批准 → 灰度 → 新模型版本
```

历史实例必须钉住它创建时的模型版本；模型升级不等于历史交易按新模型重解释。模型回滚也不等于交易回滚。

### 1.10 行业无关内核

核心只认通用原语：EntityType、Attribute、RelationType、Lifecycle、Command、Rule、EventContract、Objective、Activity、Task、Orchestration、Outcome、Capability、Provider、Manifest、Binding、Evaluation、Request、Grant、Session、Result、Evidence、Accountability。

行业词只能进领域包、Provider、连接器、租户配置。验收硬标准不是“有几个行业包”，而是“新增一个差异很大的行业，核心零改动”。

### 1.11 一句话再压缩

> **EOI = 企业模型的编译器 + 经营运行时 + 责任协议 + 能力市场 + 进化闭环。**

如果只保留一个判断标准：**给定一个目标和经营约束，系统能否在不改代码、不要求人预先列任务的前提下，生成可执行的活动/任务图，按 Grant 执行，拿到可验证结果，并把偏差变成模型变更建议。**

## 2. 现有程序的真实状态

| 层 | 已经真实成立 | 仍是骨架/形式 |
|---|---|---|
| 确定性内核 | PG 对象状态、命令状态机、事务、幂等、RLS、审计哈希链、租户暂停 | 规则、前置条件、事件契约、编排未进入模型/运行时 |
| 模型平台 | 模型包、版本、摘要、发布/灰度/回滚、八阶段报告、EOM 九域校验 | 类型引用不解析、依赖只是清单、测试只生成不执行、签名未进发布/加载链路 |
| 经营运行时 | Objective/Activity/Task/Outcome 对象、计划生成、任务依赖、Execution 关联 | 目标分解靠 `Needs` 输入、单 Activity、无调度器/异常升级/动态重规划、Actual 靠外部传值 |
| EEP | Grant/Execute/Result/Accountability、幂等、Adapter 分发、unknown 队列 | Grant 自签、Session 只记成功、失败无 Session、责任四角色不完整、业务结果未分层 |
| 治理 | Policy/Approval/Trust/Delegation、决策日志、审计、四眼变更检查 | 无 Risk Engine、审批不进执行、策略上下文 `nil/""` 导致 fail-open、Grant 无签名/scope/limits |
| 能力网络 | Capability Catalog、Provider Registry、Map/Portfolio、Binding 持久化、跨租户 Offer/Share | Map 只是供需计数、无成熟度/组合/评价/SLO；执行侧 fan-out 所有 Provider，不用 Binding |
| 智能 | Understanding/Draft/Analysis API、评估集、LLM 适配器代码、Tool Gateway | 理解是关键词、草稿是固定模板、LLM 未接线、Agent Run 是手工 CRUD、无自动循环 |
| 组织/设备 | 组织树、模型继承、设备 Registry/Trust/Heartbeat、离线 Grant 协议、P7 PG 化 | 组织不参与运行时/策略/配额；设备无 capabilities/密钥证明/Rust/物理驱动；离线 Grant/outbox/sync 仍内存 |
| 体验 | 八工作空间、模型 section 投影、角色 schema、可编辑表单 | 角色 schema 手工维护、UI 仍模板化、未做到“同一对象不同角色完全由模型生成” |
| 生产运营 | OIDC/Dex、KMS、计费、Stripe、HA/PITR、SLO、Grafana、on-call relay | 单区域、审计归档内存、外部 IdP/SCIM bearer、HSM、自动 failover、真实 LLM 密钥仍缺 |

P7 之后，组织/设备/能力网络的“重启丢失”已经关闭；但上表说明，**持久化只是让对象记得住，不等于让对象参与经营。**

## 3. 关键偏差

### 3.1 模型不是运行时的因果源

**代码事实：**

- `internal/kernel/kernel.go` 的 `Package` 只有 `Entities / Commands / Capabilities / Goals / Workspaces / Relations / Metrics / CapabilityCatalog / DataContracts / Agents / Policies / EOM`；没有 `Rule`、`EventContract`、`Activity`、`Task`、`Orchestration`、`Outcome`、`Constraint`、`Precondition`。
- `internal/kernel/eom.go` 的 `EOMElement` 只有 `ID/Name/Description/Owner/Refs`；`EnterpriseModel.Validate` 只检查九域非空、引用可解析、价值图谱有边。EOM 是“引用式说明”，不是可执行语义。
- `internal/runtime/runtime.go` 与 `internal/pg/service.go` 的 `Execute` 只做“实体存在 + from/to 状态合法 + 属性校验”，没有规则求值、前置条件、事件契约、活动/编排。
- `internal/pg/full.go` 的 `active_model` 是 **tenant 级**；`organization_node.model_package_id` 只被 `/organization/.../model` 读取，执行路径不查组织节点。

**与文档要求的差距：**

`02` 要求三层模型、八个模型域；`03` 要求 Structural/Behavioral/Operational 三层分工，Behavioral 包含前置条件、规则、事件、影响；`06` 要求 EOM 九域；`30` 要求核心原语包含 Rule、EventContract、Activity、Orchestration、Outcome。当前只实现了 Structural 的一部分（实体/状态/关系/属性）和 Behavioral 的一部分（命令状态转换），Operational 只到 Goal/Activity/Task 的计划骨架。

**后果：**

- 改 EOM 不会改变运行时；EOM 与实际执行可以长期不一致。
- 组织节点声明了 `model_package_id`，但集团子公司的执行仍用租户级 `active_model`；“组织级模型继承”是查询 API，不是运行时事实。
- 模型包无法表达“金额不能为负”“信用不足拒绝确认”“VIP 免检”“活动输出必须被下游消费”等企业规则。

这是最根本的偏差：**EOI 说“模型即产品”，当前程序是“模型包 + 一套通用状态机”，模型不是因果源。**

### 3.2 编译器的“通过”是形式通过

**代码事实：**

- `internal/model/compiler.go` 的 `generateModelTests` 只生成 `ModelTest{ID, Kind, Target, Description}` 描述符；`markStage(report, "test_generation", "passed", "%d deterministic tests generated")`。**没有任何测试被执行。**
- `checkTypes` 只校验属性类型字符串；`reference<...>` / `enum<...>` 只检查前缀，不解析目标实体/枚举是否存在。`checkDependencies` 只要求 `DependenciesOf` 非空；`DependenciesOf` 只是把本包对象列成清单，不是依赖图，也没有外部包版本。
- `checkSemantics` 只检查 goal→capability、command permission 非空、risk 合法；没有规则矛盾、状态可达性、活动输出、生命周期完整性。
- `checkPolicies` 只检查 R4/R5 必须 `RequiresApproval`、policy 权限不能 `*`、agent tool 不能 `*`；没有 AI propose/approve/execute 职责分离、没有法人/对象/金额/地点范围、没有明文秘密扫描、没有敏感字段分类检查、没有生产包签名检查。
- `CheckCompatibility` 只覆盖实体删除、字段删除/类型变化/变必填、状态删除、命令删除、workspace 新增警告；没有权限、指标、数据契约、Agent、Policy、EOM、历史实例迁移。
- `internal/model/signing.go` 有 HMAC 签名/验签，但只在测试中使用；`CreateModelRelease` / `LoadModel` 没有调用验签。
- 编译报告没有外部依赖列表、compiler version、validation summary；`Package` 本身没有 `depends_on`。

**与文档要求的差距：**

`03 §3` 要求类型检查解析引用、语义验证检查规则矛盾/活动输出/生命周期、依赖分析建立模型依赖图、治理检查拒绝高风险授权链/通配符/秘密/未签名包、兼容性覆盖权限/指标/历史、测试必须确定性执行、打包包含依赖/版本/验证报告/摘要并签名。

**后果：**

- “八阶段全通过”只能证明“JSON 结构 + 状态机 + 少量策略字符串”合法，不能证明模型可生产。
- 一个没有规则、没有活动、没有事件契约的模型包也能通过；它运行起来只是一个状态机。
- 未签名包可以进入生产；模型完整性依赖数据库权限，不依赖密码学。

### 3.3 经营运行时仍是“计划生成器”

**代码事实：**

- `internal/operating/objective.go` 的 `Objective` 必填 `Needs []CapabilityNeed`；`PlanFromObjective` 在 `len(obj.Needs)==0` 时直接报错。
- 它只生成一个 `Activity`，每个 `CapabilityNeed` 生成一个 `Task`；`DependsOn` 由调用方在 need 上声明；没有目标分解、能力识别、活动生成、编排组合、调度器、优先级队列、异常升级、动态重规划。
- `EvaluateObjective` 的 `actual` 由调用方传入；`SetOperatingActual` 是 API 写值，不从事件/指标/财务/库存结果归集。
- `Outcome` 有 Metric/Target/Actual/Variance/Guardrail/Attribution，但没有“证据来自哪里、谁验证、置信度多少”的闭环。

**与文档要求的差距：**

`30 §3.2` 要求 Objective/Activity/Task/Execution 四层、目标分解、活动生成、任务编排、调度、异常升级、Outcome 归集与验证；`37` G04 的关闭标准是“给定目标和经营约束，生成可执行活动与任务图，而不是要求人预先列出 TaskSpec”。当前只是把“TaskSpec”换成了“CapabilityNeed”，**分解责任仍在调用方**。

**后果：**

- EOI 与普通工作流引擎的分水岭没有出现：系统仍要人告诉它“需要哪些能力、谁依赖谁”。
- 经营结果靠人填 actual；任务完成与目标达成没有自动关联；进化闭环没有数据起点。

### 3.4 授权是“自签权限令牌”，不是授权链

**代码事实：**

- `internal/eep/eep.go` 的 `Grant` 字段只有 `OwnerID/OwnerKind/ActorID/Capability/EntityType/EntityID/Permission/Risk/MaxCalls/Used/ExpiresAt/RevokedAt`；没有 `Issuer`、`Authorizer`、`Scope`、`Limits`、`NotBefore`、`RiskClass`、`Approval`、`DecisionID`、`PolicyVersion`、`Delegation`、`Signature`。
- `IssueGrant` 要求 `g.ActorID == actor.ID`：**执行者只能给自己签发 Grant**。`OwnerKind` 必须是 `human`，但 Owner 只是字符串，没有自然人身份校验。
- `internal/pg/service.go` 的 `IssueGrant` 同样要求 `g.ActorID == actor.ID`；`Execute` 校验 actor/capability/entity/expiry/max_calls/permission/policy，但没有审批检查。
- `RequiresApproval` 只在编译器检查；`approval_record` / `PutApproval` 只在治理 API 中存在，执行路径从不查询“该命令是否已批准”。
- `decidePolicyTx(ctx, ..., g.Permission, ..., g.Risk, nil, "")`：Grant 与 Execute 两处都把 `dataClasses=nil`、`environment=""` 传入策略引擎。
- `internal/governance/governance.go` 的 `policyMatches`：`len(rule.DataClasses)>0` 时，`in.DataClasses` 为空则规则不匹配；`len(rule.Environments)>0` 且 `in.Environment==""` 时环境限制被跳过。对 deny 规则，这叫 fail-open。
- 没有 Risk Engine；`Risk` 是命令/请求自报的字符串，不是风险分级结果。
- `Accountability` 只有 `RequesterID/ActorID/OwnerID`；`RequesterID` 被赋值为 `ActorID`；没有 Authorizer、没有 delegation chain、没有 Owner 身份解析。

**与文档要求的差距：**

`04 §5` 要求 Grant 是“对一次具体执行的约束”，包含 issuer/authorized_actor、permissions、scope、limits、validity、risk_class、approval、delegation、decision_id、policy_version；`04 §5.2` 要求授权、执行、责任三者分离；`14 §4.3` 要求 policy→risk→approval→decision→grant 同事务；`14 §4.4` 要求执行前复验 scope/金额/数据分类/风险/审批；`14 §4.5` 要求高风险审批人不是执行 Agent；`14 §4.8` 要求无 decision 不签发、需审批不得 active、不得通配符/无限额度。

**后果：**

- “授权代替审批”退化成“执行者给自己发一个权限令牌”；系统无法回答“谁授权”。
- 高风险命令即使 `RequiresApproval=true`，只要 actor 有 permission、能自签 Grant，就能执行；审批记录是摆设。
- 带 data_classes 或 environments 的 deny 策略可能被空上下文绕过；这是安全漏洞，不只是功能缺失。
- 没有金额/法人/对象范围，Grant 不能约束“这笔付款只能给这个供应商、这个法人、这个额度”。

### 3.5 执行协议记录成功，不管理执行

**代码事实：**

- `internal/pg/service_eep.go` 的 `recordEEPSessionTx` 只在执行成功后调用；失败/拒绝路径只写 `appendDenialAudit`，不建 Session。
- Session 固定写 4 个事件：`requested / granted / running / succeeded`；四个事件使用同一个 `now`，是执行后补记，不是运行时状态推进。
- `eep_session.status` 固定 `'succeeded'`；没有 `Created/Authorized/Assigned/Running/Waiting/Suspended/Failed/Cancelled` 状态机。
- `Result` 只有 `State/Event/Accountability/ProviderJobs`；没有 `business_result`、`verification_status`、`confidence`、`evidence quality` 分层。
- `eep_evidence` 只有 `runtime_event` + Adapter 返回的证据；没有“业务结果证据”和“验证结论”分离。
- `UnknownQueue` 有入队/人工兜底，但 Session 不记录 unknown/failed 生命周期。

**与文档要求的差距：**

`04 §6` 要求统一 Session 状态机支持毫秒级到几天的人/外部/设备任务；`04 §7` 要求 Execution Status / Business Result / Evidence 三层；`04 §9` 要求 Accountability 四角色不可为空、Owner 必须是自然人、委托留链、责任不随执行转移；`04 §8` 要求 Execution Event 至少 14 类并带 model package version。

**后果：**

- 系统只在“成功”时留下完整记录；失败、拒绝、超时、等待、挂起没有 Session，争议处理没有完整起点。
- 人工任务、外部供应商、设备任务的“等待/暂停/取消”无法表达；EEP 仍偏向同步 API。
- `success: true` 与业务结果成立没有分层；证据链不足以支持“凭什么相信这个结果”。

### 3.6 智能层是“确定性表单”，不是企业智能

**代码事实：**

- `internal/intelligence/enterprise.go` 的 `Understand` 接受调用方给的 `Facts`；文档抽取 `extractFacts` 按句号切分，`classifySentence` 用关键词表归类，置信度固定 `40`。
- `DraftModel` 无论企业是什么，都生成同一个 `Initiative` 实体、`ActivateInitiative/CloseInitiative` 两个命令、固定 `initiative.*` 能力和固定 workspace；EOM 只是把 understanding 的 facts 填进九个域，没有事实的域用 `Unspecified ...` 占位。
- `internal/intelligence/llm.go` 有 OpenAI-compatible 适配器与 `UnderstandWithLLM`，但生产 API `p5Understand` 调用的是确定性 `intelligence.Understand`；`UnderstandWithLLM` 只在测试中出现。
- `internal/pg/full_platform.go` 的 Agent Runtime 是 `StartAgentRun` / `RecordAgentStep` / `FinishAgentRun` / `ListAgentRuns`：创建 run、手工记录 step、手工结束；没有上下文、规划、工具选择循环、预算控制执行、自动评估。
- `toolgateway` 有外部 HTTP 白名单，但 Agent 不会自动调用；`runAgentTool` 是外部手动触发单个工具。

**与文档要求的差距：**

`30 §3.6` 要求企业理解（文档/制度/业务/数据）、企业设计（模型草稿/影响预览/优化建议）、经营智能（目标规划/异常分析/结果评价）、Agent Runtime（生命周期/上下文/工具/预算/评估/隔离）、Tool Gateway + Sandbox；`05` 要求能力推导带依据、置信度、待确认项；`06` 要求 EOM 从经营事实生成并可进化。

**后果：**

- “AI 原生”目前主要是 API 形态：理解是关键词，草稿是模板，分析是规则，Agent 是手工记账。
- 没有真实 LLM 调用，提示注入/越权/预算评估只在假服务测试中成立。
- 模型草稿不是“这家企业的模型”，而是“所有企业都一样的 Initiative 演示包”；它不能支撑企业设计。

### 3.7 能力网络是目录，且执行侧绕过 Binding

**代码事实：**

- `internal/capability/capability.go` 的 `BuildMap` 只算 `demand` vs `supply` 计数、coverage、gap；没有 L1–L4 能力地图、成熟度 L1–L5、Portfolio 八维、六类缺口、投资/获取策略。
- `BuildPortfolio` 按 `Quality > Cost > Risk` 静态排序，Binding 有效期 24h；没有运行 SLO、成功率、时延、成本回写、自动重绑。
- `internal/pg/provider.go` 的 `enqueueProviderJobsTx` 查询 `provider_connection WHERE tenant_id=$1 AND enabled AND capabilities ? $2`，为**每一个匹配的 Provider** 创建 job；它不读取 `capability_binding.selected`。**执行侧不是“选一个 Provider”，而是 fan-out 给所有 Provider。**
- `capability.Contract` 的 InputSchema/OutputSchema 只在定义/兼容性检查中使用；`enqueueProviderJobsTx` 不校验 payload 是否符合 InputSchema，也不校验返回是否符合 OutputSchema。
- Provider 的 `Quality` 是声明值；没有 Evaluation/历史成功率；`PriceCents` 存在 offer 表，但没有结算/扣费链路。

**与文档要求的差距：**

`05` 要求 Capability Map/Portfolio/Strategy 三视图、L1–L4、成熟度、六类缺口、投资决策、能力评分；`30 §3.3` 要求 Manifest、绑定、发现、匹配、组合、监控、评价；`37` G07/G08 要求契约可校验、绑定可解释可监控；`04 §3` 要求能力 Manifest 不能只是一个名字。

**后果：**

- 企业无法根据能力网络做“自建/购买/合作/退出”的决策；Map 只是供需计数。
- Binding 是展示数据，不是执行事实；执行 fan-out 可能让两个 WMS/两个支付 Provider 同时产生副作用，这是比“没选 Provider”更危险的问题。
- 契约不是运行时契约，Provider 返回什么系统都接受；质量分没有事实依据。

### 3.8 组织、设备、体验仍是注册表/模板

**组织：**

- `organization_node` 已 PG 化（P7），但只被 P5 组织 API 读取；运行时的 `active_model` 是 tenant 级，不按组织节点解析；组织节点没有独立身份、角色、策略、配额、数据隔离。
- 组织树不能重挂（只允许叶子删除），没有组织迁移工作流；集团父子公司的模型继承只是查询结果。

**设备：**

- `device.Device` 没有 `Capabilities` 字段，Registry 不能按设备能力路由。
- `PublicKey` 只用于计算 fingerprint；没有签名挑战/验签，设备身份是声明式的，不是密码学的。
- `device.OfflineGrantStore`、`LocalAgent.Outbox`、`ServerSync` 幂等表仍是内存态；P7 只持久化了 Registry。
- `p5DeviceOfflineExecute` 返回 `"mode": "protocol_rehearsal"`；没有 Rust Device Runtime、真实驱动、物理设备。
- 离线执行只检查 grant 过期/额度、device/operator 匹配、capability/command；没有 scope 属性、操作员认证、可信时间/单调时钟、最大离线窗口、高风险禁止、离线越界冲突处理。

**体验：**

- `role_schema` 是管理端手工写入的字段/动作投影；不是从模型包的 workspace + role 自动生成。
- UI 有模型 section 投影，但仍有控制台模板/固定页面；没有达到“同一业务对象在不同角色下完全由模型生成字段与动作”。

**与文档要求的差距：**

`07` 要求 Business/AI/Device 三执行环境、Device Registry + Local Agent、离线六约束、物理副作用不自动重试；`05` 要求责任组织与能力网络两张地图、Accountability Assignment；`30 §3.8` 要求页面/表单/列表/详情/动作由模型和角色动态生成；`37` G13/G14/G15 的关闭标准都高于“注册表 + 手工 schema”。

**后果：**

- 集团多组织、多地点、多法人场景不能真正运行；组织树是目录，不是治理边界。
- 设备只能做协议演练，不能承担真实打印/扫码/称重等物理动作；离线授权重启即丢。
- 体验层仍可能靠人维护角色 schema，模型变更不能自动传播到界面。

### 3.9 生产运营边界

这些不是 EOI 核心语义，但在对外承诺前必须说清：

- 审计归档 `MemoryStore` 重启丢失；WORM 只是标记，不是对象存储/保留期。
- 单区域、单集群；无自动 failover、跨区域多活。
- 企业 IdP/SCIM bearer、HSM/PKCS#11、外部 on-call URL/secret、真实 LLM 密钥未接。

## 4. 文档声明与代码事实的偏差

现有 `37` / `41` / `42` / `43` 的报告是“批次收口”，不是“哲学收口”。其中一些“已完成”应按“形式完成/核心完成”降级理解：

| 文档声明 | 代码事实 | 更准确的判定 |
|---|---|---|
| `37` G01：EOM 九域完成 | `EOMElement` 只有引用/说明；运行时不消费 EOM | **形式完成**：EOM 可校验，但不是运行语义 |
| `37` G02：编译器八阶段完成 | 测试阶段只生成描述符，不执行；类型引用不解析；依赖只是清单 | **形式完成**：阶段有报告，不等于验证成立 |
| `37` G04：目标驱动完成 | `PlanFromObjective` 要求调用方给 `Needs`；单 Activity、静态依赖 | **部分完成**：去掉了 TaskSpec，但没有能力识别/动态编排 |
| `37` G05/G09：Task/Execution 分离、EEP 协议完成 | Execution 表/Adapter/unknown 有；Session 只记成功、四事件补记 | **部分完成**：对象分离成立，Session/责任链不完整 |
| `37` G07：Binding 持久化完成 | Binding 表存在；执行 `enqueueProviderJobsTx` 不用 selected，fan-out 所有 Provider | **部分完成且执行侧有风险** |
| `37` G10：SoD/四眼核心完成 | `governance/change.go` 有 CheckSeparation；未接入模型发布/执行审批；Approval 不进 Execute | **部分完成**：有一个独立工具，不是运行时治理 |
| `37` G11：LLM 适配器完成 | `llm.go` 存在，生产 API 不用；Agent Run 手工 CRUD | **部分完成**：适配器是死代码，智能仍是骨架 |
| `37` G14：设备核心完成 | Registry PG 化；无 capabilities/密钥证明/Rust/物理驱动；离线 Grant/outbox/sync 内存 | **部分完成**：注册表 + 协议演练，不是 Device Runtime |
| `37` G15：多组织核心完成 | 组织树 PG 化；运行时仍 tenant 级 `active_model`；无组织策略/配额 | **部分完成**：组织目录，不是多组织运行时 |
| `41` A4：LLM/Evaluation 完成 | 假服务评估 6/6；真实 LLM 未接线 | **核心完成（测试边界）**，不是生产智能 |
| `42` P5：组织/设备/网络完成 | P5 当时内存态；P7 已 PG 化 | **P7 关闭持久化；语义仍未闭合** |
| `README`：完整 EOI v1 | 主链骨架成立；上述语义断层仍在 | **Kernel v1 + 试点基线**，不是完整 EOI |

这不是否定已有工作。相反，PG/RLS/OIDC/幂等/审计/HA 这些工程基线是真实资产。问题在于：**批次报告用“接口/表/门禁存在”证明“语义成立”，导致文档比程序更乐观。**

## 5. 缺失清单（按“是否让 EOI 成立”排序）

### P0：不补就不是 EOI

1. **模型语义补全并接入运行时**
   - `Package` 增加 Rule/ERL、EventContract、Precondition、Activity/Orchestration/Outcome、Constraint。
   - EOM 从“说明”变成“经营语义来源”：目标、活动、能力需求、责任分配可被运行时读取。
   - 组织节点模型/策略/配额进入执行上下文，打破 tenant 级 `active_model` 单点。

2. **编译器变成真理门槛**
   - 引用类型解析到实体/枚举；依赖图含外部包版本；语义检查规则矛盾/活动输出/生命周期。
   - 治理检查覆盖 AI propose/approve/execute、法人/对象/金额/地点范围、明文秘密、敏感数据分类、未签名包。
   - 测试阶段执行确定性测试（状态合法/非法、并发、重复提交、超时回滚、迁移）。
   - 发布/加载验签；包内含依赖、compiler version、validation summary、迁移计划。

3. **Grant 变成真授权**
   - issuer/authorizer 与 actor 分离；scope（法人/组织/地点/资源/用途/数据分类/金额）、limits、validity、risk_class、approval、decision_id、policy_version、signature。
   - Risk Engine 计算风险分级；R3/R4 执行前重新决策；审批记录进入 Execute 判定；高风险审批人不得是执行 Agent。
   - Policy 上下文必须传 dataClasses/environment；缺上下文时 fail-closed，不是跳过规则。

4. **EEP 变成责任协议**
   - 完整 Session 状态机：Created/Authorized/Assigned/Running/Waiting/Suspended/Succeeded/Failed/Cancelled；失败/拒绝也建 Session。
   - Result 分 Execution Status / Business Result / Evidence；业务结果需要验证，不以 provider success 为准。
   - Accountability 四角色：Requester、Actor、Authorizer、Owner；Owner 必须自然人并可定位；委托链可追溯。

### P1：让 EOI 从“能跑”到“能经营”

5. **经营运行时**
   - 从 Objective + EOM + 企业事实推导 Capability Needs，而不是调用方输入。
   - Activity/Orchestration 组合（串行/并行/条件）、调度器、优先级、异常升级、动态重规划。
   - Outcome 从事件/指标/财务/库存结果归集，带证据、验证状态、置信度；偏差生成模型变更建议。

6. **企业智能**
   - 真正接入 LLM（带隐私网关/预算/评估），Understanding 有引用、置信度、待确认项。
   - Model Draft 从企业事实生成结构/行为/经营三层，不是固定 `Initiative`。
   - Agent Runtime 有上下文、规划、工具循环、预算、评估、隔离；Tool Gateway 每次调用审计。
   - 模型进化：结果差异 → 影响分析 → 变更建议 → 编译/批准/灰度。

7. **能力网络**
   - Capability Map L1–L4、Portfolio 八维、Strategy 获取方式、六类缺口、投资建议。
   - 契约输入/输出/证据在调用前后校验；Binding 进入执行选择，禁止无条件 fan-out。
   - Provider 评价回写质量/成功率/时延/成本；组合器、fallback、SLO 监控；价格结算。

8. **组织/设备/体验**
   - 组织节点独立身份/角色/策略/配额；运行时按节点解析模型；组织迁移工作流。
   - Device capabilities、密钥挑战/验签、Rust Device Runtime、真实驱动、离线三张表、可信时间/离线窗口/冲突处理。
   - 角色 schema 从模型 workspace + role 生成；同一对象不同角色字段/动作由模型投影。

### P2：生产运营

9. 审计 WORM/对象存储/保留期；企业 IdP/SCIM bearer；HSM/PKCS#11；自动 failover/跨区域多活；外部 on-call；真实 LLM/Stripe 生产凭据；平台管理员与租户 admin 分离。

## 6. 如果只做五件事

按依赖顺序，不要并行铺开：

1. **让模型承载规则/事件/活动，并让运行时消费它们。** 没有这一条，后面都是状态机加壳。
2. **让编译器执行测试、解析引用、验签。** 没有这一条，“编译通过”不可信。
3. **让 Grant 有 issuer、scope、limits、risk、approval、signature。** 没有这一条，“授权代替审批”是空话。
4. **让 EEP Session 覆盖失败/等待/挂起，并补齐四角色责任记录。** 没有这一条，执行不可追责。
5. **让 Objective 推导 Capability Needs，并让 Outcome 从经营事实归集。** 没有这一条，目标驱动与结果经营不成立。

这五条做完，能力网络、企业智能、组织/设备、体验投影才有意义；否则只是在骨架上继续加页面。

> **执行状态（2026-11-30）**：这五条已由 P8 落成并通过 live 验收（`scripts/verify_p8.ps1` 6 步 / 24 检查 `ok=true`，证据 `artifacts/p8_verification.json`），交付细节与剩余边界见 `46-EOI-P8五步收口报告.md`。本节保留为 P8 的验收标准，不再表示“待做”。

## 7. 最后判断

当前程序最值得肯定的地方，是它没有停留在 PPT：它有真实 PostgreSQL、RLS、幂等执行、审计链、OIDC、KMS、HA/PITR、SLO 和可重复门禁。这些是很多“AI 原生”项目没有的工程底座。

但 EOI 的难点从来不是“把模块做出来”，而是**让模型、目标、能力、授权、执行、结果、进化共享同一套语义**。当前程序在这条链上只完成了“模型包 → 命令执行 → 事务/审计”的一段；其余段落有的是 API，有的是模板，有的是内存态，有的是文档声明。

所以我的判断是：

> **它是一个可信的 EOI Kernel v1，不是一个已经成立的 EOI。**  
> 下一步的正确方向不是继续增加模块，而是把“模型→经营”“目标→能力”“授权→责任”三条断链接上。接上之后，现有的 PG/RLS/审计/运营能力才会从“工程底座”变成“EOI 的操作系统底座”。
