# 02 · Enterprise Meta-model

> The language EOI uses to describe an enterprise.

**Chinese original:** [../zh/02-企业元模型.md](../zh/02-企业元模型.md)

Any enterprise can be described as a dynamic system of parties, organizations, resources and assets that creates value through activities and transactions, achieves goals through capabilities and is governed by an accountability system.

The meta-model is not a database schema and not an industry template. It defines which concepts exist, which relationships are legal and which constraints an object must satisfy. What a particular enterprise looks like is the job of the EOM in document 06.

## 1. Eight model domains

| # | Domain | Describes | Core objects |
|---|---|---|---|
| 1 | **Enterprise Context** | Enterprise, organization, location, parties, scope | Enterprise, Organization, Location, Party, Person, Role, Membership |
| 2 | **Business Object** | Products, services, customers, contracts, orders, assets, inventory | Product, Service, Customer, Supplier, Contract, Order, Asset, Inventory, Project, Document |
| 3 | **Business Activity** | Operating activities | Activity, Process, Task |
| 4 | **Capability** | Ability required to complete an activity and who provides it | Capability Definition, Provider, Binding |
| 5 | **Objective & Outcome** | Goals, metrics, budgets, results, evidence | Objective, KeyResult, Metric, Outcome, Evidence |
| 6 | **Orchestration** | Tasks, flows, dependencies, collaboration, scheduling | Task, Dependency, Orchestration Plan |
| 7 | **Accountability & Governance** | Responsibility, authority, rules, risk, audit | Accountability, Grant, Policy, Risk, Audit |
| 8 | **Data & Knowledge** | Events, documents, knowledge, semantics, history | Event, Document, Knowledge, Metric Snapshot |

They are eight views of one domain model, not eight databases. Cross-domain references must be modeled explicitly; string matching is not a relationship.

## 2. Core meta-objects

| Object | Meaning | Examples |
|---|---|---|
| **Party** | Operating participant | Customer, supplier, employee, regulator |
| **Product** | Product or service | Part, SKU, consulting service |
| **Resource** | Enterprise resource | Person, equipment, capital, site |
| **Organization** | Accountability unit | Company, department, team, legal entity |
| **Objective** | Operating goal | Grow revenue, reduce cost, improve turnover |
| **Capability** | Operating ability | Procure, produce, sell, settle |
| **Activity** | Operating activity | Quote, machine, deliver, reconcile |
| **Process** | Organized relation between activities | Procurement flow, fulfillment flow |
| **Transaction** | Business transaction | Order, payment, receipt, transfer |
| **Event** | Business fact | Order created, goods received, payment completed |
| **Rule** | Business constraint | Credit limit, stock floor, approval threshold |
| **Metric** | Measure | Gross margin, yield, days sales outstanding |
| **Outcome** | Operating result | Order fulfilled, profit realized, customer retained |
| **Evidence** | Proof of result | Invoice, signed receipt, inspection report, scan record |

**What is unified is the description mechanism, not the business fields.** A manufacturer's Product may carry BOM, process parameters and batch attributes; a trader's Product may carry brand, specification and packaging. Both are Products, with different fields and constraints.

## 3. Every object answers eight questions

| Element | Content | Consequence if missing |
|---|---|---|
| Type and properties | What it is, which fields and field types | Cannot validate or render |
| Relations | Which objects it may link to, with what cardinality | Relations guessed; dirty data |
| Lifecycle | Allowed states and transitions | State machine cannot be verified |
| Constraints and validation | Business rules, required fields, value ranges | Invalid data enters the system |
| Permission and accountability | Who may change it, who owns it | Accountability vacuum |
| Related events | Which business facts it emits | No traceability |
| Version and change | Definition version, instance version | Historical data unexplainable |
| Extension mechanism | How an enterprise adds fields and types | Only code changes are possible |

## 4. Relationship model

Relationships are objects with type, attributes and lifecycle.

```
Relationship(id, source_id, relation_type, target_id,
             attributes jsonb, valid_from, valid_to)
```

Base relation types (extensible, but each must be defined and constrained):

| Relation | Meaning | Example |
|---|---|---|
| `belongs_to` | Membership | Department belongs to enterprise |
| `contains` | Containment | Order contains lines |
| `provides` | Supply | Supplier provides material |
| `uses` | Usage | Production uses equipment |
| `depends_on` | Dependency | Task depends on predecessor |
| `performs` | Execution | Agent performs task |
| `responsible_for` | Accountability | Person owns an operating result |
| `derived_from` | Derivation | Metric derived from transactions |
| `produces` | Production | Activity produces outcome |

Each relation declares allowed endpoint types, cardinality (1:1 / 1:N / N:N), whether it may cross tenants or versions, and its permission requirements.

## 5. Type system

### 5.1 Definition and instance are separate

A **Type Definition** says what a class of object should look like. An **Object Instance** is one actual object in one enterprise. Every definition has a stable `type_id` and version; every instance records the type version under which it was created.

### 5.2 Elements of a type definition

| Element | Purpose |
|---|---|
| Type ID | Globally unique and stable |
| Properties | Name, type, required, default, range |
| Relations | Allowed relations and cardinality |
| Constraints | Structural and business constraints |
| Lifecycle | States and transitions |
| Behaviors | Allowed commands, referencing the behavioral model |
| Permissions | Minimum read/write/execute requirements, not grants |
| Events | Business events it may emit |
| Extensions | Allowed extension points and limits |

### 5.3 Base types

`String / Integer / Decimal / Boolean / Date / DateTime / Currency / Percentage / Reference<T> / Enum<T> / Array<T> / Object<T>`

Four kinds of “empty” must be distinguished: `null` (no value), `0` (numeric zero), `""` (empty string) and *not supplied* (field absent from the request). Finance and inventory fields in particular must not conflate them.

## 6. Three model layers

| Layer | Answers | Contains | Does not contain |
|---|---|---|---|
| **Structural** | What the enterprise has | Objects, properties, relations, lifecycle, extensions | Behavior and process |
| **Behavioral** | What objects can do | Commands, preconditions, transitions, rules, events, effects | Operating goals |
| **Operational** | How the enterprise organizes work | Goals, activities, tasks, capability requirements, plans, outcomes | Redefinition of objects or behavior |

Hard reference rules:

- Operational may reference Structural objects and Behavioral commands; it may not redefine them.
- Behavioral may reference Structural properties and relations; it may not change object types.
- Structural does not define operating goals or execution orchestration.

### Example: sales order

```json
{
  "type_id": "sales_order",
  "category": "business_transaction",
  "properties": [
    {"name": "order_number", "type": "string", "required": true},
    {"name": "customer_id", "type": "reference<customer>", "required": true},
    {"name": "total_amount", "type": "decimal", "required": true}
  ],
  "relations": [
    {"name": "contains", "target": "sales_order_line", "cardinality": "one_to_many"}
  ],
  "lifecycle": "sales_order_lifecycle"
}
```

```json
{
  "behavior_id": "confirm_sales_order",
  "target_type": "sales_order",
  "command": "ConfirmSalesOrder",
  "preconditions": ["status == 'draft'", "lines.count > 0", "customer.status == 'active'"],
  "authorization": {"permission": "sales_order.confirm", "mode": "policy_controlled"},
  "transition": {"from": "draft", "to": "confirmed"},
  "events": ["SalesOrderConfirmed"]
}
```

### 6.1 Three-layer implementation split

- Structural definitions are data, validated and versioned.
- Behavioral logic is implemented by deterministic command handlers that reference the definition; it is not arbitrary user code.
- Operational plans are generated and versioned data, executed by the operational runtime.

### 6.2 Do not collapse the three layers into one universal JSON

A single JSON blob cannot provide type safety, lifecycle verification, permission enforcement or compatibility analysis. The separation is what makes compilation and safe evolution possible.

## 7. Object nature classification

Objects differ in how they may change: master data, configuration data, business documents, transaction records, event records and audit records. Each class has different mutation, retention and versioning rules. Audit and event records are append-only; business documents follow lifecycle transitions; master data may be corrected under policy.

## 8. Mapping to the operating layer

The operating layer uses seven concepts that must not be conflated:

| Concept | Question |
|---|---|
| **Objective** | Why execute |
| **Task** | What work must be done |
| **Capability Requirement** | What ability is needed |
| **Execution Request** | The specific request |
| **Authorization** | Who allows execution |
| **Execution** | Who actually executes |
| **Accountability** | Who owns the business result |

Similarly, execution status, business result and evidence are distinct. A task can be “completed” while the business result is invalid; evidence is what lets the system believe the result.

## 9. Data persistence principles

1. Model definitions and runtime instances live in separate tables.
2. Every instance carries tenant, type, type version and aggregate version.
3. Business facts are append-only events; current state is a projection.
4. Every table that holds tenant data is protected by row-level security.
5. JSON extension fields are validated against the declared schema; they are not an escape hatch from typing.
6. Historical instances remain interpretable under the model version they were created with.
