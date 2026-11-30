# Contributing to EOI

Thank you for your interest. EOI is an architectural project with strong invariants; contributions are judged on correctness, evidence and fit with the model.

## Before you start

- Read [README.md](README.md) and [docs/en/01-architecture-overview.md](docs/en/01-architecture-overview.md).
- For model or protocol changes, read [02](docs/en/02-enterprise-meta-model.md), [03](docs/en/03-model-compilation-and-runtime.md) and [04](docs/en/04-execution-protocol-eep.md).
- For security-sensitive changes, read [13](docs/en/13-unified-security-architecture.md) and [14](docs/en/14-security-and-governance-spec.md).
- Search existing issues before opening a new one.

## Development setup

Prerequisites: Go 1.24+, PostgreSQL 17 for integration tests, and Node.js 20+ if you touch UI E2E scripts.

```bash
git clone https://github.com/wingaway/EOI.git
cd EOI
go mod download
go test ./...
go vet ./...
```

For the full local stack, follow [deploy/README.md](deploy/README.md). Do not commit local environment files, certificates, database dumps or generated artifacts.

## What to contribute

Good first contributions:

- documentation corrections and English clarity;
- tests for existing behavior;
- domain packs that exercise the core without adding industry branches;
- bug fixes with a failing test;
- observability and operational runbooks.

Discuss larger changes in an issue first. Architectural changes that add industry-specific branches to the core, bypass EEP authorization, or let AI publish models directly will be declined.

## Pull request checklist

- [ ] The change has a clear problem statement and scope.
- [ ] `go test ./...` passes.
- [ ] `go vet ./...` passes.
- [ ] New behavior has tests, including failure paths.
- [ ] Tenant isolation and authorization are preserved.
- [ ] No secrets, tokens, certificates or local paths are committed.
- [ ] Documentation is updated in English; Chinese archive updates are optional.
- [ ] UI changes preserve English default and Chinese switching.
- [ ] The PR does not mix unrelated refactors.

## Commit style

Use concise, imperative subjects:

```
fix(eep): reject expired grants at execution time
feat(ui): add Chinese translation for billing panel
docs(en): clarify model release rollback
```

Reference the issue in the body when applicable. Keep commits reviewable; squash fixups before merge.

## Code style

- Go: `gofmt`; prefer explicit errors and small interfaces; no hidden global state.
- SQL: migrations are immutable once released; add a new migration instead of editing history.
- JavaScript/CSS: no framework requirement; keep the console dependency-free and accessible.
- Documentation: ASCII punctuation in English docs; fenced code blocks for schemas and commands.

## Security

Do not open a public issue for a vulnerability. Follow [SECURITY.md](SECURITY.md).

## License

By contributing, you agree that your contribution is licensed under the Apache License, Version 2.0.
