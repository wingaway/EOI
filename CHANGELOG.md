# Changelog

All notable changes to EOI Core are documented here. The format follows Keep a Changelog, and the project uses semantic versioning for model packages and release tags where practical.

## [Unreleased]

### Added

- Open-source release under Apache License 2.0.
- English documentation series `00`–`15` and a Chinese historical archive under `docs/zh`.
- Semantic closure for seven EOI gaps: executable EOM with approval gating,
  typed change sets and migration plans, capability portfolio strategy,
  dynamic orchestration, multi-entity AI drafts with a privacy gateway,
  organization policy inheritance and group consolidation, device
  attestation/trusted time, CDC checkpoints with purpose limitation, and
  model-generated role schemas.
- Bilingual operator console with English as the default and Chinese switching.
- GitHub CI for formatting, vet, tests, build and documentation presence.
- Contribution, security, code-of-conduct and issue/PR templates.
- Formal axiom and semantics specifications: `spec/axioms.md` and
  `spec/semantics.md`.
- Reference interpreter `internal/semantics` with lifecycle, rule-rejection
  and differential tests against the in-memory runtime.
- Model-space generator `internal/generator` with primitive coverage and
  illegal-model mutations.
- Invariant checker `internal/verify` and `eoi-core verify`, including
  `-all` and evolution compatibility checks.
- Self-model `spec/self-model.json` and `spec/self-model.md`; EOI compiles,
  verifies and projects itself.
- Universal projection renderer `internal/projection` and `eoi-core project`.
- Model generation CLI `eoi-core generate`.
- Independent ERL reference evaluator `internal/erlref` with canonical AST
  digests and a generative differential suite against `internal/erl`.
- Event-contract enforcement in `internal/kernel`, `internal/runtime` and
  `internal/semantics`: required fields and required evidence reject before a
  state change.
- Executable proof tool: `eoi-core verify` now runs invariant catalog I1–I8,
  model scripts, reference/runtime trace differential, `-strict`, `-waive`,
  `-list-invariants` and JSON witnesses.
- Model-space expansion: chain/ring/star/mesh topologies, simple/guarded
  lifecycle profiles, semantic mutants and a compile-preserving minimizer.
- Governed projection execution: `CommandBinding`, permission-scoped grants,
  approval ids for high-risk bindings, `projection.Executor`, and
  `eoi-core project -execute`.
- Self-model proof script `spec/self-model.script.json`.

### Changed

- `internal/semantics` no longer shares `kernel.EvaluateRuntimeRules`; it
  evaluates rules through `internal/erlref`, so a production ERL bug cannot
  mask itself in the reference interpreter.
- PostgreSQL execution now delegates event-contract checks to the same kernel
  helper used by the in-memory runtime and reference interpreter.
- CI now runs the self-model proof script with `-strict` after the test suite.
- The Chinese archive is reduced to the foundational `00`–`14` series; stale
  status and acceptance reports remain only in git history.
- Runtime command execution now evaluates model rules through
  `ExecuteWithContext`, with canonical `self`, `command`, `actor`, `tenant`,
  `now` and `risk` roots and caller-supplied context merging.
- Chinese comments and demo data translated to English.
- Demo workspaces, entity labels and operator messages aligned with the English default.
- UI strings routed through `internal/ui/i18n.js` and the `t()` helper.
- Local verification scratch files (`.tmp-*`, `*.err`, `*.pid`) excluded from version control.

### Fixed

- Missing `Refresh` and `Tenant` translation keys.
- `demo-reset` output prefix typo.
- Workspace name translation collision between the operating workspace and the release-table header.

## [2026.11] — Initial public baseline

- Enterprise meta-model, compiler, runtime and EEP.
- PostgreSQL persistence, RLS, audit chain and migrations.
- Capability network, governance, agent runtime and device registry.
- Commercial control plane with plans, quotas and Stripe invoices.
- Native systemd/nginx deployment, HA and PITR scripts.
- Operator console and eight role-oriented workspaces.
