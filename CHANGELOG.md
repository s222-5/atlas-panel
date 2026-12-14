# Changelog

Atlas is in active preview development. No tagged stable release is claimed here.

## Unreleased — preparation branch

These changes are proposed in [PR #8](https://github.com/s222-5/atlas-panel/pull/8), pending maintainer review and merge.

### Fixed

- Preserve write-time content evidence for new copies, ZIP creation and archive extraction. Default Undo detects later edits; legacy create records without usable evidence conflict instead of deleting unchecked content.
- Keep replacement symlinks visible to the workspace undo type check.
- Reject ZIP creation over an existing destination and propagate archive write errors.
- Distinguish inactive, failed, transitional and active systemd states in Dashboard and Services.
- Remove the blocked external font request, synthetic dashboard history and unsupported disk label.
- Keep keyboard focus in the undo dialog and restore the opening control on dismissal.

### Maintenance

- Add the maintainer-approved MIT license for first-party code; preserve dependency notices.

- Run the existing browser suite as a Linux CI job alongside Go verification.
- Add contributor forms, maintainer guidance, security-reporting instructions and third-party notice locations.
- Document baseline reproduction, validation limits and disposable Linux release gates.

### Known limitations

Real Linux identity/confinement and deployment recovery checks, dependency scanning and performance measurements remain release work. Filesystem operations are not atomic against every external race, and extraction is not an all-or-nothing transaction. Explicit force bypasses content conflicts.
