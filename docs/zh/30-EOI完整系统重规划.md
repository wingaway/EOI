# 30 · EOI 完整系统重规划（行业无关版）

> 日期：2026-11-28
> 定位：推翻“围绕 C2C 切片继续加功能”的路线，重新规划完整 EOI。
> 项目独立性：本规划只以 EOI 自身文档与代码为依据，不引用任何其他项目经验、偏好或记忆；C2C 仅作为展示用例，不作为产品边界。
> 进度补充（2026-11-30）：P0/P1/P2/P3-A 已完成，P4-A/B/C/D/E 与 P3-B/C/D 已落地核心。当前状态以 37 的 `3.5` 与 40 号收口报告为准；本规划保留原始批次设计。

## 0. 结论

完整 EOI 不是“更大的 C2C”，也不是任何垂直行业系统。

> **EOI = 行业无关的企业经营操作系统。核心只提供通用经营原语；行业语义由模型包、能力 Provider、连接器和租户配置注入。**

因此：

- C2C 从产品主线降级为 `examples/domain-packs/c2c`；
- 核心不允许出现订单、库存、发票、患者、工单、设备等行业词；
- 新增行业不应改核心表、核心 API、核心页面，只新增领域包；
- 验收通用性的硬标准是：同一套内核运行 3 个差异很大的领域包，核心零改动。

## 1. 重规划原则

1. **核心行业无关**：核心只认对象、关系、状态机、命令、规则、目标、活动、任务、能力、Provider、Grant、证据、责任、策略、指标。
2. **模型即产品**：企业的对象、行为、流程、权限、指标都由版本化模型包定义，不写死在代码里。
3. **确定性执行**：AI 负责理解、建议、规划；授权、状态转换、交易提交由确定性运行时完成。
4. **人类最终责任**：AI 可以执行，但不能成为责任 Owner。
5. **数据权威边界**：EOI 统一经营视图，但不擅自成为库存、资金、财务凭证的权威写入方。
6. **先内核，后行业**：先证明通用内核，再做领域包；不再用单一行业反推核心架构。
7. **可验证**：每个重要动作都能回答谁授权、依据什么规则、发生了什么、谁负责。

## 2. 系统边界

| 层 | 放什么 | 不放什么 |
|---|---|---|
| EOI Core | 通用模型、运行时、能力、EEP、治理、数据接口、体验壳、智能服务 | 任何行业对象/流程/报表 |
| Domain Pack | 对象定义、状态机、命令、角色、审批规则、KPI、种子数据、页面配置 | 核心表结构、核心路由、核心权限判断 |
| Adapter | ERP/WMS/PSP/CRM/MES/设备/邮件/支付等连接器 | 业务规则 |
| Tenant Config | 租户身份、策略、配额、连接器凭据、模型版本 | 其他租户数据 |
| Experience | 按模型与角色动态生成的工作空间 | 硬编码订单页/库存页 |

## 3. 八个模块组（全部行业无关）

### 3.1 Enterprise Model Platform

- 任意对象类型、属性、关系、生命周期建模；
- 命令、规则、状态机、事件契约；
- 目标、活动、任务、编排定义；
- 能力需求与 Provider 契约；
- 编译：类型、语义、依赖、策略、兼容性、测试、打包；
- 版本、依赖图、影响子图、发布、灰度、回滚；
- 产出：不可变 Enterprise Model Package。

**边界**：只定义、验证、发布，不执行交易。

### 3.2 Enterprise Operating Runtime

- Objective / Activity / Task / Execution 四层对象；
- 目标分解、活动生成、任务编排、调度、异常升级；
- 任务与人/Agent/软件/设备的匹配请求；
- Outcome 归集与经营结果验证；
- 不直接操作行业业务表。

### 3.3 Capability Network

- Capability Registry：企业需要什么能力；
- Provider Registry：人、Agent、软件、设备、外部组织；
- Manifest、绑定、发现、匹配、组合、监控、评价；
- Capability Map / Portfolio / Strategy 三张视图；
- 能力评分、缺口分析、投资建议；
- 只做匹配与评价，不替 EEP 授权或执行。

### 3.4 EEP Execution Platform

- Execution Request / Grant / Session / Result / Event；
- Accountability Record；
- 四类执行者 Adapter：Human / Agent / Software / Device；
- 幂等、重试、补偿、unknown-result 人工兜底；
- 执行证据与责任链；
- 不承担业务编排，不重新实现能力匹配。

### 3.5 Governance & Accountability

- Identity、Policy、Authorization、Risk、Data Protection、Trust；
- PDP/PAP 与各执行点 PEP；
- 审批、转授、委托链；
- 决策记录、审计、责任视图；
- 模型变更治理；
- 权限是通用资源/动作/范围，不是行业权限枚举。

### 3.6 Enterprise Intelligence

- 企业理解：文档、制度、业务、经营数据；
- 企业设计：模型草稿、影响预览、优化建议；
- 经营智能：目标规划、异常分析、结果评价；
- Agent Runtime：生命周期、上下文、工具、预算、评估、隔离；
- Tool Gateway 与 Sandbox；
- AI 只能提出请求，不能绕过 Grant 直接改业务状态。

### 3.7 Enterprise Data & Integration

- Canonical Enterprise Data Model；
- Connector Registry、API Gateway、Data Access Gateway；
- 外部系统 Adapter、字段/语义映射、事件接入；
- 双向/单向同步、数据质量、主数据整合；
- System of Record Registry：明确每类数据权威源；
- 数据访问的用途、脱敏、外发、记忆边界。

### 3.8 Experience Platform

- Executive / Manager / Employee / Agent / Capability / Model Studio / Operations / Governance 工作空间；
- 页面、表单、列表、详情、操作按钮由模型和角色动态生成；
- 同一业务对象在不同角色下展示不同字段与可执行动作；
- 不硬编码任何行业页面。

## 4. 通用原语（核心数据模型）

核心只允许以下原语，行业词一律禁止进入核心 schema：

| 类别 | 原语 |
|---|---|
| 结构 | EntityType、Attribute、RelationType、Lifecycle |
| 行为 | Command、Rule、StateMachine、EventContract |
| 经营 | Objective、Activity、Task、Orchestration、Outcome |
| 能力 | Capability、Provider、Manifest、Binding、Evaluation |
| 执行 | Request、Grant、Session、Result、Evidence、Accountability |
| 治理 | Identity、Policy、Decision、Approval、Delegation、Audit |
| 度量 | Metric、Target、Actual、Maturity |
| 集成 | Connector、SystemOfRecord、SyncCursor、Mapping |
| 体验 | Workspace、View、Action、Permission |

领域包把行业对象映射到这些原语；核心不认识“订单”，只认识 `EntityType=sales_order` 的实例与命令。

## 5. 代码重整

### 5.1 保留并抽象

- `internal/modelpkg`：编译、依赖、包摘要、租户重写；
- `internal/modelruntime`：通用对象/命令/状态机执行；
- `internal/execution`：EEP 协议、Grant、Session、Result、Outbox；
- `internal/security`、`internal/authn`、`internal/authz`：身份、策略、决策、审计；
- `internal/pgtenant`、`internal/observability`、`internal/kms`：租户、指标、密钥；
- `internal/capability`：Provider Registry 与通用 Provider 契约；
- `internal/testplan`：通用验收。

### 5.2 降级为领域包

- `internal/c2c` 整体移入 `examples/domain-packs/c2c`；
- C2C 的 schema 改为领域包迁移，不进入核心 schema；
- C2C 的 HTTP 路由改为通用命令 API 的领域注册；
- Operator UI 改为通用 Workspace Shell + C2C 页面配置；
- C2C 只保留为回归模型与展示用例，不再扩展业务功能。

### 5.3 删除/重写

- 核心中所有订单、支付、库存、退货、发票专用表与路由；
- 硬编码行业字段、行业状态、行业权限；
- 以 C2C 页面为中心的体验层；
- 任何“新增行业要改核心”的耦合点。

## 6. 分阶段重规划

### Phase 0：冻结与解耦审计（1–2 周）

- 冻结 C2C 新功能；
- 扫描核心代码、schema、API、UI 中的行业耦合；
- 输出“保留/抽象/迁移/删除”清单；
- 定义核心原语与领域包契约 v0。

**退出**：C2C 不再位于主产品路径；核心行业词清单为零或全部有迁移计划。

### Phase 1：通用模型与运行时内核（4–6 周）

- 通用 EntityType/Attribute/Relation/Lifecycle；
- 通用 Command/Rule/StateMachine/Event；
- 编译八阶段与影响子图；
- 模型包版本、依赖、发布、回滚；
- 用两个玩具领域包验证：销售订单、服务工单。

**退出**：两个领域包共用同一运行时，核心零改动。

### Phase 2：Operating Runtime + Capability Network（4–6 周）

- Objective/Activity/Task/Execution 四层对象；
- 任务编排、调度、异常、Outcome；
- Capability/Provider/Manifest/Matcher/Composer/Evaluator；
- 能力地图、组合、评分、缺口。

**退出**：一个目标可自动拆成任务并匹配 Provider，结果可归集。

### Phase 3：EEP + Governance 通用化（3–4 周）

- 四类 Adapter 契约；
- Grant 范围/额度/有效期；
- 审批、转授、委托、责任记录；
- 通用 PDP/PAP/PEP；
- 审计、证据、unknown-result 兜底。

**退出**：任一领域包的动作都必须经 Grant，越权与超界被拒。

### Phase 4：Data & Integration（3–4 周）

- Canonical Data Model；
- Connector Registry、System of Record；
- 数据访问网关、脱敏、用途边界；
- 外部事件接入、同步、映射。

**退出**：领域包可接一个外部系统，权威源明确，不复制全部数据。

### Phase 5：Experience Platform（4–5 周）

- 通用 Workspace Shell；
- 模型驱动页面/表单/列表/详情/动作；
- 角色化视图与权限裁剪；
- 不再硬编码行业页面。

**退出**：新增领域包只配页面定义，不改前端代码。

### Phase 6：Intelligence + Agent Runtime（4–6 周）

- 企业理解、模型设计、经营规划；
- Agent 生命周期、上下文、工具、预算、评估；
- Tool Gateway 与 Sandbox；
- Prompt Injection 防护。

**退出**：Agent 只能提出请求，不能绕过 Grant 执行交易或设备动作。

> 2026-11-30 状态：P5-A 已落地企业理解（来源/事实/九域缺口）、模型草稿（`proposed` + 八阶段编译）、经营分析（Metric/Target/Actual + 证据发现）、OpenAI-compatible LLM 适配器与 6 项行为评估；P5-B 已落地组织树/模型继承、显式共享能力网络、Device Registry/Local Agent 离线协议；`verify_p5.ps1` 9 步 / 42 检查 `ok=true`。真实 LLM 密钥、在线红队平台、Rust Device Runtime 与物理设备驱动仍未接，见 41/42 号报告。

### Phase 7：平台运行能力（4–6 周）

- 多租户、配额、计费、租户开通；
- OIDC/SSO、云 KMS/HSM；
- 备份/PITR、跨 AZ、容量与长稳；
- Trace、告警、SLO、on-call；
- 部署模板、升级回滚、支持流程。

**退出**：单租户可生产上线；多租户可开通复制。

> 2026-11-30 状态：多租户、配额、计费、OIDC、KMS、备份/PITR、Trace、告警、SLO、部署与升级回滚已落地到试点/运营基线；租户暂停强制、审计导出、OIDC 角色去重与 SLO runbook 已在 P2 收口；P3-A 已补租户状态 2s TTL 缓存、跨实例 LISTEN/NOTIFY 失效与缓存指标。仍缺企业 IdP/SCIM、HSM、自动 failover/跨区域多活与生产级 on-call 常驻，见 36/39 号报告；核心语义差距见 37 号、批次见 38 号。

### Phase 8：通用性验收（3–4 周）

同一套内核运行 3 个差异很大的领域包：

1. 销售订单类；
2. 服务工单类；
3. 设备维护/采购类。

要求：核心零改动；模型包独立发布；权限、审计、结果一致；无行业硬编码。

**退出**：通用性成立，C2C 只是其中一个展示包。

> 2026-11-30 状态：P4-A 四包（销售/服务/设备/门诊）与 P5-B 新增制造/零售两包，共六包零核心改动通过八阶段编译与 EOM 校验；跨行业回归套件与包间价值图谱业务细化仍待补，见 42 号报告。

## 7. 验收标准

### 架构

- 核心 schema 无行业词；
- 核心 API 无行业命令；
- 核心 UI 无行业页面；
- 新增领域包不改核心代码。

### 功能

- 目标→能力→任务→授权→执行→结果闭环；
- 模型版本不影响历史实例；
- 模型变更影响子图可分析；
- 权限、审批、委托、责任可追溯；
- 外部系统权威源明确。

### 非功能

- 多租户隔离；
- 备份恢复与 RPO/RTO；
- 可观测性与告警；
- 容量与长稳；
- 安全与秘密扫描。

## 8. 首批 30 天

1. 冻结 C2C，输出行业耦合清单；
2. 定义核心原语与领域包契约 v0；
3. 把 C2C 移出主路径，建立 `examples/domain-packs/c2c`；
4. 用销售订单、服务工单两个玩具包跑通同一运行时；
5. 输出完整系统架构 v1 与代码迁移计划。

## 9. 风险

| 风险 | 处理 |
|---|---|
| 过度抽象，什么都做成通用导致不可用 | 用 3 个差异领域包做验收，抽象必须有真实用例 |
| 领域包变成隐藏核心 | 领域包只能通过公开契约扩展，不能改核心表 |
| 多租户与模型版本复杂 | 先单租户通用内核，再多租户；版本按租户钉住 |
| 旧 C2C 代码拖累 | 冻结、降级、只保留可复用内核 |
| AI 绕过治理 | Tool Gateway + Grant + 确定性 Handler，AI 只提案 |

## 10. 结论

EOI 的完整系统不是“把所有行业功能做进去”，而是：

> **核心足够抽象，模型足够表达，执行足够确定，治理足够可审计，体验足够可配置，行业足够可插拔。**

C2C 只作为第一个展示用例；下一步从 Phase 0 开始，不再扩展任何行业业务。
