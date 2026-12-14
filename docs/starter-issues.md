# Starter issue drafts

These drafts can be copied into GitHub issues. Each describes an observable outcome and a way to verify it. Check [open pull requests](https://github.com/s222-5/atlas-panel/pulls) before starting to avoid duplicating a proposed fix. The batch-undo task touches data safety and needs maintainer coordination.

## Keep keyboard focus usable in the undo dialog

Proposed fix: [PR #7](https://github.com/s222-5/atlas-panel/pull/7). Review its current status before starting new work.

**Context.** The audit view passes the opening button to the shared undo dialog. The dialog currently shows and hides without using that button to manage focus. [Audit view](../web/js/views/activity.js) · [Shared dialog](../web/js/app.js)

**Acceptance.** A keyboard user who opens the dialog can reach its controls without tabbing through the page behind it. Escape dismisses the dialog while no mutation is in progress. Cancel returns focus to the button that opened it. A Playwright test covers the focus behavior before and after the preview loads.

**Verify.** Extend [services-audit.spec.js](../e2e/tests/services-audit.spec.js) and run `cd e2e && npm test -- services-audit.spec.js`.

## Use local font fallbacks in the embedded UI

Proposed fix: [PR #5](https://github.com/s222-5/atlas-panel/pull/5). Review its current status before starting new work.

**Context.** The embedded HTML requests Google Fonts. Atlas's CSP blocks the stylesheet, and the browser fixture recognizes that specific error. [HTML](../web/index.html) · [CSP](../internal/server/middleware.go) · [Fixture](../e2e/fixture/atlas.js)

**Acceptance.** The app opens without a request to Google Fonts or the corresponding CSP console error. The chosen local font stacks remain legible on the dashboard and file manager at desktop and narrow widths. Remove the fixture exception once the request is gone.

**Verify.** Run `go test ./web` and the dashboard and file manager browser tests with networking handled by the existing fixture.

## Protect edited copies during batch undo

**Context.** Copy and archive extraction records group created paths under one audit ID. Their current undo records do not capture the bytes written by the original operation. [File copy handler](../internal/server/files_mutate.go) · [Archive handler](../internal/server/files_transfer.go) · [Undo engine](../internal/undo/undo.go)

**Acceptance.** If one file is edited after a batch copy or extraction, preview reports a conflict. Default undo returns HTTP 409 and preserves every file in the batch. A clean batch can still be undone in one action. Existing path-only undo records can be read after upgrading. Cover preview and execution in the automated tests.

**Verify.** Add a regression to [services-audit.spec.js](../e2e/tests/services-audit.spec.js) and exercise the file worker path on disposable Linux. Use the [undo skill](../.agents/skills/atlas-undo/SKILL.md) to identify both execution paths.
