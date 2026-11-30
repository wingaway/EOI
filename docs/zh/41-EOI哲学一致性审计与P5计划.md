# EOI 哲学一致性审计与 P5 开发计划

> 日期：2026-11-30
> 依据：
>
> `00-EOI管理范式.md`
>
> （理论纲领，优先级最高）、
>
> `01-架构总纲.md`
>
> 、
>
> `06-企业经营模型-EOM.md`
>
> 、
>
> `07-运行时与设备平台.md`
>
> 、
>
> `30-EOI完整系统重规划.md`
>
> 、
>
> `37`
>
>  的 
>
> `3.5`
>
> 、
>
> `40-EOI-P3-P4收口报告.md`
>
> 。
> 代码：
>
> `E:\CodeHub\EOI-Core`
>
> 。
> 目的：先校准 “系统是否仍符合 EOI 的哲学”，再据此制定并执行 P5，不用功能数量掩盖方向偏差。

## 1. 从文档提炼的十条根本原理



| #   | 原理                                                          | 文档依据           | 对系统的硬约束                                                   |
| --- | ----------------------------------------------------------- | -------------- | --------------------------------------------------------- |
| R1  | 企业以能力为组织基础，不以岗位为唯一组织单元                                      | 00 § 三         | 核心原语是 Capability / Provider / Binding，不是部门或岗位             |
| R2  | 目标先于组织，任务由目标动态生成                                            | 00 §3.2、06 §3  | 不允许调用方预先写死 TaskSpec 才能运行                                  |
| R3  | 人与 AI 共同构成能力，但 AI 不能成为最终责任主体                                | 00 §3.3        | AI 只能提案；责任链末端必须是自然人                                       |
| R4  | 以授权代替层层审批                                                   | 00 §3.4        | 执行必须经 Grant；授权边界由策略与风险定义                                  |
| R5  | 以经营结果衡量价值，不以任务完成衡量                                          | 00 §3.5、06 §1  | Outcome 必须有 Metric/Target/Actual/Variance，GoalMet 不由任务数决定 |
| R6  | 核心足够抽象，行业只进领域包                                              | 01 §1、30 §4–§5 | 核心零行业词；新增行业不改核心                                           |
| R7  | 模型不可变，变更必须编译、批准、灰度、可回滚                                      | 01 §3          | 发布包不可原地修改；历史实例锁定版本                                        |
| R8  | 结构不决定行为，行为不决定目标；经营不直接写业务库                                   | 37 §1.6        | 命令、规则、目标、执行四层分离                                           |
| R9  | Task 是 “做什么”，Execution 是 “谁在什么授权下怎么做”，Session/Evidence 闭合责任 | 04、37 G05/G09  | Task 不得携带执行结果；每次执行有 Session 与证据                           |
| R10 | 设备动作不自动重试，离线不产生新授权                                          | 07 §6          | Device Registry + Local Agent + Grant 缓存 + 幂等同步           |

## 2. 审计结论：现有系统与哲学的偏差

### 2.1 需要修改（Modify）



| ID  | 偏差                                                 | 证据                                                                                                                 | 违反原理         | 修改方向                                                               | 优先级      |
| --- | -------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ | ------------ | ------------------------------------------------------------------ | -------- |
| M1  | Task 与 Execution 仍未真正分离                            | `internal/operating/operating.go` 的 Task 仍带 `Assignee/ProviderID/Outcome/Attempts`；`operating_execution` 表已建但无写入路径 | R9           | Task 只保留 “做什么 / 依赖 / 优先级”；执行身份、Grant、Session、证据进 Execution；补持久化与查询 | P5-B1    |
| M2  | 四类 Adapter 只在 registry，真实 `PG Execute` 不经过 Adapter | `internal/eep/session.go`、`internal/pg/service.go`                                                                 | R9           | 执行入口按 provider kind 路由 Adapter；Adapter 只执行，不授权；未注册即拒绝              | P5-B2    |
| M3  | unknown-result 依赖 API 手动上报                         | `internal/api/eep.go`、`service_eep.go`                                                                             | R9           | provider worker 在超时 / 不确定结果时自动入队；写操作不得自动重试                         | P5-B2    |
| M4  | Capability Contract 缺 evidence/cost/quality schema | `internal/capability/contract.go`                                                                                  | R1、05        | 扩展契约；Provider 注册时校验；Binding 记录选择理由与有效期                             | P5-B3    |
| M5  | 事件日志是进程内内存；角色 schema 未接 PG/UI                      | `internal/data/events.go`、`internal/experience/experience.go`                                                      | R6、R8        | 事件持久化 / CDC；角色 schema 进模型包与工作空间投影                                  | P5-B4    |
| M6  | 智能层只有确定性 Proposal/Run，缺企业理解、模型草稿、经营分析与引用           | `internal/intelligence/intelligence.go`                                                                            | R3、R5、01 §L2 | 新增 Understanding/ModelDraft/Analysis；每条结论有来源与置信度；草稿只编译不发布          | P5-A1–A3 |
| M7  | Agent Proposal 没有强制自然人责任主体                         | `intelligence.Proposal` 只有 Actor                                                                                   | R3           | 增加 `AccountableOwner`，必须是自然人；缺省拒绝                                  | P5-A4    |
| M8  | EOM 对未知引用前缀静默放行，可能掩盖拼写错误                           | `kernel/eom.go` 的 `validateEOMRef` default 分支                                                                      | R7           | 只允许显式 `objective:`/`activity:` 等运行层引用，其余拒绝                         | P5-A5    |
| M9  | P3-D SCIM / 计费规则只在库层                               | `internal/enterprise/scim.go`、`internal/billing/rules.go`                                                          | 生产运营         | 接 API/DB/OIDC；外部环境不到位时保持库层并标注                                      | P5-B5    |
| M10 | Grafana 未 live；告警 relay 仍是本地 receiver              | `deploy/observability`、P3-B 证据                                                                                     | 生产运营         | Grafana 常驻 / 导入；真实 on-call relay                                   | P3 残留    |

### 2.2 需要删除（Delete）



| ID | 删除对象                                                       | 原因                                     | 处理                         |
| -- | ---------------------------------------------------------- | -------------------------------------- | -------------------------- |
| D1 | 生产路径中的 `fixture.list`、`fixture.read`、`text.summarize` 演示工具 | 它们是测试夹具，不是企业能力；留在生产会模糊 Tool Gateway 边界 | 注册改为显式开发模式；默认只保留只读、可审计工具   |
| D2 | Task 上的执行字段（`Assignee/ProviderID/Outcome/Attempts`）        | 与 R9 冲突，造成 Task/Execution 语义混叠         | 迁移到 Execution；Task 只保留计划语义 |
| D3 | 行业页面 / 固定字段作为产品导航                                          | 与 “核心零行业页面” 冲突；只能作为演示 fixture          | 从产品导航删除，保留截图 / 回归夹具        |
| D4 | 对未知 EOM 引用前缀的静默放行                                          | 与 R7 的严格编译冲突                           | 改为白名单                      |
| D5 | 任务板重复项、过期 “下一批” 文案                                         | 造成执行状态误读                               | 已在 P4 收口清理；后续每批更新          |

### 2.3 需要补建（Add）



| ID  | 补建内容                                           | 完成判据                                                    | 批次    |
| --- | ---------------------------------------------- | ------------------------------------------------------- | ----- |
| A1  | Enterprise Understanding：来源、事实、九域覆盖、缺口、置信度     | 输入企业材料可产出带引用的理解结果；缺源事实拒绝                                | P5-A1 |
| A2  | Model Draft：理解→EOM + 结构骨架→八阶段编译，状态 `proposed`  | 草稿可编译；编译器失败则拒绝；永不自动发布                                   | P5-A2 |
| A3  | Business Analysis：目标 / 实际 / 护栏 / 任务 / 异常→发现与建议 | 每条发现带证据；不把任务完成当目标达成                                     | P5-A3 |
| A4  | LLM Gateway 与 Agent 评估集                        | OpenAI-compatible 适配器 + 假服务测试；评估覆盖注入、越权、预算、责任主体         | P5-A4 |
| A5  | 外部 Tool Gateway 白名单                            | 只允许显式域名；大小 / 超时 / 协议限制；审计每次调用                           | P5-A5 |
| A6  | 多组织树与模型继承                                      | 组织节点 CRUD；父子模型继承；跨组织数据不泄漏                               | P5-B1 |
| A7  | 跨租户能力网络                                        | 只有显式共享的 Offer 可被发现；未共享不可见                               | P5-B3 |
| A8  | Device Registry + Local Agent 离线 Grant         | 设备注册 / 心跳 / 信任；离线五项检查；outbox 幂等同步 ack/conflict/rejected | P5-B2 |
| A9  | 制造 / 零售差异领域包                                   | 两份新包零核心改动通过八阶段编译与 EOM 校验                                | P5-B4 |
| A10 | AI 提案责任主体                                      | `AccountableOwner` 必填且为自然人；Agent 不能自任责任人                | P5-A4 |

## 3. P5 批次与验收

### P5-A：Enterprise Intelligence（先做）



| 工作包               | 交付                                                                                 | 验收                                 |
| ----------------- | ---------------------------------------------------------------------------------- | ---------------------------------- |
| A1 Understanding  | `internal/intelligence/enterprise.go`：Source/Fact/Gap/Understanding；九域覆盖与引用校验      | 有来源的事实才能进入；九域缺口可报告；重复事实去重          |
| A2 Model Draft    | `DraftModel` 生成九域 EOM + 最小结构骨架；调用 `model.CompileDetailed`                          | 八阶段全通过；`status=proposed`；无发布 API   |
| A3 Analysis       | `AnalyzeBusiness`：Metric/Target/Actual/Variance/Guardrail/Blocked/Unknown→Findings | 发现带 evidence；建议可解释；不把任务数当目标        |
| A4 LLM/Evaluation | `llm.go` OpenAI-compatible 适配器；`evaluation.go` 评估集                                 | 假 LLM 服务可测；注入 / 越权 / 预算 / 责任主体全部拒绝 |
| A5 Tool Gateway   | `toolgateway` 外部 HTTP 白名单工具                                                        | 非白名单域名拒绝；超时 / 大小限制；无凭证泄漏           |

### P5-B：组织、能力网络、设备与跨行业



| 工作包           | 交付                                                   | 验收                                                           |
| ------------- | ---------------------------------------------------- | ------------------------------------------------------------ |
| B1 组织树        | `internal/organization`：Node/Tree/ResolveModel/Scope | 父子继承；循环拒绝；跨组织数据不通过组织 API 泄漏                                  |
| B2 设备 Runtime | `internal/device`：Registry + LocalAgent + outbox     | 设备类 Grant 必须 device\_ref+operator\_ref；离线窗口 / 额度 / 信任检查；同步幂等 |
| B3 能力网络       | `internal/capability/network.go`                     | 显式共享才可见；未共享 Offer 不出现                                        |
| B4 跨行业矩阵      | `domainpacks/manufacturing.json`、`retail.json`       | 两包零核心改动，八阶段 / EOM 通过                                         |
| B5 运营集成       | API / 脚本 / 证据                                        | `verify_p5.ps1` 覆盖 A/B 主链路；文档回写                              |

## 4. 执行顺序



1. 先做 P5-A1–A3（理解、草稿、分析）与责任主体校验；这是 “智能层是否成立” 的核心。

2. 再做 P5-A4–A5（LLM 适配器、评估集、外部 Tool Gateway 白名单）。

3. 再做 P5-B1–B3（组织树、设备 Runtime、能力网络）。

4. 补 B4 两份领域包并跑全量 `go test ./...`。

5. 新增 `scripts/verify_p5.ps1`，跑 live API；写 `42-EOI-P5收口报告.md`。

6. 回写 `37`、`38`、`README`、`31`，逐项标注已完成 / 部分完成。

## 5. 本批不做（明确边界）



* 不接真实外部 LLM 供应商的密钥；只提供 OpenAI-compatible 适配器与假服务测试。

* 不实现 Rust Device Runtime 二进制；先落地 Go 侧 Registry/Local Agent 协议与离线语义，现场驱动后续接。

* 不做跨区域多活、HSM/PKCS#11、企业 IdP 直连；这些依赖外部环境与采购。

* 不自动发布 AI 草稿；发布仍必须人工批准 + 编译器验证。

* 不把 EventLog 改成完整 CDC 管道；P5 先补持久化边界与回放契约。

## 6. 完成定义

P5-A 完成：理解 / 草稿 / 分析三条链路可运行、可测试，AI 仅提案、责任主体强制、评估集通过。

P5-B 完成（核心）：组织树、设备离线语义、能力共享、两份新领域包通过；生产驱动 / 多可用区仍标注外部边界。

不以 “页面增加” 或 “接口存在” 作为完成标准；以可重复门禁与证据 JSON 为准。

## 7. 执行状态（2026-11-30）

P5 计划范围已完成并 live 验收：`scripts/verify_p5.ps1` 返回 `ok=true`，9 步 / 42 检查，证据 `artifacts/p5_verification.json`、`artifacts/p5-verify-full.log`。交付细节见 `42-EOI-P5收口报告.md`。



| 项目                                 | 状态        | 说明                                                                  |
| ---------------------------------- | --------- | ------------------------------------------------------------------- |
| A1–A3 Understanding/Draft/Analysis | ✅ 已完成     | `internal/intelligence/enterprise.go`、`analysis.go`；九域缺口、八阶段草稿、证据发现 |
| A4 LLM/Evaluation                  | ✅ 已完成     | `llm.go` OpenAI-compatible + 假服务；6 项行为评估全部通过                        |
| A5 外部 Tool Gateway                 | ✅ 已完成（核心） | 显式域名白名单、超时 / 大小 / 重定向限制；生产 fixture 已移除                              |
| A6 组织树 / 模型继承                      | ✅ 已完成（核心） | 父子继承、循环拒绝、租户隔离、能力 scope                                             |
| A7 跨租户能力网络                         | ✅ 已完成（核心） | 只有显式共享可见；撤销即不可见                                                     |
| A8 Device Registry/Local Agent     | ✅ 已完成（核心） | 注册 / 信任 / 心跳、离线五项检查、ack/unknown/rejected、幂等同步                       |
| A9 制造 / 零售领域包                      | ✅ 已完成     | 六包零核心改动通过八阶段 / EOM                                                  |
| A10 AI 责任主体                        | ✅ 已完成     | Draft 与 Agent Proposal 均强制自然人 `AccountableOwner`                    |
| M6/M7/M8                           | ✅ 已修改     | 智能层、责任主体、EOM 白名单                                                    |
| D1/D4                              | ✅ 已删除     | 生产 fixture 工具、未知 EOM 前缀静默放行                                         |
| M1/M2/M3/M4/M5/M9/M10              | ✅ P6 已闭合   | 代码与 live 证据见 `43-EOI-P6收口报告.md`；`scripts/verify_p6.ps1` 8 步 / 36 检查 `ok=true` |
| D2 Task 执行字段                       | ✅ 已删除     | Task 仅保留计划字段，执行事实全部归 `operating_execution` / `provider_job`；PATCH 拒绝执行字段 |
| D3 行业页面导航                          | ✅ 边界保持    | 核心无行业页面，行业只在领域包 / 夹具                                                |

**边界（P7 更新）**：P7 已把组织树、设备 Registry、能力网络（offer/share）持久化到 PostgreSQL，并通过跨重启、双实例一致性、租户 RLS 验收（`scripts/verify_p7.ps1` 6 步 / 19 检查 `ok=true`，见 `44-EOI-P7收口报告.md`）。P8 已让执行请求可按 `org_node_id` 选择节点模型（节点无模型回退租户 active），但组织级策略/配额/身份仍未生效；设备无 capabilities/密钥挑战验签/Rust Runtime/物理驱动，离线 Grant、LocalAgent outbox、ServerSync 幂等表仍在内存；能力网络无 SLO/组合器，执行侧已按 Binding 选中单一 provider，但未做多 provider/绑定失效演练。理解/草稿仍为内存 map。真实 LLM 密钥、跨区域多活、HSM、企业 IdP 直连不在本批。M1/M2/M3/M4/M5/M9/D2 已由 P6 闭合；M10 本地 Grafana 与 relay 已 live，但外部 on-call URL / secret 与生产 IdP 凭据仍未提供。P8 的语义闭环见下。

**边界（P8 更新）**：`scripts/verify_p8.ps1` 返回 `ok=true`（6 步 / 24 检查），证据 `artifacts/p8_verification.json`，详见 `46-EOI-P8五步收口报告.md`。P8 关闭的是“模型语义进入运行时、编译器真验证/签名、Grant 真授权、Session 全生命周期、目标→能力→结果”的主链；不是完整 EOI。

| 项 | P8 后状态 | 证据 | 剩余 |
|---|---|---|---|
| 模型语义 | ◐ 闭环 v1 | `internal/erl`、`kernel/rules.go`、`PG Execute` 规则/事件契约消费；live 负金额 422 | 表达式子集、事件证据校验深度、规则组合/优先级治理 |
| 编译器 | ◐ 核心完成 | 真类型/语义/依赖/策略/结构测试、`CompileDetailedSigned`、存储验签 | 业务场景/迁移测试、双重编译、强制签名策略 |
| Grant | ◐ 核心完成 | issuer/scope/limits/risk/approval/signature；高风险 403；篡改拒绝 | 多级审批、转授/委托链、legacy 无签名旁路、累计限额 |
| Session | ◐ 核心完成 | 状态机、四角色、失败补记、transition；live succeeded/rejected/409 | 异步等待 live、补偿、独立审计链路 |
| 目标/结果 | ◐ 闭环 v1 | `DeriveCapabilityNeeds`、`operating_fact`、recompute、proposal；live 1 能力/2 任务/92/2 | 事实自动归集、proposal apply/审批、能力 SLO |
| 组织运行时 | ◐ 部分完成 | `Request.OrgNodeID` 选择节点模型 | 组织策略/配额/身份 |

P8 的关键判断：**语义进入主链路，比新增页面重要；闭环 v1 不等于完整 EOI。** 下一批应补组织级治理、异步 Session、事实自动归集、设备物理执行与能力网络智能。

**边界（P9 更新）**：`scripts/verify_p9.ps1` 返回 `ok=true`（10 步 / 79 检查，run `p9v-190707`），证据 `artifacts/p9_verification.json`，详见 `47-EOI-P9闭环报告.md`。P9 已把 `46` 第 4 节的代码可闭合项接入主链路：ERL 函数/时间、发布单次编译、严格签名先验签；Grant 多审批/委托链/累计限额/legacy 默认拒绝；异步 Session 租约/重试/失败审计/本地 spool；metric binding 自动事实；模型变更 decide/apply/rollback；Provider SLO/健康回退；组织策略/配额；设备 capabilities/challenge 与离线 PG；理解/草稿写穿 PG。

P9 之后仍需保留的边界：Rust Device Runtime 与物理驱动、设备侧密钥挑战验签、HSM/生产 KMS、真实企业 IdP/SCIM、外部 on-call/支付凭据、多能力组合器。这些不是 79 项检查覆盖的内容，不能把 P9 当作完整 EOI 或生产就绪声明。
