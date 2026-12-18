# Changelog

[Türkçe](CHANGELOG.tr.md)

Atlas is in active preview development. No tagged stable release is claimed here.

## [0.1.0-preview.1](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1)

This first preview targets a disposable Linux VM on a private network. It includes changes from [#8](https://github.com/s222-5/atlas-panel/pull/8), [#9](https://github.com/s222-5/atlas-panel/pull/9) and [#2](https://github.com/s222-5/atlas-panel/pull/2).

### Fixed

- Keep stopped services visible when systemd unloads them and discard stale refresh responses.
- Wait for helper startup prerequisites and report readiness to systemd.
- Deliver the first administrator code through a temporary file. The code expires after 15 minutes.

- Preserve write-time content evidence for new copies, ZIP creation and archive extraction. Default Undo detects later edits; legacy create records without usable evidence conflict instead of deleting unchecked content.
- Keep replacement symlinks visible to the workspace undo type check.
- Reject ZIP creation over an existing destination and propagate archive write errors.
- Distinguish inactive, failed, transitional and active systemd states in Dashboard and Services.
- Remove the blocked external font request, synthetic dashboard history and unsupported disk label.
- Keep keyboard focus in the undo dialog and restore the opening control on dismissal.

### Maintenance

- Require Go 1.26.12 or newer and scan both source and the Linux binary before packaging.
- Check optional contributor hooks in CI without enabling them locally.
- Add the maintainer-approved MIT license for first-party code; preserve dependency notices.
- Run the existing browser suite as a Linux CI job alongside Go verification.
- Add contributor forms, maintainer guidance, security-reporting instructions and third-party notice locations.
- Document baseline reproduction, validation limits and disposable Linux release gates.

### Known limitations

Recovery onto an empty host and root mode across concurrent sessions still need review. Use separate accounts and avoid production data. Filesystem operations are not atomic against every external race, and extraction is not an all-or-nothing transaction. Explicit force bypasses content conflicts.
