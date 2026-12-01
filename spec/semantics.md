# EOI 语义规范

> 本文定义 EOI 可执行子集的操作语义。它是 `internal/semantics` 参考解释器与
> `internal/runtime` 生产运行时共同遵守的契约。规范优先于实现；实现之间不一致时，
> 以本文和差分测试暴露的反例为准。

## 1. 范围

本文覆盖：

- 模型包的语法域与摘要；
- 实体创建、命令执行、状态转移；
- 规则求值、授权上下文与拒绝；
- 事件与证据；
- 模型演化的兼容性；
- 模型到角色界面的投影。

本文不覆盖：

- 具体行业对象的业务含义；
- 外部连接器的传输协议；
- 数据库事务隔离级别；
- UI 视觉设计。

这些可以实现，但不得改变本文定义的可观察行为。

## 2. 语法域

一个模型包 \(P\) 是八元组：

\[
P = \langle \mathrm{id}, \mathrm{version}, E, C, R, V, G, W \rangle
\]

其中：

- \(E\)：实体集合；
- \(C\)：命令集合；
- \(R\)：规则集合；
- \(V\)：事件契约集合；
- \(G\)：目标与度量集合；
- \(W\)：工作空间与投影集合。

完整字段以 `internal/kernel.Package` 为准。关键对象如下。

### 2.1 实体

\[
e = \langle \mathrm{name}, A, S, s_0, \mathrm{constraints} \rangle
\]

- \(A\)：属性集合，每个属性有名称、类型、是否必需；
- \(S\)：状态集合；
- \(s_0 \in S\)：初始状态；
- \(\mathrm{constraints}\)：实体级规则表达式。

实体实例是二元组 \((s, \alpha)\)，其中 \(s \in S\)，\(\alpha\) 是属性到值的映射。实例的可观察状态是：

\[
\mathrm{obs}(s,\alpha) = \{s\} \cup \{ (k,\alpha(k)) \mid k \in A \}
\]

这就是公理 A1 中「模型可观察属性」的来源。

### 2.2 命令

\[
c = \langle \mathrm{name}, e, \mathrm{From}, \mathrm{to}, \pi, \kappa, \rho, a, \mathrm{pre} \rangle
\]

- \(e\)：所属实体；
- \(\mathrm{From} \subseteq S\)：允许的源状态集合；
- \(\mathrm{to} \in S\)：目标状态；
- \(\pi\)：权限标识；
- \(\kappa\)：能力标识；
- \(\rho\)：风险级别；
- \(a\)：是否需要审批；
- \(\mathrm{pre}\)：命令级前置条件表达式。

命令是**受保护的状态转移**，不是任意函数。它只能把实例从 `From` 中的状态带到 `to`。

### 2.3 规则

\[
r = \langle \mathrm{id}, \mathrm{kind}, e, c, \phi, \mathrm{effect}, \mathrm{message} \rangle
\]

- \(\mathrm{kind}\)：规则作用域（实体、命令、包级等）；
- \(\phi\)：ERL 表达式；
- \(\mathrm{effect} \in \{\mathrm{allow}, \mathrm{require}, \mathrm{deny}\}\)。

`effect` 的语义必须与 `internal/kernel` 的注释一致：

- `deny`：\(\phi\) 为真时拒绝；
- `allow` / `require`：\(\phi\) 为假时拒绝。

求值出错（字段缺失、类型不匹配、除零等）一律视为拒绝，而不是「默认通过」。

## 3. 包与摘要

包必须先通过语法与语义校验，才能进入编译：

\[
\mathrm{Valid}(P) \Longrightarrow \mathrm{Compile}(P) = \langle P, D(P) \rangle
\]

\(D(P)\) 是内容摘要，作为模型的语义身份。摘要必须满足：

1. 同一语义内容产生同一摘要；
2. 任一影响可观察行为的字段变化都改变摘要；
3. 仅空白、键顺序等无语义差异不改变摘要。

运行时按摘要固定模型版本。加载同一版本号但不同摘要的包必须失败，而不是静默覆盖。

## 4. 状态机语义

### 4.1 创建

对实体 \(e\) 与属性映射 \(\alpha\)：

\[
\mathrm{Create}(e, \alpha) =
\begin{cases}
(s_0, \alpha) & \text{若 } \alpha \text{ 满足属性约束且实例不存在} \\
\bot & \text{否则}
\end{cases}
\]

属性约束：

- 未声明的属性出现 → 拒绝；
- 必需属性缺失、为 `null` 或为空字符串 → 拒绝；
- 实例 ID 为空或重复 → 拒绝。

创建不触发命令规则；它只检查实体属性约束（必填、未知字段、ID 唯一），不执行实体级规则表达式。实体级规则在命令执行时求值。

### 4.2 执行

对实例 \((s,\alpha)\)、命令 \(c\)、主体 \(\gamma\)、上下文 \(\Gamma\)：

\[
\mathrm{Execute}((s,\alpha), c, \gamma, \Gamma) =
\begin{cases}
(s', \alpha') & \text{若 } s \in \mathrm{From}_c \text{ 且规则通过} \\
\bot & \text{否则}
\end{cases}
\]

其中 \(s' = \mathrm{to}_c\)，\(\alpha'\) 是执行后的属性映射。当前实现不修改属性，只改变状态；未来的属性写入必须作为显式命令语义加入，不能由适配器暗改。

执行顺序是固定的：

1. 定位实例；不存在 → `not_found`；
2. 定位命令；不存在 → `invalid_transition`；
3. 检查源状态；不在 `From` → `invalid_transition`，状态不变；
4. 构造规则上下文；
5. 依次求值实体约束、命令前置条件、包级规则；
6. 任一规则拒绝 → `rule_rejected`，状态不变；
7. 按最具体的事件契约校验 `required_fields` 与 `evidence_required`；
8. 契约不满足 → `contract_violation`，状态不变；
9. 状态改为 `to`；
10. 产生事件；
11. 返回新实例与事件。

第 3 步失败也必须产生一个可观察的拒绝步骤；参考解释器把它记录为 `Step`，生产 runtime 返回错误。二者都不得改变状态。

## 5. 规则上下文

规则上下文是一个稳定的映射，至少包含：

```json
{
  "self":    { "...attributes": "...", "state": "..." },
  "command": { "name": "...", "from": "...", "to": "...", "risk": "..." },
  "actor":   { "id": "...", "kind": "..." },
  "tenant":  { "id": "..." },
  "now":     "RFC3339 timestamp",
  "risk":    "..."
}
```

调用方可以通过 `supplied` 覆盖或补充上下文：

- `self` 做**合并**，不是整体替换；
- 其他键做覆盖；
- 覆盖后的上下文必须仍然满足规则表达式的类型要求。

`now` 是显式上下文，不是隐藏时钟。参考解释器与生产 runtime 都允许调用方提供 `now`；差分测试应固定 `now`，否则依赖时间的规则不可比较。

## 6. 事件与证据

命令成功后产生事件：

\[
\mathrm{Event} = \langle \mathrm{tenant}, e, \mathrm{id}, c, s, s', \gamma, t \rangle
\]

事件契约 \(v \in V\) 可以要求：

- `required_fields`：命令属性中必须出现的字段；
- `evidence_required`：必须携带证据。

`verify` 检查契约的结构：命令是否有契约、`required_fields` 是否引用实体属性。**事件契约现在是三条执行路径的共同步骤**：`internal/pg`、`internal/runtime` 与 `internal/semantics` 都调用 `kernel.Package.ValidateEventContract`。

字段集合由实体属性、`self` 补充属性和命令属性合并而成；`evidence` 可以来自顶层 `supplied["evidence"]` 或 `supplied["command"]["evidence"]`。字段为空字符串、空列表或空映射都视为缺失。契约拒绝发生在状态改变之前，并以 `contract_violation` 分类，不能降级为通用错误。

证据（evidence）是事件的可归档附件。证据的摘要、来源与保留策略由治理层负责；语义层只要求「需要证据时，证据必须存在」。

## 7. 授权语义

命令带有权限 \(\pi\) 与能力 \(\kappa\)。生产执行路径必须在执行之前完成授权判定：

\[
\mathrm{Authorized}(\gamma, \pi, \kappa, \Gamma) \Longrightarrow \mathrm{Execute}
\]

参考解释器只验证语义，不替代授权层；它记录主体事实，供规则与差分测试使用。本文不规定授权算法的内部结构（RBAC、ABAC、Grant 链均可），但规定：

1. 未授权的命令不得进入规则求值；
2. 授权拒绝与规则拒绝必须是不同错误类别；
3. 拒绝不得产生成功事件；
4. 授权上下文中的主体、租户、风险必须与规则上下文一致。

`eoi-core verify` 检查命令是否声明了权限与能力；运行时的 Grant 链负责检查「这个主体是否真的拥有它」。

## 8. 演化语义

模型变更是一个受治理的转移：

\[
\Delta: P_i \to P_{i+1}
\]

`CompileEvolution(base, next)` 必须区分：

- **合法增量**：新增可选属性、新增命令、放宽前置条件等；
- **破坏性变更**：删除实体、删除状态、收窄状态集合、改变命令目标、删除被引用对象等。

合法增量可以自动通过；破坏性变更必须被拒绝，或进入显式审批与迁移流程。任何变更都不得让已存在实例落入未定义状态。

演化闭包的判定条件：

\[
\mathrm{CompileEvolution}(P_i,P_{i+1}) \text{ 成功} \Longrightarrow \forall x \in \mathrm{Instances}(P_i): \mathrm{Defined}_{P_{i+1}}(x)
\]

即：旧实例在新模型中仍然有定义。

## 9. 投影语义

投影是角色 \(r\) 到界面的映射：

\[
\pi_r(P) = \langle \mathrm{fields}, \mathrm{actions}, \mathrm{sections} \rangle
\]

约束：

1. 投影字段必须来自实体属性或 `state`；
2. 投影动作必须来自该工作空间声明的命令；
3. 投影权限必须与命令权限一致；
4. 投影分区类型只能是 `list`、`detail`、`form`、`metric`、`timeline`、`actions`；
5. 投影不得发明模型中没有的字段、动作或状态。

投影器是**通用**的：它不知道行业，只认识模型原语。行业界面不是手写页面，而是模型在角色维度上的像。

每个动作携带一个 `CommandBinding`：工作空间、实体、命令、权限、能力、风险、`from`/`to`、事件契约的必填字段与证据要求。绑定不是提示文案，而是执行契约。受治理执行必须：

1. 从投影解析绑定，不接受界面自造的命令；
2. 校验 Grant 的工作空间、命令白名单与权限；
3. 高风险绑定（`requires_approval`）必须有审批 ID，且审批不得跨工作空间；
4. 通过确定性 runtime 执行，由 runtime 继续执行规则与事件契约。

`eoi-core project -execute` 是这一路径的参考实现；它不绕过浏览器中的绑定，而是执行同一个绑定。

## 10. 参考解释器与差分一致性

参考解释器 `internal/semantics.Machine` 是本文的可执行版本。它：

- 不依赖 PostgreSQL、HTTP、消息队列；
- 不做授权判定，只记录主体事实；
- 记录 `Step` 序列，便于逐步比较；
- 通过独立的 `internal/erlref` 求值规则，不共享生产 ERL 实现；
- 执行与生产 runtime 相同的事件契约检查。

差分测试比较：

- 每一步是否出错以及错误类别；
- 成功步骤的 `from` / `to` / `state`；
- 成功执行次数；
- 事件数量。

`internal/verify` 把差分提升为可执行证明：`-script` 提供 `create` / `execute` / `get` 步骤，`I7.script-determinism` 重跑参考解释器，`I8.trace-equivalence` 比较参考解释器与内存 runtime；`-strict` 把 warning 和 `unchecked` 都视为失败，`-witness` 输出逐步 JSON。自指模型的脚本在 `spec/self-model.script.json`。

## 11. 错误分类

| 类别 | 含义 | 状态是否改变 |
|---|---|---|
| `not_found` | 实例、实体或命令不存在 | 否 |
| `invalid_transition` | 当前状态不允许该命令 | 否 |
| `validation_failed` | 属性、ID、包结构不合法 | 否 |
| `rule_rejected` | 规则或前置条件拒绝 | 否 |
| `unauthorized` | 授权失败 | 否 |
| `contract_violation` | 事件契约或证据要求不满足 | 否 |

错误必须可识别。调用方不得把 `rule_rejected` 降级为通用 500，也不得把 `unauthorized` 伪装成 `not_found` 来隐藏权限模型。

## 12. 最小实现检查表

一个实现要声称自己符合本规范，至少要通过：

1. `go test ./internal/erl ./internal/erlref ./internal/semantics -count=1 -v`
2. `go test ./internal/generator -count=1 -v`
3. `go test ./internal/projection -count=1 -v`
4. `go run ./cmd/eoi-core verify -all -strict`
5. `go run ./cmd/eoi-core verify -pack spec/self-model.json -script spec/self-model.script.json -strict -witness artifacts/self-proof.json`
6. `go run ./cmd/eoi-core evolve -pack spec/self-model.json -changeset spec/self-model.change.json -script spec/self-model.script.json -strict`
7. `go run ./cmd/eoi-core project -pack spec/self-model.json -role architect -out artifacts/self-projection.html`
8. `go run ./cmd/eoi-core project -pack domainpacks/sales_order.json -workspace sales_workspace -id o1 -execute ConfirmOrder -attrs '{"customer_id":"c1","amount":10}' -grant sales_order.confirm`

第 1 项验证两个独立 ERL 求值器、状态机与差分；第 2 项验证 24 个模型空间变体与语义变异反证；第 3 项验证通用投影、EEP Grant 边界与治理执行器；第 4 项验证全部领域包与自指模型在 `-strict` 下闭合；第 5 项验证证明脚本、确定性与参考/runtime 轨迹等价；第 6 项验证自指变更集的编译、证明、演化兼容与摘要绑定；第 7 项验证自指模型可以被投影为可操作界面；第 8 项验证投影绑定能通过 Grant 进入确定性 runtime。

## 13. 与公理的对应

| 公理 | 语义保证 |
|---|---|
| A1 表示无损 | 未声明属性、未声明命令、未声明状态一律拒绝 |
| A2 执行不分叉 | 固定顺序、固定上下文、参考解释器与生产 runtime 差分 |
| A3 变更不失责 | 演化检查、摘要固定、破坏性变更阻断 |

语义规范不是公理的注释，而是公理在可执行层面的展开。若二者冲突，以公理为目标、以本文为当前实现契约，并通过反例修正实现。
