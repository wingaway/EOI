# 33 · PrivaGate 与外部 LLM 模拟接入计划

> 2026-11-29。前提：**不接真实使用者、不接真实企业数据、不调用真实外部 LLM**。PrivaGate 暂时以契约模拟器接入，外部 LLM 以本地假 Provider 接入；将来切换真实实现时，只替换适配器，不改业务层。
>
> 状态说明（2026-11-29）：本轮 M1–M3 完成 Agent 本地 Tool Gateway/Sandbox，但未接真实 LLM/外部 Tool Gateway；边界与验收见 [34-EOI-M1-M3离线验收报告.md](./34-EOI-M1-M3离线验收报告.md)。
>
> P0/P1 追加（2026-11-29）：P0/P1 未改变本计划的隐私网关与 LLM 模拟边界。P0 的真实数据接入仅限本地只读 PostgreSQL 门诊试点（`clinic_raw.visits` 20 条），不接真实患者数据、不调用外部 LLM；P1 只增加指标、日志、Trace、备份、HA 与凭据加密。整体验收见 [35-EOI-P0-P1试点与运营验收报告.md](./35-EOI-P0-P1试点与运营验收报告.md)。

## 1. 为什么单独立项

PrivaGate 不是普通 API 网关，而是位于“本地可信边界”和“外部模型边界”之间的隐私投影层：原始数据、token 映射和密钥留在本地，只有 `external_view` 可以跨边界；模型输出还要经过检查与本地还原。

因此它不能只作为一个 HTTP 客户端塞进 Agent。需要同时解决：

- 哪些字段属于 PII、哪些必须 `local_only`；
- 投影后的 utility 是否还够模型完成任务；
- 人工复核未通过时，外部模型调用必须被阻断；
- 模型输出可能泄露敏感值，必须先 inspect，再 restore；
- 审计必须能重放：谁投影、投了什么、哪个模型、用了哪个 policy、是否被阻断。

## 2. 目标与非目标

### 目标

- 建立 `PrivacyGateway` 接口与 PrivaGate 契约模拟器；
- 建立 `LLMProvider` 接口与本地假模型；
- 把“原始上下文 → 隐私投影 → 外部模型 → 输出检查 → 本地还原 → Agent 结果”串成一条可审计流程；
- 在 UI 中展示 `external_view`、privacy/utility report、review 状态、模型输出与还原结果；
- 全部使用合成数据，默认零外网调用。

### 非目标

- 不部署真实 PrivaGate 服务，不接真实 HMAC key / mapping log；
- 不调用 OpenAI、Claude、Gemini 或任何真实模型 API；
- 不接真实用户、租户、企业文档、业务库；
- 不做真实 DLP、NER 模型训练或差分隐私生产参数调优；
- 不把 PrivaGate 当成 EOI 的通用 API 网关；它只负责 AI/外部边界的数据保护。

## 3. 目标架构

```text
Agent Run / Tool Request
  -> EOI data access policy (purpose + field classification)
  -> PrivacyGateway.Project(raw payload)
       -> external_view + privacy_report + utility_report + audit_summary
       -> manual_review gate
  -> dispatch gate
       -> blocked: no model call
       -> approved: LLMProvider.Complete(external_view only)
  -> PrivacyGateway.InspectOutput(audit_id, output)
  -> PrivacyGateway.RestoreOutput(audit_id, output)   // 只在本进程/本地信任边界
  -> Agent Run result + audit evidence
```

原则：

- 外部模型永远拿不到 raw payload；
- 投影被 policy/task contract/review 阻断时，不调用模型；
- 输出检查和还原都绑定同一个 `audit_id` 与 `external_view_digest`；
- 业务层只依赖接口，不依赖 PrivaGate 的具体 JSON 字段。

## 4. 接口设计

### 4.1 PrivacyGateway

```go
type ProjectRequest struct {
    TaskProfile string
    ContentType string // json | text | csv_rows
    Payload     any
    Purpose     string
    TenantID    string
    RunID       string
}

type ProjectResult struct {
    ExternalView          any
    PrivacyReport         map[string]any
    UtilityReport         map[string]any
    AuditSummary          AuditSummary
    TaskContract          map[string]any
    ManualReview          *ReviewState
}

type PrivacyGateway interface {
    Project(ctx context.Context, req ProjectRequest) (*ProjectResult, error)
    InspectOutput(ctx context.Context, auditID, output string) (*InspectResult, error)
    RestoreOutput(ctx context.Context, auditID, output string) (*RestoreResult, error)
    ReviewStatus(ctx context.Context, auditID string) (*ReviewState, error)
    Approve(ctx context.Context, auditID, reviewer, reason string) (*ReviewState, error)
    Reject(ctx context.Context, auditID, reviewer, reason string) (*ReviewState, error)
}
```

模拟实现：

- `internal/privacy/mock`：进程内确定性投影，按字段分类替换为 `SYNTH_*` token；
- `internal/privacy/mockhttp`：本地 `httptest` 服务，严格按 PrivaGate 的 HTTP 形状返回，供客户端契约测试；
- 两种实现共享同一组 golden fixtures，保证行为一致。

未来真实实现：

- `internal/privacy/privagate`：HTTP 客户端，base URL 指向本地 PrivaGate；
- 只替换配置 `privacy.mode=privagate`，Agent/UI/审计不改。

### 4.2 LLMProvider

```go
type CompletionRequest struct {
    Model       string
    Messages    []Message
    Temperature float64
    MaxTokens   int
    Metadata    map[string]string // audit_id, task_profile, tenant, run
}

type LLMProvider interface {
    Complete(ctx context.Context, req CompletionRequest) (*CompletionResult, error)
}
```

模拟实现 `internal/llm/mock`：

- 不发起网络请求；
- 根据 `audit_id` 与 prompt 模板返回确定性文本；
- 响应中故意包含 `SYNTH_PERSON_*` token，用于验证 inspect/restore；
- 记录输入只含 `external_view`，测试断言没有 raw 字段；
- 支持故障注入：超时、空响应、泄露 token、超预算。

## 5. 隐私策略与任务契约

### 5.1 合成数据分类

| 字段 | 分类 | 投影动作 |
|---|---|---|
| `person_name` | `pii.person` | 替换为 `SYNTH_PERSON_001` |
| `phone` | `pii.contact` | 替换为 `SYNTH_PHONE_001` |
| `email` | `pii.contact` | 替换为 `SYNTH_EMAIL_001` |
| `national_id` | `pii.id` | 本地保留，默认 `local_only` |
| `bank_account` | `financial` | 本地保留或仅保留后四位 |
| `amount` | `financial` | 可保留，按任务需要泛化 |
| `case_summary` | `text` | 文本检测后替换人名/联系方式 |

所有 fixture 使用明确的 `SYNTH-*` 前缀与保留号段，禁止任何真实姓名、手机号、身份证号、地址、邮箱。

### 5.2 任务契约

新增任务 profile：`agent_external_reasoning`。

- 必需字段：`case_summary`、`amount`、`state`；
- `local_only`：`national_id`、`bank_account`；
- 允许的 adapter class：`external_model`；
- 投影后必须保留结构、计数和状态枚举；
- 若任务要求 `local_only` 字段，`dispatch_allowed=false`，直接阻断。

### 5.3 人工复核

- 默认 `review_mode=manual` 用于演示高风险任务；低风险任务可 `auto`。
- pending/rejected 状态下，`Dispatch` 必须拒绝。
- 审批绑定 `audit_id + external_view_digest`；digest 不一致时拒绝。
- 审批人、理由、时间写入 EOI 治理审计，不只留在 PrivaGate 本地日志。

## 6. 与 EOI 现有模块的接线

| EOI 模块 | 接线点 |
|---|---|
| Agent Runtime | Run 增加 `privacy_audit_id`、`model_provider`、`external_view_digest`；Step 记录投影/派发/检查/还原四个阶段 |
| 治理 | `privacy.dispatch` 作为新的 PEP；policy 决定 review_mode、允许的 task_profile、允许的模型 |
| 数据 | 复用字段分类与 purpose-bound access；`local_only` 字段不进入 `external_view` |
| 能力网络 | 外部模型 Provider 作为 `software` Provider；能力定义 `llm.reason`，本地假 Provider 注册为 `mock-llm` |
| 体验平台 | 新增“隐私与 AI”面板：投影预览、报告、复核、模型输出、还原、审计 |
| 审计 | 一条 run 串起 `project → review → dispatch → inspect → restore` 五个事件 |
| 可观测性 | 指标：投影次数、阻断次数、复核通过率、输出泄露拦截数、模型调用成本 |

## 7. UI 工作包

新增“隐私与 AI”tab：

- 选择合成场景，点击“投影”；
- 展示 raw 字段分类、`external_view`、privacy/utility report；
- 若 `manual_review` pending，显示“批准/拒绝”按钮；
- 批准后点击“模拟外部模型”，展示模型看到的 `external_view` 与返回文本；
- 点击“检查输出”“本地还原”，展示是否泄露、还原了多少 token；
- 展示 `audit_id`、`external_view_digest`、policy version、完整事件时间线；
- 页面固定标注：`SYNTHETIC DATA · NO EXTERNAL API`。

## 8. 测试与验收

### 8.1 契约测试

- PrivaGate mock HTTP 的请求/响应字段与真实 API 文档一致；
- `project` 返回 `external_view/privacy_report/utility_report/audit_summary`；
- `model-dispatch` 在 pending/rejected/blocked 时拒绝；
- `inspect-output` 能发现未授权 token；
- `restore-output` 只恢复授权 token；
- digest 不一致、audit_id 不存在、超时均映射为明确错误。

### 8.2 安全测试

- `external_view` 不含 raw `person_name/phone/email/national_id/bank_account`；
- mock LLM 收到的请求只含 `external_view`，不含 raw payload；
- 输出含未授权敏感值时，inspect 失败，不进入 restore；
- 未审批时 dispatch 0 次；
- 审批后 digest 被篡改时 dispatch 拒绝；
- 所有测试只使用 `httptest`/本地进程，断言没有非 loopback 请求。

### 8.3 功能测试

- 一条 Agent Run 完成五阶段：project → review → dispatch → inspect → restore；
- 失败路径：投影 utility 不足、review 拒绝、模型超时、输出泄露；
- 同一输入重放得到同一 external_view digest 与同一 mock 输出；
- 审计链可按 `audit_id` 重放。

### 8.4 退出标准

- 一条命令启动 mock PrivaGate + mock LLM + EOI，完成演示；
- UI 端到端 0 失败；
- 全部测试 0 外网请求；
- 文档明确“当前为模拟接入，真实 PrivaGate/LLM 通过 adapter 切换”。

## 9. 里程碑

| 里程碑 | 周期建议 | 内容 | 退出 |
|---|---|---|---|
| P0 契约冻结 | 2 天 | 接口、JSON fixture、错误码、审计字段 | mock 与真实 API 字段对齐 |
| P1 隐私模拟器 | 3–4 天 | `PrivacyGateway`、mock、mockhttp、golden tests | 投影/检查/还原/复核全通过 |
| P2 LLM 模拟器 | 3–4 天 | `LLMProvider`、mock、故障注入、Agent 流程 | 外部模型只见 external_view |
| P3 UI 与审计 | 3–4 天 | “隐私与 AI”tab、五阶段时间线、截图 | E2E 0 失败 |
| P4 切换准备 | 2 天 | `mode=mock/privagate`、`mode=mock/http-llm` 配置；真实 adapter 骨架 | 不改业务层即可切换 |

总计约 2–3 周。P1 与 P2 可并行，但 P3 必须等前两者接口稳定。

## 10. 将来真实接入的门槛

真实 PrivaGate 接入前必须满足：

- 服务只监听本地/内网，mTLS 或等价认证；
- HMAC key、mapping log、audit log 不进入代码仓库；
- policy 版本固定并可追溯；
- raw payload 不写外部日志；
- 投影失败/复核失败默认阻断；
- 与真实 LLM 之间只传 `external_view`。

真实外部 LLM 接入前必须满足：

- 只能经 PrivaGate 出口，禁止业务代码直连 provider；
- API key 放 KMS，不落配置文件；
- egress allowlist + 超时 + 预算 + 重试上限；
- 输出必须 inspect/restore 后才能进入业务状态；
- 真实数据启用前完成 DPIA/数据分类/用途审查。

本轮只准备接口、模拟器、测试与 UI，不执行以上真实接入。

## 11. 建议顺序

1. 先冻结 PrivaGate 契约与合成 fixture；
2. 做 mock 投影、复核、检查、还原；
3. 做 mock LLM 与 Agent 五阶段流程；
4. 做“隐私与 AI”UI 与审计时间线；
5. 最后留 `mode` 开关与真实 adapter 骨架，不接真实服务。

第一刀建议：**P0 + P1**。先把“哪些数据绝不能出本地边界”固化成测试，再谈模型调用。
