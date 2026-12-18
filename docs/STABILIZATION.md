# Stabilization and continued development

[Türkçe](STABILIZATION.tr.md)

Atlas is an actively developed preview. Stabilization is a milestone, not an end to maintenance. Preparation changes are collected in [PR #8](https://github.com/s222-5/atlas-panel/pull/8); they describe this branch and are not a released version until the maintainer merges and ships them.

## Prioritized work

| Priority | Work item | Status / evidence |
| --- | --- | --- |
| P0 | Preserve later edits during copy/archive undo, including legacy metadata and the worker path | Integrity fix and regression tests in PR #8; [verification evidence](VERIFICATION.md) |
| P0 | Validate deployed UID/GID, Landlock, helper socket, root gating and service operations | Disposable Linux acceptance still required |
| P0 | Verify installation, backup and recovery | Disposable Linux acceptance still required |
| P1 | Distinct systemd states in Dashboard/Services | PR #4 changes integrated into PR #8; browser regression included |
| P1 | Offline font loading and genuine dashboard history | PR #5 changes integrated into PR #8; embed and browser regressions included |
| P1 | Undo dialog keyboard focus and Escape behavior | PR #7 changes integrated into PR #8; browser regression included |
| P1 | Run browser regressions in CI | Separate Linux CI job added in PR #8; inspect the exact candidate's checks |
| P1 | Terminal/session lifecycle and dependency findings | Broader verification and dependency scan still required |
| P2 | Resource benchmark and evidence-based improvements | Protocol documented; no measured baseline claimed |
| P2 | Contribution and maintainer documentation | Issue forms, PR template, English/Turkish guidance and reporting policy prepared |

## Gates before calling a release stable

- [ ] Remaining P0 deployment/recovery checks resolved with repeatable evidence.
- [ ] Full Go, race, vet, Linux build and browser suites pass on the same release candidate.
- [ ] Real Linux deployment and recovery acceptance passes, including failure and denied-operation cases.
- [ ] Dependency findings and upstream notices reviewed; no unresolved release-blocking findings.
- [ ] Resource baseline recorded; release limitations documented.
- [x] Maintainer approved the first-party MIT license; dependency licenses remain separate.
- [ ] Verify the repository private vulnerability-reporting setting before advertising the private form as enabled.
- [ ] Maintainer approves merge and release.

The existing path-based filesystem operations do not provide atomic protection against all external concurrent changes. Archive extraction can leave successfully completed members if a later member fails. These limits remain separate from the corrected undo content-evidence defect.

## Continued maintenance

Keep issue triage, regression checks, small PRs, release notes and user feedback ongoing. Use AI assistance to reproduce and review changes while retaining maintainer responsibility for validation, merge and release. Future product and UI work follows the existing security and data contracts.
