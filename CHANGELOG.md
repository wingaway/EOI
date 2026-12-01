# Changelog

All notable changes to EOI Core are documented here. The format follows Keep a Changelog, and the project uses semantic versioning for model packages and release tags where practical.

## [Unreleased]

### Added

- Open-source release under Apache License 2.0.
- English documentation series `00`–`15` and a Chinese archive under `docs/zh`.
- Semantic closure for seven EOI gaps: executable EOM with approval gating,
  typed change sets and migration plans, capability portfolio strategy,
  dynamic orchestration, multi-entity AI drafts with a privacy gateway,
  organization policy inheritance and group consolidation, device
  attestation/trusted time, CDC checkpoints with purpose limitation, and
  model-generated role schemas.
- Bilingual operator console with English as the default and Chinese switching.
- GitHub CI for formatting, vet, tests, build and documentation presence.
- Contribution, security, code-of-conduct and issue/PR templates.

### Changed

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
