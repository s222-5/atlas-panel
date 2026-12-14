# Stabilization and continued development

Baseline: 2026-12-14, main `757718731cd576eaf5d9fad5feef064a0d34f356`. Atlas is an actively developed preview, not a finished production release. Stabilization is a milestone, not an end to maintenance or product development.

## Prioritized work

| Priority | Work item | Status / evidence |
| --- | --- | --- |
| P0 | Preserve later edits during copy/extraction batch undo, including legacy metadata and worker path | Confirmed open; maintainer approval needed for material undo semantics |
| P0 | Validate real Linux UID/GID, Landlock, helper socket, root gating and service operations | Not verified in this review |
| P0 | Verify install, upgrade, backup and recovery on disposable Linux | Not verified |
| P1 | Distinct systemd states in Dashboard/Services | [PR #4](https://github.com/s222-5/atlas-panel/pull/4), CI passed; browser tests pending, not merged |
| P1 | Offline font loading and genuine dashboard history | [PR #5](https://github.com/s222-5/atlas-panel/pull/5), CI passed; browser tests pending, not merged |
| P1 | Undo dialog keyboard focus and Escape behavior | Documented open |
| P1 | Terminal and view lifecycle, session invalidation, resource cleanup | Review and test pending |
| P1 | Automate browser regression and dependency scanning | Pending review; existing CI does not run Playwright |
| P2 | Resource benchmark and targeted fixes supported by measurements | No measured baseline |
| P2 | Documentation and onboarding | Ongoing |

See [starter issues](starter-issues.md), [security review](SECURITY_ANALYSIS.md), [performance protocol](PERFORMANCE.md).

## Gates before calling a release stable

- [ ] P0 defects resolved with regression tests and conservative legacy handling.
- [ ] Focused Go, full Go, race, vet, Linux build and browser suites pass on the same release candidate.
- [ ] Real Linux deployment and recovery smoke tests pass, including failure and denied-operation cases.
- [ ] Dependency findings reviewed; no unresolved release-blocking security issues.
- [ ] Resource baseline recorded; release limitations documented.
- [ ] Maintainer selects and approves project license, checks third-party notices and establishes a security-reporting channel.
- [ ] Maintainer approves merge and release. No claim of production readiness from CI alone.

## Continued development after the milestone

Keep issue triage, regression checks, small PRs, release notes and user feedback ongoing. Codex assistance would be used for reviewing changes, strengthening tests, diagnosing regressions, measuring resource consumption, improving documentation and supporting contributors. Future product and UI work is subject to maintainer decisions and existing security/data contracts. No claim of external adoption or guaranteed program acceptance.
