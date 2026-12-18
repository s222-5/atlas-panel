# Atlas Panel browser regression tests

[Türkçe](README.md)

## Run the suite

Use the minimum Go version in go.mod. CI uses Node.js 24 and the Chromium version matching the Playwright lockfile. Start at the repository root.

```sh
cd e2e
npm ci --ignore-scripts --registry=https://registry.npmjs.org
npx --no-install playwright install --only-shell chromium
npm test
```

The disposable Ubuntu runner adds `--with-deps` for browser libraries. With compatible Chrome installed, use `ATLAS_E2E_USE_SYSTEM_CHROME=1 npm test`. Run one file with `npm test -- files.spec.js` or list tests with `npm test -- --list`.

Open the HTML report with `npm run report`. Failed runs keep screenshots and traces in `test-results/`. Use `npx --no-install playwright show-trace <trace.zip>`. The suite uses one worker, no automatic retries, a 45-second per-test timeout and an eight-minute overall limit.

## Isolation and maintenance

- Playwright builds the fixture executable at startup. Each scenario gets a random loopback HTTPS port, a temporary SQLite database, file root, transfer and undo directories. It ignores production configuration and uses disposable credentials.
- The fixture serves the embedded interface and real HTTP handlers. Service calls use signed IPC over a temporary Unix socket to an in-memory runner. The missing-helper case points the same client at an absent socket.
- The test server blocks terminal WebSocket upgrades. Playwright simulates the connection lifecycle. Go tests cover the PTY separately.
- Closing worker stdin stops the server. If shutdown stalls, terminate only that scenario’s child. The fixture removes temporary directories and accepts self-signed TLS only in the test context.
- The browser blocks external HTTP. Expected errors must match method, route and status and have assertions. Diagnostics report unexpected HTTP, network and console errors. Exceptions cover only the fixture home query outside the configured root and Chromium download navigation. External fonts have no exception.
- Prefer visible names, accessible roles and labels. Use existing identifiers for unlabelled metrics and file panes. Screenshots aid diagnosis. There is no visual baseline comparison.

## Coverage

| Area | Tested | Remaining |
| --- | --- | --- |
| Authentication | Setup, invalid and reused tokens, failed and successful login, refresh, logout, session revocation, unauthenticated denial, CSRF, cookie attributes, TOTP enrollment, login and removal, rejection of reused recovery codes | Session timeout, rate limits, bulk revocation and root TOTP |
| Roles and root | Superuser and ordinary accounts, account UI/API access, cross-account isolation, shared root state between sessions of one account, persistence after logout, manual and timed expiry, unprivileged service denial | Admin/operator/viewer matrix and OS file isolation |
| Dashboard | CPU, RAM and network values, missing helper, transient metric error and recovery, rapid navigation | Long outages, chart details and hardware variants |
| Files | Create directories and files, navigate, edit, save, rename, search, copy, move, use two panes, compare transfer bytes, trash and recover via Undo or Trash | Archives, media, ownership, permissions, large or interrupted transfers, multiselect, drag and drop, cross-pane shortcuts |
| Terminal | xterm, simulated WebSocket, resize and key frames, disconnect, reconnect and close on navigation | Isolated real upgrade, PTY cleanup and audit, Linux shell |
| Services | Synthetic unit over signed IPC, list, start, stop, restart, enable, disable, undo/redo, root denial, missing-helper 503 and UI error, active/inactive/failed/transitional states in both views | Real systemd and unit deployment |
| Audit and undo | Attribution, visibility, cross-account denial, preview, undo, redo, write preview and later conflict, content preserved on 409, two files in a folder copy preview reversed in one confirmation | Cascade, force, approval queue and system events |
| UI | Desktop and 390 px navigation, configured path root, dialogs, themes, Turkish/English, html language and persisted settings, console/network errors, Undo Tab/Shift+Tab, Escape and focus return | Other browsers, physical touch devices, comprehensive keyboard and screen reader testing, visual regression |

## CI and limits

[Atlas CI](../.github/workflows/ci.yml) runs Browser regressions separately from Go verification. Check Actions on the exact commit. Listing tests establishes discovery only. The fixture needs Unix sockets and loopback listeners. Preserve tests and production safeguards if these are unavailable. For deployment, follow [Linux acceptance](../docs/VERIFICATION.md).
