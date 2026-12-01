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

## 6. 验证

编译与验证：

```bash
go test ./internal/model -run SelfModel -count=1 -v
go run ./cmd/eoi-core verify -pack spec/self-model.json
```

`verify` 当前对自指模型返回零个 error、零个 warning：命令都有权限与能力，14 个命令都有事件契约，6 个实体都有投影，目标引用的度量都已声明。

零 warning 只说明当前静态检查通过，不证明事件流、规则覆盖或 EOM 已经闭合。自指模型的价值，是让「哪些已经闭合、哪些还没有」变成可运行的检查结果，而不是一句架构宣言。

## 7. 已知限制

1. **没有 EOM**：`eom` 为 `null`。自指模型目前只覆盖包、变更、执行、能力、证据与验证，不覆盖完整的企业本体映射。生成器也不会伪造一个不自洽的 EOM。
2. **事件覆盖是结构性的，不是生产级的**：14 个命令都有事件契约，但 `verify` 只检查契约字段是否存在，不检查真实事件流是否按契约产生。后者属于运行时验收。
3. **规则覆盖仍然有限**：事件、权限与工作空间已经声明，但变更审批、执行授权、证据保留等治理规则大多仍在治理层，尚未全部进入模型。
4. **自指不等于自举**：模型能描述自己的编译与验证，不代表它能自动生成自己的下一个版本。自举需要变更集、审批与迁移，属于演化闭包，不属于自指闭包。
5. **投影是只读的**：通用投影渲染器展示模型声明的字段、动作与分区，但不连接执行后端。动作按钮只显示权限与审批要求，不直接产生写入。

这些限制不应被隐藏。一个形式系统的诚实之处，不在于它声称自己闭合，而在于它能精确指出自己尚未闭合的位置。

## 8. 复现命令

```bash
go test ./internal/model -run SelfModel -count=1 -v
go test ./internal/semantics ./internal/generator ./internal/verify ./internal/projection -count=1
go run ./cmd/eoi-core verify -pack spec/self-model.json
go run ./cmd/eoi-core project -pack spec/self-model.json -role architect -out artifacts/self-projection.html
```

最后一条命令的产物是一个 HTML 文件；它不连接数据库，不伪造业务数据，只展示模型声明的字段、动作与分区。
