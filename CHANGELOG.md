# Changelog

Atlas is in active preview development. No tagged stable release is claimed here.

## Unreleased

### Pending review (not merged as of 2026-12-14)

- [#4](https://github.com/s222-5/atlas-panel/pull/4): distinguish systemd runtime statuses in Dashboard and Services.
- [#5](https://github.com/s222-5/atlas-panel/pull/5): remove the blocked external font request and synthetic dashboard metric history.
- [#2](https://github.com/s222-5/atlas-panel/pull/2): proposed agent and regression guardrails.

### Known limitations

- Batch undo for copied or extracted files can miss later content changes. Retain backups and review affected paths.
- Real Linux deployment, browser regressions, dependency findings and performance benchmarks require further verification.

See [stabilization status](docs/STABILIZATION.md) for release gates. Move pending changes into a dated release only after merge, verification and maintainer approval.
