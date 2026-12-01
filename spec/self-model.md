# EOI 自指模型

> `spec/self-model.json` 是一个合法的 EOI 模型包。它描述的不是某个行业，而是
> EOI 自己：模型包如何被编译、变更如何被治理、执行如何被授权、证据如何被归档、
> 验证如何被运行。

## 1. 为什么需要自指模型

一个理论如果只能描述别人，不能描述自己，它就没有完成闭包。

自指模型回答三个问题：

1. **可表示性**：EOI 的核心对象能否用 EOI 自己的原语表示？
2. **可执行性**：这个表示能否被同一个编译器编译、同一个验证器检查？
3. **可投影性**：这个表示能否被投影为架构师与操作员真正可用的界面？

如果任一答案是否定的，问题不在「行业包不够多」，而在理论本身。

## 2. 模型结构

包 ID 为 `eoi.self`，版本 `1.0.0`。它包含六类核心实体：

| 实体 | 含义 | 状态 |
|---|---|---|
| `ModelPackage` | 一个可编译、可发布的模型包 | draft → compiled → published → retired |
| `ModelChange` | 一次受治理的模型变更 | proposed → validated → applied → rolled_back |
| `Execution` | 一次命令执行 | requested → authorized → completed / failed |
| `Capability` | 一个能力声明与绑定 | declared → bound → retired |
| `EvidenceRecord` | 一条可归档证据 | recorded → archived |
| `VerificationRun` | 一次不变量验证 | running → passed / failed |

这些实体不是装饰。它们对应 EOI 的五个闭包：

- `ModelPackage` + `ModelChange`：演化闭包；
- `Execution` + `Capability`：治理闭包与执行语义；
- `EvidenceRecord`：治理闭包的可追溯性；
- `VerificationRun`：语义闭包与自指闭包。

## 3. 命令与权限

自指模型声明了 14 个命令，每个都有独立的权限与能力：

| 命令 | 实体 | 权限 | 能力 |
|---|---|---|---|
| `CompilePackage` | ModelPackage | `eoi.model.compile` | `eoi.compile` |
| `PublishPackage` | ModelPackage | `eoi.model.publish` | `eoi.publish` |
| `RetirePackage` | ModelPackage | `eoi.model.retire` | `eoi.publish` |
| `ValidateChange` | ModelChange | `eoi.change.validate` | `eoi.evolve` |
| `ApplyChange` | ModelChange | `eoi.change.apply` | `eoi.evolve` |
| `RollbackChange` | ModelChange | `eoi.change.rollback` | `eoi.evolve` |
| `AuthorizeExecution` | Execution | `eoi.execution.authorize` | `eoi.execute` |
| `CompleteExecution` | Execution | `eoi.execution.complete` | `eoi.execute` |
| `FailExecution` | Execution | `eoi.execution.fail` | `eoi.execute` |
| `BindCapability` | Capability | `eoi.capability.bind` | `eoi.compile` |
| `RetireCapability` | Capability | `eoi.capability.retire` | `eoi.compile` |
| `ArchiveEvidence` | EvidenceRecord | `eoi.evidence.archive` | `eoi.audit` |
| `PassVerification` | VerificationRun | `eoi.verify.pass` | `eoi.verify` |
| `FailVerification` | VerificationRun | `eoi.verify.fail` | `eoi.verify` |

高风险命令显式标记 `requires_approval`：发布、应用变更、回滚、授权执行。这不是 UI 提示，而是模型的一部分。

## 4. 规则

自指模型只放一条规则：

```json
{
  "id": "publish_requires_digest",
  "kind": "guard",
  "entity": "ModelPackage",
  "command": "PublishPackage",
  "expression": "self.digest != ''",
  "effect": "require"
}
```

它表达的是：**没有摘要的模型不能被发布**。摘要不是文件元数据，而是模型的语义身份；没有身份就没有可追责的发布。

这条规则刻意保持简单。自指模型的目的不是把所有治理逻辑塞进一条 ERL，而是证明「治理规则可以进入模型并被运行时执行」这一结构成立。

## 5. 工作空间与投影

自指模型声明六个工作空间：

| 工作空间 | 角色 | 实体 | 用途 |
|---|---|---|---|
| `self_model_workspace` | architect | ModelPackage | 编译、发布、退役模型 |
| `self_execution_workspace` | operator | Execution | 授权、完成、失败执行 |
| `self_evolution_workspace` | architect | ModelChange | 验证、应用、回滚变更 |
| `self_capability_workspace` | architect | Capability | 绑定、退役能力 |
| `self_evidence_workspace` | operator | EvidenceRecord | 归档证据 |
| `self_verification_workspace` | architect | VerificationRun | 记录验证通过/失败 |

每个工作空间都有显式分区：

- `list`：记录列表；
- `detail`：单条记录；
- `form`：可编辑字段；
- `timeline`：事件时间线；
- `actions`：命令动作。

投影器 `internal/projection` 只读取这些声明，不写死任何行业字段。因此：

```bash
go run ./cmd/eoi-core project \
  -pack spec/self-model.json \
  -role architect \
  -out artifacts/self-projection.html
```

会生成一个自包含的、角色限定的操作台。它不是 EOI 的「管理后台」，而是**自指模型的一个像**。

## 6. 验证与证明

编译、静态验证与可执行证明：

```bash
go test ./internal/model -run SelfModel -count=1 -v
go run ./cmd/eoi-core verify -pack spec/self-model.json
go run ./cmd/eoi-core verify -pack spec/self-model.json \
  -script spec/self-model.script.json -strict -witness artifacts/self-proof.json
go run ./cmd/eoi-core evolve -pack spec/self-model.json \
  -changeset spec/self-model.change.json -script spec/self-model.script.json -strict \
  -out artifacts/self-model.change.proof.json
```

`verify` 对自指模型返回零个 error、零个 warning：命令都有权限与能力，14 个命令都有事件契约，6 个实体都有投影，目标引用的度量都已声明。

`spec/self-model.change.json` 是一次真正的自指变更：它给 `ModelPackage` 增加可选字段 `proof_digest`，把版本推到 1.1.0。`evolve` 必须先编译、通过 `spec/self-model.script.json` 的严格证明、通过演化兼容性检查，并把证明摘要绑定到编译摘要，才允许产出发布候选。`internal/verify` 的 bootstrap 测试随后用自指模型自己的投影执行器完成 `ValidateChange → ApplyChange（审批）→ RollbackChange（审批）` 与 `CompilePackage → PublishPackage（审批）→ RetirePackage`，证明发布与回滚都走同一套治理边界。

脚本 `spec/self-model.script.json` 创建一个 `ModelPackage`，依次执行 `CompilePackage` 与 `PublishPackage`，并断言终态为 `compiled` / `published`。证明器同时运行：

- `internal/semantics` 参考解释器；
- `internal/runtime` 内存生产运行时；
- 独立的 `internal/erlref` 规则求值器。

它输出逐步 witness（`create` / `execute` 的参考结果、runtime 结果、状态与是否一致），并检查 `I7.script-determinism` 与 `I8.trace-equivalence`。`-strict` 下 `unchecked` 也算失败，因此“没有跑过”不会被误报为“通过”。

参考解释器不做授权或审批判定；证明脚本证明生命周期、规则与事件契约，不证明 Grant 链或审批链。后者由投影执行器和 EEP 治理路径验收。

零 warning 只说明当前静态检查通过，不证明事件流、规则覆盖或 EOM 已经闭合。自指模型的价值，是让「哪些已经闭合、哪些还没有」变成可运行的检查结果，而不是一句架构宣言。

## 7. 已知限制

1. **没有 EOM**：`eom` 为 `null`。自指模型目前只覆盖包、变更、执行、能力、证据与验证，不覆盖完整的企业本体映射。生成器也不会伪造一个不自洽的 EOM。
2. **事件契约是执行路径的一部分，但不是生产事件总线验收**：三条执行路径都会拒绝缺失字段/证据；真实事件投递、重放与归档仍由 PG/审计层验收。
3. **规则覆盖仍然有限**：事件、权限与工作空间已经声明，但变更审批、执行授权、证据保留等治理规则大多仍在治理层，尚未全部进入模型。
4. **自举不是自动生成下一个版本**：`spec/self-model.change.json` 已经让自指模型用自己的变更集、证明、审批与回滚走完一次受治理演进；但它仍由人编写变更意图，不能自动发明下一个模型。自举闭合的是“变更如何被自己治理”，不是“变更如何被自己发明”。
5. **投影执行是绑定级的，不是浏览器内运行时**：HTML 携带与 CLI 相同的 `CommandBinding`，但浏览器不直接执行状态转移；受治理执行通过 `eoi-core project -execute` 进入确定性 runtime。

这些限制不应被隐藏。一个形式系统的诚实之处，不在于它声称自己闭合，而在于它能精确指出自己尚未闭合的位置。

## 8. 复现命令

```bash
go test ./internal/model -run SelfModel -count=1 -v
go test ./internal/erl ./internal/erlref ./internal/semantics ./internal/generator ./internal/verify ./internal/projection -count=1
go run ./cmd/eoi-core verify -pack spec/self-model.json -script spec/self-model.script.json -strict
go run ./cmd/eoi-core project -pack spec/self-model.json -role architect -out artifacts/self-projection.html
go run ./cmd/eoi-core project -pack spec/self-model.json -workspace self_model_workspace \
  -id self-proof -execute CompilePackage -attrs '{"name":"eoi","version":"1.0.0","digest":"sha256:proof"}' \
  -grant eoi.model.compile
```

最后两条命令的产物分别是只读投影 HTML 与一次受治理执行。它们不连接数据库，不伪造业务数据；投影展示模型声明的字段、动作与分区，执行则经过 Grant、规则和事件契约。高风险命令（例如 `PublishPackage`）还必须传 `-approval <id>`，否则执行器在状态改变前拒绝。
