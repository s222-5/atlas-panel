# Starter tasks

Check [open issues](https://github.com/s222-5/atlas-panel/issues) and [pull requests](https://github.com/s222-5/atlas-panel/pulls) before starting. The previous font, undo-focus and copy-undo defect drafts are addressed by the preparation work in [PR #8](https://github.com/s222-5/atlas-panel/pull/8); do not duplicate them. These are task suggestions, not claims that someone has accepted the work.

## Reproduce the installation guide on a disposable Linux VM

**Outcome.** A newcomer can follow the existing guide without undocumented assumptions.

**Scope.** Record the commit, distribution, kernel and systemd versions. Follow [KURULUM.md](../KURULUM.md) on a fresh VM; report exact missing prerequisites, commands or confusing output. Propose a small documentation correction supported by that run. Do not use a production server or infer that one successful VM proves all supported systems.

**Verification.** Another contributor can repeat the corrected step with the supplied environment details.

## Improve a Turkish or English UI message with evidence

**Outcome.** A specific existing message clearly explains its action or recovery step in both languages.

**Scope.** Include a screenshot and the route/control that displays the message. Keep existing keys and update both [locale catalogs](../web/locales/). Do not redesign the view or change permissions as part of a wording fix.

**Verification.** Run `go test ./web`; show the affected view in Turkish and English. Test the actual recovery step if the wording describes one.

## Record a reproducible resource baseline

**Outcome.** The project has measured data for one stated test environment.

**Scope.** Follow the existing [performance protocol](PERFORMANCE.md) on a disposable Linux VM and publish commands, hardware limits, commit and observations. Separate idle and exercised workloads. Report a surprising result without adding an optimization until it can be reproduced.

**Verification.** Raw measurements and the exact scenario are available for another contributor to repeat. Do not generalize one run into a universal performance claim.
