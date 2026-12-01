# 04 · 执行协议 EEP

03 解决了「模型如何运行」。本篇解决一个更底层的问题：**人、AI Agent、业务软件、外部服务、物理设备，如何用同一套契约协作。**

EOI 接到的任务可能是：「检查这批货的库存，不足就安排补货。」参与者包括 AI Agent、WMS、仓库员工、扫码枪、采购系统、供应商、负责人。它们的运行环境、权限、响应时间完全不同。不能为每一种参与者设计一套任务机制。

因此需要：

> **Enterprise Execution Protocol（EEP）**——定义企业经营层面的统一执行语义。

它不取代 HTTP、gRPC、MQTT：

- HTTP / gRPC 负责**如何通信**。
- EEP 负责**执行什么、谁执行、依据什么授权、如何返回结果、如何确认结果**。

## 1. 五类执行主体

| 主体 | 示例 | 特点 |
|---|---|---|
| **Human** | 员工、经理、专家 | 判断、操作、承担责任 |
| **AI Agent** | 销售 Agent、采购 Agent | 理解、推理、规划、执行授权任务 |
| **Business Software** | ERP、CRM、WMS | 确定性业务处理 |
| **External Service** | 供应商、物流商、支付机构 | 外部专业能力 |
| **Physical Device** | 扫码枪、打印机、电子秤 | 物理世界感知与操作 |

它们都可以注册为 **Capability Provider**。

```
Capability Definition → Provider → Binding → Execution Task → Execution Result
```

**EOI 组织的是能力，不是 Agent。** 这是整个协议的基础。同一个库存检查能力，可以由 WMS、AI Agent、仓库员工提供；系统按任务需要选择，而不是按「哪个 Agent 在线」分配。

## 2. 八个协议对象

| # | 对象 | 回答 |
|---|---|---|
| 1 | **Provider Identity** | 执行主体是谁，属于哪个企业，什么身份 |
| 2 | **Capability Manifest** | 它能提供什么能力，输入输出是什么 |
| 3 | **Execution Request** | 要完成什么任务，目标与约束是什么 |
| 4 | **Execution Grant** | 谁授权，允许做什么，边界在哪 |
| 5 | **Execution Session** | 执行过程、状态、进度、交互上下文 |
| 6 | **Execution Result** | 结果、输出、状态、证据 |
| 7 | **Execution Event** | 执行过程中发生了什么 |
| 8 | **Accountability Record** | 谁请求、谁执行、谁授权、谁负责 |

这八个对象必须有稳定语义与版本。企业可以扩展业务字段，不能改变协议基础含义。

## 3. Capability Manifest

Provider 不能只注册一个名字和 API 地址，必须声明能力契约。

```json
{
  "manifest_id": "manifest_inventory_check_001",
  "provider_id": "inventory_agent_001",
  "provider_type": "ai_agent",
  "capabilities": [{
    "capability_id": "inventory_analysis",
    "version": "1.0.0",
    "input_schema": {"product_id": "string", "warehouse_id": "string"},
    "output_schema": {"available_quantity": "number", "shortage_quantity": "number"},
    "execution": {"mode": ["autonomous", "collaborative"], "interaction": "asynchronous"},
    "constraints": {"max_execution_time": 60, "requires_authorization": true},
    "risk_level": "medium",
    "evidence_requirements": ["source_reference"]
  }]
}
```

一项能力至少要有：Capability ID、版本、输入 schema、输出 schema、前置条件、约束、质量指标、执行语义、风险等级、证据要求。

### 3.1 能力不能只用一个名字标识

`inventory_check` 可能包含：查账面库存、实物盘点、质量状态检查、可承诺库存计算、未来库存预测、差异识别。它们不是同一种能力。

### 3.2 声明能力 ≠ 认证能力

Manifest 是自我声明，不是能力认证。EOI 还要维护**实际能力评价**：准确率、成功率、延迟、可用率、成本、容量、合规、证据质量。安全信任由 Security 单独评价，不混入能力评分。

两个 Provider 都声明「库存分析」：Agent A 快但需人工复核；WMS B 权威但不预测；员工 C 能实物盘点但慢。**可以组合，不必二选一。**

## 4. Execution Request

Operational Runtime 不应向 Agent 发一段自然语言，也不应向员工发一条普通消息，而应创建标准请求。

```json
{
  "execution_id": "exec_001",
  "tenant_id": "enterprise_001",
  "activity_id": "inventory_replenishment_001",
  "task_id": "task_inventory_check_001",
  "capability_requirement": {"capability_id": "inventory_check", "version_constraint": "^1.0.0"},
  "objective": {"description": "Determine available inventory", "success_criteria": ["quantity_verified"]},
  "input": {"product_id": "product_001", "warehouse_id": "warehouse_001"},
  "constraints": {"deadline": "2026-11-25T12:00:00Z", "max_cost": 10, "risk_level": "medium"},
  "execution_preference": {"mode": "collaborative", "provider_selection": "runtime_optimized"},
  "governance_context": {"policy_id": "inventory_policy_001", "accountability_owner": "person_001"}
}
```

必须区分四个东西：

| 概念 | 回答 |
|---|---|
| **Objective** | 为什么执行 |
| **Task** | 要完成什么工作 |
| **Capability Requirement** | 需要什么能力 |
| **Execution Request** | 本次执行的具体请求 |

**Request 不是授权凭证。** 「把库存调拨到另一个仓库」是一个合法任务，但是否允许执行，要看谁提出、哪家企业的库存、有无调拨权限、数量是否超额、两仓是否允许互调、是否需负责人批准。

## 5. Execution Grant

EEP 中最重要的安全机制。它不是角色权限，而是对**一次具体执行**的约束。

```json
{
  "grant_id": "grant_001",
  "execution_id": "exec_001",
  "issuer": {"type": "person", "id": "person_001"},
  "authorized_actor": {"type": "ai_agent", "id": "inventory_agent_001"},
  "permissions": ["inventory.read", "inventory.analyze"],
  "scope": {"warehouse_ids": ["warehouse_001"], "product_categories": ["category_001"]},
  "limits": {"max_quantity": 100, "max_cost": 0},
  "validity": {"not_before": "2026-11-25T09:00:00Z", "expires_at": "2026-11-25T12:00:00Z"},
  "risk_class": "R2",
  "approval": {"required": false},
  "delegation_allowed": false,
  "delegation_depth": 0,
  "max_delegation_depth": 3,
  "decision_id": "decision_001",
  "revocation_epoch": 7,
  "policy_version": "policy_12"
}
```

含义：Agent 可以读取和分析指定仓库、指定品类库存，**不能调拨、采购、改库存**。

### 5.1 五个原则

1. **最小授权**：只给完成当前任务所需。
2. **范围约束**：绑定企业、对象、地点、金额、数量。
3. **时间约束**：任务完成或过期即失效。
4. **执行时重新验证**：Grant 不能替代实时检查；权限撤销、风险变化、条件变化时必须能阻止执行。
5. **命令与模型绑定**：Grant 只对应一个命令，并记录签发时解析出的 active 模型版本；其他命令或模型版本不能消费该 Grant。

高风险交易还需要审批要求与执行额度。

安全侧还要求 Grant 记录 `command`、`model_version`、`risk_class`（R0–R4）、`approval`、`delegation_allowed`、`delegation_depth` / `max_delegation_depth`、`decision_id` 与 `revocation_epoch`。风险级别由 Risk Engine 计算，申请者不能自报；五级划分、职责分离与撤销语义见 13 §6。`risk_level` 是模型/请求的基线，`risk_class` 是本次执行的实际分级，二者不能互相替代。

Grant 实例由 EEP 的 Grant Manager 保存与执行；是否签发、风险分级与撤销由 Security Control Plane 的 Authorization / Risk 服务决定。签发、复验、审批、撤销与委托深度的算法见 14 §4、§6。

### 5.2 授权、执行、责任三者分离

| 概念 | 回答 |
|---|---|
| **Authorization** | 谁允许执行 |
| **Execution** | 谁实际执行 |
| **Accountability** | 谁对经营结果负责 |

销售经理授权 Agent 确认额度内订单：经理是 Authorizer，Agent 是 Actor，销售负责人是 Owner，企业是最终法律责任主体。系统必须保留这组关系，不能只记「AI 完成了订单确认」。

## 6. Execution Session

一个任务可能几毫秒，也可能几天：

| 执行者 | 典型耗时 |
|---|---|
| 软件查库存 | 几十毫秒 |
| AI 分析库存 | 几秒 |
| 员工实物盘点 | 几十分钟 |
| 供应商确认交期 | 几小时 |
| 外部物流交付 | 几天 |

所以不能只用同步请求/响应，统一采用 Session。

### 6.1 统一状态机

`Requested → Authorized → Running → Waiting | Suspended → Succeeded / Failed / Cancelled / Rejected`

- `Requested` 只是请求，尚无有效 Grant；`Authorized` 表示授权已绑定到具体命令与模型版本。
- `Waiting` 不是 `Failed`：已交给员工，员工还没做完。
- `Suspended` 不是取消：供应商系统暂时不可用。
- `Cancelled` 不意味着已产生的副作用自动消失。
- `Failed` 不意味着可以无限重试，要看幂等性与副作用。
- `Succeeded` 只表示技术调用与声明任务完成，**不表示业务结果达成**；业务结果由独立验证人通过 `execution.verify` 记录为 `met` / `not_met`，在此之前 `verification_status` 保持 `unverified`。

不同 Provider 可以有内部状态，但必须映射到统一语义。

### 6.2 不同主体，不同交互

| Provider | 交互 | 机制 |
|---|---|---|
| Human | 任务工作台 | 接收、处理、提交证据 |
| AI Agent | Agent Session | 结构化任务、申请工具、提交结果 |
| Business Software | API / RPC | 命令、查询、回调 |
| External Service | Connector | API、Webhook、轮询 |
| Device | Device Session | 本地命令、设备状态、传感结果 |

交互不同，但状态、授权、结果、事件契约必须相同。

### 6.3 人不是 API

员工收到盘点任务，需要能接受、转交、拒绝、扫描条码、确认数量、提交证据。人有判断权、拒绝权、转交权和责任身份。**EEP 必须支持认领、协作与升级，不能把人当成一个同步函数。**

## 7. Execution Result

不能因为 Provider 返回 `success: true` 就认定任务完成。必须分三层：

| 层 | 回答 |
|---|---|
| **Execution Status** | 任务是否执行完 |
| **Business Result** | 产生了什么业务结果 |
| **Evidence** | 凭什么相信这个结果 |

```json
{
  "result_id": "result_001",
  "execution_id": "exec_001",
  "status": "succeeded",
  "business_result": {"available_quantity": 100, "shortage_quantity": 20},
  "evidence": [
    {"evidence_type": "system_record", "source": "wms_connector_001", "reference": "snapshot_001"},
    {"evidence_type": "physical_scan", "source": "barcode_scanner_001", "reference": "scan_batch_001"}
  ],
  "quality": {"verification_status": "partially_verified", "confidence": 0.98}
}
```

`confidence` 只是质量信息，不能代替业务验证。AI 预测的 98%、WMS 的账面数、员工的实盘数，是三种不同事实，不能混成一个数字。

### 7.1 结果提交 ≠ 业务生效

员工盘点提交 80，系统还要：检查证据、比较账面、判断差异阈值、按授权决定是否自动调整、超额交负责人确认、通过正式库存调整命令改库存。

> **Execution Result 是执行结果，Business Transaction 才是业务事实。**

## 8. Execution Event

至少定义：

`ExecutionCreated / ExecutionAuthorized / ExecutionAssigned / ExecutionAccepted / ExecutionStarted / ExecutionProgressUpdated / ExecutionWaiting / ExecutionSuspended / ExecutionResultSubmitted / ExecutionVerified / ExecutionGrantRevoked / ExecutionReplayDetected / ExecutionFailed / ExecutionCancelled`

每个事件必须带：Event ID、Execution ID、Provider ID、Tenant ID、Timestamp、Type、Sequence、Correlation ID、Model Package Version。

这样才能回答：谁执行、为什么选它、谁授权、到哪一步、出了什么异常、结果是否验证、业务交易是否真正完成。

外部回调还要处理重复、延迟、乱序。

## 9. Accountability Record

执行可以外包，责任不能外包。每次执行必须生成一条不可改写的责任记录。

```json
{
  "record_id": "acc_001",
  "execution_id": "exec_001",
  "tenant_id": "enterprise_001",
  "requester": {"type": "person", "id": "person_sales_manager"},
  "actor": {"type": "ai_agent", "id": "inventory_agent_001"},
  "authorizer": {"type": "person", "id": "person_sales_manager"},
  "owner": {"type": "person", "id": "person_sales_director"},
  "on_behalf_of": {"type": "organization", "id": "org_sales"},
  "capability_id": "inventory_check",
  "business_object": {"type": "Inventory", "id": "inv_001"},
  "policy_version": "policy_12",
  "risk_level": "medium",
  "risk_class": "R2",
  "evidence_refs": ["result_001"]
}
```

四条规则：

1. **四个角色不可为空**：Requester、Actor、Authorizer、Owner 必须能定位到具体主体。
2. **Owner 必须是自然人。** Actor 可以是 Agent、软件、设备，Owner 不可以。
3. **委托要留链。** Agent 再委托另一个 Agent，记录 `delegation_chain`，且不得超出原 Grant；字段、深度限制与级联撤销见 13 §6.4。
4. **责任不随执行转移。** 执行失败、结果争议、审计追责，都以这条记录为起点，而不是以聊天记录为证据。

### 9.1 争议处理

1. **冻结**同一 Execution 的后续动作，避免影响扩大。
2. **调取**记录、Grant、Result、Evidence 与事件序列。
3. **复核**由 Owner 与治理角色共同进行；涉及高风险授权链时，Compiler 的 Policy 检查结果一并纳入。
4. **回写**结论：规则缺口 → 模型变更；能力问题 → 能力评分；人为违规 → 审计处置。

不以聊天记录定责，也不以「AI 自己决定的」作为免责理由。

## 10. Adapter Layer

不能要求所有外部系统都支持 EEP。现有 ERP 只有 REST，打印机只认 ZPL，扫码枪是 USB HID，供应商只给 Webhook。

```
Capability Runtime
   ↓
EEP Adapter Interface（统一输入/输出/授权/状态/事件）
   ├── Human Adapter
   ├── Agent Adapter
   ├── Software Adapter（REST / SOAP / gRPC）
   ├── External Service Adapter（Webhook / 第三方 API）
   ├── Device Adapter（USB / Serial / Bluetooth）
   └── Protocol Adapter（MQTT / OPC UA）
```

### 10.1 不重新发明通信协议

| 层次 | 标准 |
|---|---|
| API | HTTP、REST、gRPC |
| 实时 | WebSocket |
| 消息 | MQTT、AMQP（按需） |
| 设备 | USB、Serial、Bluetooth |
| 工业 | OPC UA、Modbus |
| 定义 | OpenAPI、JSON Schema |
| 身份 | OAuth 2.0、OIDC |
| 服务间 | mTLS |
| 事件 | EOI 标准事件契约 |

### 10.2 设备执行有物理副作用

打印机、门锁、机器启动，不能只用软件任务权限。必须单独定义风险等级、物理安全条件、急停机制、人工确认。**永远区分「指令已发送」「设备已接收」「设备报告完成」「业务结果已验证」。**

### 10.3 外部系统不因接入而失去权威

已有 WMS 时，必须明确：WMS 是不是库存权威系统？EOI 只是组织者？谁有权改库存？超时后如何查真实状态？核心数据必须有唯一 System of Record。

## 11. 幂等与追踪标识

所有可能产生副作用的请求必须支持 `Idempotency-Key`。

| 标识 | 用途 |
|---|---|
| **Execution ID** | 一次执行 |
| **Command ID** | 一次业务命令 |
| **Correlation ID** | 同一经营活动 |
| **Causation ID** | 某事件由谁引起 |
| **Aggregate Version** | 对象并发控制 |

语义必须统一，不能每个 Runtime 各自生成一套无法关联的 ID。

## 12. 安全边界

本节只列 EEP 必须执行的协议安全机制。身份、访问控制、风险分级、数据边界、Agent 沙箱、安全审计与韧性的完整架构以 13 为准；此处不重复定义。

| 机制 | 要求 |
|---|---|
| Provider Identity | 每个 Provider 独立身份，不能只靠名称 |
| Tenant Isolation | 企业间数据与授权严格隔离 |
| Mutual Authentication | 服务与边缘节点双向认证 |
| Scoped Authorization | 授权绑定对象、操作、资源 |
| Risk Classification | 每次执行按 R0–R4 分级；Grant 只在风险策略允许时生效 |
| Delegation Chain | 子 Agent 权限必须是父级子集，可级联撤销 |
| Credential Isolation | API Key 与设备凭证集中保管，**不能进 Agent Prompt** |
| Execution Audit | 请求、授权、执行、结果、责任全链记录 |
| Revocation | 可撤销身份、授权、执行权限 |
| Sandboxing | 不可信 Agent、插件、外部代码隔离运行 |

## 13. 接口与交付基线

核心六组：

`POST /providers`、`POST /manifests`、`POST /executions`、`accept / reject`、`progress`、`results`

辅助：`GET /executions/{id}`、`cancel`、`suspend`、`resume`、`authorization-requests`、`delegations`、`events`。

不是每个 Provider 都要实现全部接口。打印机不需要委托，供应商不一定支持主动取消，员工可以拒绝但不能保证即时响应。**协议要规定「不支持时如何声明与回退」。**

实现工件：`execution/schema.sql`（7 张表）、`governance/schema.sql`（2 张表）、`execution/openapi.yaml`（16 个路径、29 个 schema，前缀暂定 `/execution/v1`）、`execution/conformance.json`（13 条契约用例）。DDL 已在临时 PostgreSQL 17 跑通；OpenAPI 已通过规范校验；`internal/execution` 已实现内存服务、16 个路径的 HTTP handler（JWT/静态 Bearer + RBAC，可绑定 tenant/actor）、PostgreSQL 单命令事务 repository 与 conformance runner（13/13 通过）。每条写命令在一个 PostgreSQL 事务内提交或回滚。

### 交付基线

| 模块 | 交付基线 |
|---|---|
| Provider Registry | 人、Agent、软件、设备 |
| Capability Manifest | 声明与版本 |
| Execution Request / Grant / Session / Result / Event | 完整链路 |
| Accountability Record | 请求、执行、授权、责任 |
| Adapter SDK | Go / Python / TypeScript |
| Human / Agent / REST / Device Adapter | 四类先打通 |

先跑通「库存盘点 + 采购补货」，再扩展行业连接器。

## 14. EEP 与 EOI 模块的关系

| 模块 | 与 EEP |
|---|---|
| Objective Engine | 提供任务目标 |
| Capability Engine | 选择 Provider |
| Orchestration Engine | 创建 Execution Request |
| Intelligence Engine | 提出任务方案 |
| Accountability Engine | 责任归属与责任记录 |
| Security Control Plane | Grant 签发、复验、撤销与风险分级 |
| Outcome Engine | 验证 Execution Result |
| Adaptation Engine | 根据执行反馈优化模型 |
| Model Runtime | 提供执行语义 |

**EEP 不是独立业务引擎，是横跨 Capability、Orchestration、Governance、Event、Runtime 的执行基础设施。** 它定义契约，各引擎按契约协作。

## 15. Agent 的位置

AI Agent 是 EEP 的一种 Provider，不是 EEP 的核心。它必须：注册能力、接收任务、获取授权、申请工具、报告进度、提交结果、提供证据、接受取消/暂停、留下审计。

Agent 不能自行决定权限。发现库存不足想直接下采购单，必须先看 Grant 是否包含创建采购申请、选择供应商、设定数量、提交审批。只有分析权限，就只能报告缺货并提建议。

### 15.1 工具调用也走 EEP

```
Agent → Capability Request → Execution Authorization
      → Tool / Capability Runtime → External System → Result → Agent
```

Agent 不需要知道所有系统接口，也不能绕过治理。

### 15.2 可以委托，不能转移责任

采购 Agent 需要市场调研，可以申请调用市场分析 Agent，但必须：原任务允许委托、新 Agent 能力匹配、委托不超出原 Grant、调用链可追踪、结果回到原 Session。**委托不是权限扩张的通道。**
