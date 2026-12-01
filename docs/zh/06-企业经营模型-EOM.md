# 06 · 企业经营模型 EOM

02 定义了描述企业的语言，03 解决了模型怎么运行，05 解决了能力怎么配置。本篇回答最后一个问题：

> **这些模型依据什么组织在一起？EOI 如何理解一家企业的经营逻辑，并把它变成一套能运行的系统？**

答案是 **Enterprise Operating Model（EOM，企业经营模型）**。

## 1. 定义

> 企业经营模型是对企业如何创造价值、组织经营活动、配置经营能力、治理决策与执行、并实现经营成果的**结构化、可执行描述**。

必须区分：

- **EOM 描述的是企业怎么经营**，不是 EOI 产品自身的技术架构。
- EOI Runtime 按 EOM 运行企业业务。
- AI 帮助建立、理解、演进 EOM，但正式运行的模型必须经过验证、授权、发布。

### 1.1 EOM 回答八个问题

| 问题 | 模型域 |
|---|---|
| 企业为什么存在 | Mission & Strategy |
| 为谁创造价值 | Market & Customer |
| 创造什么价值 | Value Proposition |
| 如何创造价值 | Value Creation |
| 靠什么赚钱 | Business Model |
| 需要什么能力 | Capability Architecture |
| 如何组织经营 | Operating Structure |
| 怎么判断成功 | Performance & Evolution |

八个问题不是八个模块，而是相互约束的关系：

> 战略决定方向 → 经营模式决定价值创造 → 价值创造决定活动 → 活动决定能力 → 能力决定执行 → 结果反过来修正战略与模式。

## 2. 九个模型域

| # | 模型域 | 内容 |
|---|---|---|
| 1 | **Strategic Model** | 使命、愿景、战略方向、战略目标、经营约束 |
| 2 | **Market & Customer Model** | 市场、客户群体、需求、竞争、定位 |
| 3 | **Value Proposition Model** | 产品、服务、客户价值、差异化 |
| 4 | **Business Model** | 收入、成本、定价、交易模式、商业关系 |
| 5 | **Value Creation Model** | 通过采购、研发、生产、销售、交付、服务创造价值 |
| 6 | **Capability Architecture** | 所需能力及组合（引用 05） |
| 7 | **Operating Structure** | 责任组织、活动、资源、地点、协作 |
| 8 | **Governance Model** | 权限、责任、规则、风险、合规、控制 |
| 9 | **Performance & Evolution Model** | 指标、成果、反馈、优化、模式演进 |

前五个描述**价值创造逻辑**；六、七、八描述**如何组织经营**；第九个负责**检验并推动演进**。

## 3. 从商业模式到可运行模型

商业模式画布能说清客户、产品、收入、成本、伙伴，但还不能让系统运行。必须继续推导五层：

| 层 | 内容 | 例（跨境贸易） |
|---|---|---|
| 1 价值创造逻辑 | 怎么赚钱 | 从亚洲采购，卖到欧美，赚差价与服务费 |
| 2 经营活动 | 实际做什么 | 市场研究、客户开发、供应商开发、采购、报价、订单、库存、物流、收款 |
| 3 能力需求 | 需要什么能力 | 市场分析、供应商管理、采购决策、订单管理、物流协调、信用风险 |
| 4 执行组织 | 谁来做 | 人做判断，Agent 做分析，软件做交易，外部做物流与金融 |
| 5 运行模型 | 系统怎么跑 | 对象、状态机、命令、规则、任务、能力绑定、授权、事件、结果 |

只有走到第 5 层，商业模式才算真正变成一套 EOI 系统。

## 4. Value Creation Graph

企业经营不是一条固定流程。真实情况可能是：客户先提需求再找供应商；先发现供应商再找客户；先收预付款再安排生产；先入库再销售；或第三方直发、根本不持有库存。

因此 EOM 的核心结构不是流程图，而是**价值创造图谱**。

### 4.1 六类节点

| 节点 | 含义 |
|---|---|
| Value Node | 价值创造节点 |
| Activity Node | 经营活动 |
| Business Object Node | 业务对象 |
| Capability Node | 经营能力 |
| Resource Node | 经营资源 |
| Outcome Node | 经营结果 |

### 4.2 八种关系

`Creates / Consumes / Transforms / Requires / Provides / Depends On / Produces / Measures`

例：采购活动 → 需要采购分析能力 → 消耗采购资金 → 产生采购订单 → 影响库存与成本结果。

### 4.3 图谱与流程的分工

- **Value Creation Graph 描述稳定的经营结构**：谁需要谁、什么产生什么。
- **Operational Runtime 根据具体目标与条件生成执行计划**：这次先询价还是先评估供应商，由运行时决定。

图谱不是 BPM。把两者混在一起，系统就退化成流程引擎。

## 5. EOM 与三层模型的关系

EOM 不是第三个元模型。它是**经营语义层**，把已有模型组织成完整的企业描述。

| EOM 内容 | 引用哪层 |
|---|---|
| 经营对象、资源、参与方 | Structural Model（02） |
| 业务行为、命令、规则 | Behavioral Model（02） |
| 目标、活动、任务、计划 | Operational Model（02） |
| 能力需求与提供者 | Capability Network（04、05） |
| 能力战略与组合 | Capability Portfolio（05） |
| 责任、权限、风险 | Accountability & Governance（02、04） |
| 执行请求、执行会话 | EEP（04） |
| 经营成果与反馈 | Outcome Model（02、03） |

**EOM 只做三件事**：声明这家企业选了哪些模型、它们之间怎么关联、当前生效的是哪个模型包。它不重复定义对象，也不成为「万能大 JSON」。

## 6. 四层生成机制

| 层 | 作用 | 例 |
|---|---|---|
| **1 Universal Enterprise Ontology** | 跨行业通用语义 | Enterprise、Customer、Order、Payment、Capability |
| **2 Domain Knowledge** | 领域知识参考 | 制造业的 BOM、工艺；贸易的报关、汇率 |
| **3 Enterprise-specific Model** | 这家企业自己的模型 | A 企业采购入库后销售；B 企业接单后采购、不持有库存 |
| **4 Runtime Model Package** | 编译后的运行包 | 版本化、带依赖、可发布 |

同样属于贸易行业，A 与 B 的经营模型不同——**行业相同不等于模型相同**。领域知识只提供候选概念与约束，不决定结构。

这就是 One Product, Every Enterprise 的实现逻辑：一套产品，承载不同企业模型，而不是每个行业复制一套软件。

## 7. EOM Package

不是把九个域塞进一个 JSON，而是一个**引用式**的模型包：

```json
{
  "eom_id": "eom.trade.company_a",
  "tenant_id": "company_a",
  "version": "1.0.0",
  "strategy_model": {"mission": "...", "objectives": ["obj_growth_2027"]},
  "value_creation_model": {"activities": ["act_procurement", "act_sales"], "relations": []},
  "capability_architecture": {"required": ["cap_procurement", "cap_credit"]},
  "operating_structure": {"organizations": ["org_sales"], "locations": ["loc_gz"]},
  "governance_model": {"policies": ["pol_credit_limit"]},
  "performance_model": {"metrics": ["metric_gross_margin"]}
}
```

实际数据库中，每个域有自己的定义表、实例表、版本与依赖；EOM Package 只保存引用与组合关系。

## 8. 来源、置信度与批准

AI 推导出的重要经营定义，必须保留来源，否则推断会悄悄变成「正式制度」。

```json
{
  "element_id": "activity.procurement",
  "element_type": "business_activity",
  "definition": {"name": "采购管理"},
  "provenance": {
    "source_type": "inferred",
    "sources": ["interview_001", "purchase_order_history"]
  },
  "confidence": 0.96,
  "approval": {"status": "pending"}
}
```

| 来源类型 | 含义 |
|---|---|
| **Explicit** | 企业明确提供 |
| **Observed** | 从实际数据观察 |
| **Inferred** | AI 推导 |
| **Imported** | 从外部系统导入 |
| **Standard** | 通用或领域知识库 |

`approval.status` 未通过前，该定义不能进入生产模型包。

## 9. EOM 级验证

03 的 Compiler 验证单个模型是否合法。EOM 还要验证**整家企业模型是否完整、一致、可运行**。

| 检查 | 问题 |
|---|---|
| Strategic Alignment | 活动是否支持战略目标 |
| Value Creation Completeness | 价值创造所需活动是否齐全 |
| Capability Coverage | 关键活动是否有能力支撑 |
| Accountability Coverage | 关键决策与风险是否有责任人 |
| Behavioral Completeness | 必要业务行为是否存在 |
| Data Completeness | 执行所需数据是否可获得 |
| Execution Feasibility | Provider 是否真的能执行 |
| Governance Consistency | 授权、规则、风险控制是否一致 |
| Outcome Measurability | 经营成果是否可验证 |

**例：赊销模型缺口。**
EOM 定义了「向客户提供赊销」，但检查发现：没有信用评估能力、没有信用额度对象、没有授信规则、没有逾期监控、没有应收风险指标。这不是配置错误，而是**经营模型存在风险缺口**，必须补能力、补行为、补治理、补数据。

## 10. 两个 AI 模式

最常见的架构错误：让一个 Agent 同时理解企业、改模型、生成流程、执行交易、评价结果。这样设计与执行的边界会消失。

| 模式 | 负责 | 工作层 |
|---|---|---|
| **Enterprise Design Intelligence** | 理解企业、生成 EOM、识别缺口、推荐能力组合、提出变更、解释依据 | Model Studio / Evolution |
| **Enterprise Operating Intelligence** | 理解当前目标、分析状态、组织活动、调度能力、监督执行、评价结果 | Runtime |

两者共享同一套语义与模型定义，但职责不同。

```
Design Intelligence → EOM + Registry →（验证/授权/发布）→
Operating Intelligence → EEP + 人/Agent/软件/设备 → 结果
```

运行中发现「某种做法更好」，不能直接改生产模型。必须回到设计侧，走变更、验证、授权、发布。

## 11. 五类企业经营变化

| 变化 | 例 | 影响 |
|---|---|---|
| **Strategic** | 进入新市场 | 战略、目标、能力 |
| **Business Model** | 批发转平台 | 商业模式、交易、活动 |
| **Operational** | 改采购与交付方式 | 活动、任务、能力 |
| **Organizational** | 合并部门、换负责人 | 责任、授权、组织 |
| **Technology** | 引入新 Agent 或系统 | Provider、Binding、行为 |

新增一个翻译 Provider，可能只改 Manifest 与 Binding；从经销商转平台，可能重建客户/供应商关系、交易对象、收入结算、活动、责任结构、能力组合。

**变化类型决定变更范围，不能一律走「全量重编译」。**

## 12. 五种视图

企业用户不该直接面对九个模型域和大量元数据。

| 视图 | 给谁 | 看什么 |
|---|---|---|
| **Executive** | 经营负责人 | 全景、战略目标、价值结构、关键指标、能力缺口、重大风险 |
| **Operating Model** | 经营管理者 | 活动地图、依赖、能力配置、资源、责任、运行状态 |
| **Capability** | 能力负责人 | 能力地图、成熟度、Provider 分布、成本、质量、投资计划 |
| **Governance** | 治理人员 | 责任组织、授权结构、关键决策、风险规则、审计、变更审批 |
| **Model Studio** | 模型设计者与 AI | 三层模型、能力模型、依赖、验证、发布 |

**用户不应该为了使用 EOI 而学习元模型。** 他们通过自然语言、工作台、业务视图和可视化模型参与建模。

## 13. EOM 交付基线：Customer-to-Cash

不要一开始建模整个企业。选一条完整价值链验证。

**Customer-to-Cash**：客户识别 → 客户开发 → 报价 → 合同 → 销售订单 → 信用审核 → 履约 → 发货 → 开票 → 收款 → 结果评价。

选它的原因：能同时验证对象、行为、活动、能力网络、人机协作、外部系统、责任授权、交易一致性、成果评价。

| 模块 | 交付基线目标 |
|---|---|
| EOM Definition | 定义 C2C 经营模型 |
| Structural | 客户、产品、报价、订单、发票、收款 |
| Behavioral | 报价确认、订单确认、发货、开票、收款 |
| Operational | 活动与任务 |
| Capability Network | 人、Agent、软件 Provider |
| Governance | 授权、责任、审批、审计 |
| EEP | 执行请求与结果回传 |
| Outcome | 收入、毛利、回款、交付表现 |

完整基线不需要全行业知识图谱，也不自动修改生产模型。只需证明：**EOI 能理解一家真实企业的经营方式，并生成一套可运行的系统。**

## 14. 经营主线（收尾）

七段经营主线（**不是产品分层**；产品分层与模块边界见 10）：

1. **Enterprise Understanding** — 理解战略、模式、环境、实际行为
2. **Enterprise Operating Model** — 统一的经营模型与价值创造结构
3. **Enterprise Capability Architecture** — 能力地图、组合、战略
4. **Model System** — 三层模型 + Compiler + Registry + Runtime
5. **Intelligence & Orchestration** — 分析、规划、任务、能力匹配、编排
6. **Execution & Governance** — EEP、授权、责任、人/Agent/软件/设备执行
7. **Outcome & Evolution** — 验证结果、评价能力、推动模型演进

这七段不是单向流水线，而是带反馈的企业运行主线。

**判断标准只有一条：** 企业换一种经营方式时，是「重新买一套软件」，还是「发布一个新的模型包」。前者是 ERP，后者才是 EOI。
