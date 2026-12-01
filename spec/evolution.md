# Evolution and Proof Binding

EOI's evolution claim is not "a change compiles". It is:

> A model release exists only when a change set produces a package that compiles, passes the strict proof, remains evolution-compatible, and carries a proof digest bound to the exact compiled content.

## 1. Strict closure

`verify -all -strict` is the release gate. A shipped package is closed only when:

- every command has a declared event contract (I3);
- every entity has a workspace and every workspace has sections (I4);
- every goal has an owner and a metric declared by the package (I5);
- the reference evaluator and the production ERL agree on the expression corpus (I6);
- a model script reproduces the same trace on both interpreters (I7, I8);
- the package declares its dependencies and has a description.

Every package keeps its proof script either beside it (`foo.script.json`) or under `proofs/foo.script.json`. Missing scripts are not silently skipped: strict mode reports `unchecked` and fails.

## 2. Proof-bound change sets

`eoi-core evolve` performs the following sequence:

1. apply the JSON-Pointer change set to the base package;
2. compile the next package and check evolution compatibility;
3. run the strict proof script against the next package;
4. compare the proof's package digest with the compiled digest;
5. reject the change if any step fails.

`verify.RequireProof` is the reusable gate. It rejects a proof that is not strict, failed, names another package or version, carries a digest for different content, or waives any invariant. `-waive` remains a diagnostic option for `verify`, never a release option. The PostgreSQL release path calls the same gate, so a compiled but unproven change cannot become a draft release.

The self-model demonstrates the loop with `spec/self-model.change.json`: EOI adds an optional `proof_digest` attribute to its own `ModelPackage` entity, proves `eoi.self` 1.1.0, then uses its own projection executor to validate, approve, apply, publish and retire a release. The change record can be rolled back through its own `RollbackChange` command.

## 3. Authority boundary

There are three distinct layers, and they must not be conflated:

| Layer | Responsibility | Not responsible for |
| --- | --- | --- |
| `internal/semantics` and `internal/erlref` | deterministic evaluation of the model | authorization, grants, approvals |
| `internal/projection` executor | projection-side PEP: binding resolution, grant narrowing, approval-id requirement | issuing production authority |
| `internal/eep` Grant and platform | authority of record: signing, scope, limits, expiry, delegation, approval chain | rendering a workspace |

`projection.GrantFromEEP` copies only the bounded fields of an EEP grant (`tenant`, `actor`, `permission`, `capability`, `entity`, `entity id`, `expiry`). It cannot add a workspace, command or permission that the EEP grant did not contain. The executor rejects a grant from another tenant, even when the caller omits `tenant_id` (the default projection tenant is `projection`), and a projection executor with no authorizer uses `DenyAll`.

## 4. Model-space falsifier

The generator produces a reproducible product of four topologies, two lifecycle profiles and three seeds: 24 variants. Each variant is compiled and proven with a generic lifecycle script. Semantic mutations are counterexamples, not demos:

- `weaken_rule` replaces a required rule with `true`;
- `drop_precondition` removes a command precondition;
- `drop_event` removes an event contract;
- `drop_evidence` removes an evidence requirement.

The proof test builds a base model for each mutation, proves that the base rejects the bad execution, then proves that the mutant no longer satisfies the same script. A mutant that passes the base proof is a falsification failure.
