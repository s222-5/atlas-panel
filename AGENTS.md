# AGENTS.md — Atlas Panel

[Türkçe](AGENTS.tr.md)

Repository-wide instructions for coding agents and contributors. A passing test suite is necessary but not sufficient evidence of correctness.

For installation requests, follow the [assisted installation guide](docs/install.md#install-with-an-ai-assistant). Identify the target, preserve existing installations and leave first-account setup to the user. Reading the repository does not authorize installation.

## 1. Current phase: stabilization

Focus on confirmed defects and preserve existing workflows. A UI redesign requires separate maintainer approval.

- Allowed now: confirmed bug, security, and performance fixes; regression/integration tests; CI safeguards; accurate documentation.
- Do not add product features, redesign the UI, replace technologies, perform speculative refactors, or change working behavior unrelated to the task without explicit approval.
- Fix the smallest relevant area; preserve intentional behavior. Report unrelated defects separately.
- During a future explicitly authorized redesign, visual layout, typography, colors, components and accessibility may change. Preserve existing user workflows, routes, API contracts, security checks, keyboard shortcuts, themes, localization, responsive behavior and data. Prefer UI-only changes. Backend changes need independent justification and approval when high-risk.
- Before redesign, establish browser workflow tests. Visual snapshots may be updated only for intentional, reviewed visual changes; never discard functional assertions to accommodate a redesign.

## 2. Project constraints and sources of truth

- Linux/systemd server management panel; Go toolchain and module path as specified in go.mod; embedded framework-free ES modules and SQLite. Preserve single-server, single-binary, low-resource, offline-runtime operation and CGO_ENABLED=0 production builds.
- No new dependencies, runtime CDN, telemetry, frontend framework, external service or toolchain upgrade without approval.
- Check the implementation, callers and tests against the [README](README.md), [engineering map](docs/engineering-map.md) and [technical reference](docs/development.md). Report discrepancies. Distinguish intended behavior from existing defects.
- Use English for code identifiers, comments and API errors. Communicate with the maintainer in Turkish unless requested otherwise.

### Task guides

Start with the [engineering map](docs/engineering-map.md) to locate the code and tests. Choose the guide that fits the task. These guides supplement the approval rules and verification gates below.

- [Preserve existing behavior before editing Atlas](.agents/skills/atlas-preserve/SKILL.md)
- [Fix a reproducible Atlas defect](.agents/skills/atlas-repair/SKILL.md)
- [Review an Atlas change](.agents/skills/atlas-review/SKILL.md)
- [Check Atlas security boundaries](.agents/skills/atlas-security/SKILL.md)
- [Maintain the Atlas interface](.agents/skills/atlas-ui/SKILL.md)
- [Implement an approved Atlas enhancement](.agents/skills/atlas-develop/SKILL.md)

- [HTTP and storage](.agents/skills/atlas-backend/SKILL.md)
- [Linux workspaces and helper](.agents/skills/atlas-linux-workspace/SKILL.md)
- [Audit and undo](.agents/skills/atlas-undo/SKILL.md)
- [Embedded UI and browser tests](.agents/skills/atlas-web/SKILL.md)

## 3. Mandatory workflow and Git safety

1. Inspect git status, relevant code, callers, tests and existing user edits. Preserve unrelated changes.
2. Before executable edits, run focused tests and the full Go suite when feasible. Record existing failures and environmental limitations.
3. Identify the minimum change, affected packages, API, security, data and UI impacts. Obtain approval for high-risk changes.
4. Reproduce a confirmed bug with a failing test when feasible, fix its root cause and add regression coverage.
5. Verify applicable checks below; review the complete diff, including unexpected files.
6. Report changes, preserved behavior, actual test results, risks and recovery instructions if relevant.

- Use a task-specific branch or isolated worktree. Never push directly to main, merge, deploy or publish releases without explicit authorization.
- Do not overwrite, stash, discard or revert unrelated user work; no force pushes, destructive Git commands or bulk deletion without approval.
- Do not modify unrelated files, rename or reformat stable code unnecessarily, or rewrite whole modules to fix small issues.
- Preserve API routes, methods, status codes, request/response fields, CLI, IPC, configuration and supported data formats; intentional breaking changes require approval and compatibility/migration plans.
- Never remove or weaken tests, validation, authorization or CI rules to obtain green checks. Do not hide failures behind ignored errors, skipped tests, fabricated results or silent fallbacks.
- Documentation-only changes may use targeted review rather than executable tests; state this limitation. CI/guardrail changes must be verified as applicable.
- Do not change these rules, other agent instructions or CI safeguards to bypass protections.

## 4. Protected security and architecture boundaries

These are intended invariants, not claims that every current implementation already satisfies them.

- Keep the HTTP/UI panel non-root and the privileged helper separate, with typed allowlisted Unix-socket IPC, message authentication, key ownership, socket permissions, replay checks and fail-closed behavior. No generic shell endpoint or unauthenticated TCP substitute.
- Authorization must be server-side and independently checked at the privileged execution boundary. Never trust client-supplied roles, account identity, root status, ownership or paths. Preserve authentication, secure cookies, TLS, CSRF, session expiry/revocation, rate limits, password hashing, TOTP and time-limited root mode. Normal users must not gain root access.
- Preserve intended role/account isolation for files, terminal, processes, uploads and audit. Do not assume existing isolation is complete. Never expand OS capabilities, sudo rules, socket access or service privileges without approval.
- Validate system commands and service arguments; use structured execution, not user-controlled shell syntax. Terminal is a separately authorized feature; not a bypass.
- Enforce authorized paths and configured roots, including traversal, symlinks, races, archive extraction and upload destinations. Preserve transfer ownership, limits, integrity, cancellation and cleanup; test cross-account access.
- Preserve terminal OS identity, authorization, session isolation, WebSocket checks and lifecycle cleanup.
- Never expose Atlas publicly, weaken TLS or change the private-network trust model without approval. Never commit credentials, session data, private keys, recovery codes, production databases or sensitive logs.
- Never run live systemctl mutations, sudo, installation, rescue, destructive commands, production migrations or deployment without explicit authorization. Test with temporary directories, fixtures, injected runners and isolated Linux environments.

## 5. Data, audit, undo and recovery

- Preserve SQLite integrity, foreign keys, transactions, existing data and the exclusive panel/rescue data-directory lock.
- Schema changes must be versioned and transactional where supported, tested against fresh and existing data, and have a verified backup/restore plan accounting for WAL and sidecars. Never reset data to bypass migration failures.
- Preserve legacy migrations and password compatibility unless approved for deprecation.
- Preserve audit sequence, hash-chain canonicalization, attribution, visibility and relevant success/failure/denied records. Never rewrite historical hashes to hide corruption.
- Preserve the link between reversible mutations, audit entries and undo metadata/blobs. Do not mark operations reversible unless sufficient state is captured and recovery is tested.
- Preserve undo/redo authorization, default non-destructive conflict behavior, supported inverses, retry safety and partial-failure reporting.
- Preserve rescue lock, credential reset, session/root invalidation and audit. Do not run rescue against real data without approval.

## 6. Frontend and compatibility

- Keep embedded UI, router mount/unmount, shared state, API client and local vendor assets. Preserve import-map and embed paths. No external scripts or new runtime build requirement.
- Keep English and Turkish locale keys in parity and preserve existing translation mechanisms.
- Test errors, loading/empty states, session expiry, access denial and existing user workflows; never fabricate successful UI responses.
- Clean up timers, listeners, subscriptions, streams and sockets on unmount/disconnect.
- Keep existing CSS conventions and design stable during stabilization except narrowly scoped bug fixes.

## 7. Regression coverage by impact

| Changed area | Minimum relevant coverage |
| --- | --- |
| Authentication / roles / root | Login, invalid credentials, expiry/revocation, CSRF, authorization denial, expired root mode |
| IPC / helper / services | Valid/invalid signatures, stale/replayed requests where applicable, unsupported actions, denial, helper unavailable, injected runner |
| Files / archives / transfers | Authorized paths, traversal/symlink escapes, cross-account access, corrupt/partial upload, limits, cleanup |
| DB / migrations | Fresh/existing data, failed migration rollback, repeated startup, locking, concurrency, integrity and backup/restore |
| Audit / undo / redo | Attribution, chain, denial, conflicts, inverses, repeat requests, partial failure |
| Terminal / WebSocket | Authentication, origin/authorization, OS identity, disconnect, cleanup |
| UI / API / config | Route contracts, error states, locale/embed/import-map checks, existing user workflows |
| Deployment | Linux build, systemd, permissions, install/upgrade smoke tests in an isolated Linux environment |

Use deterministic tests and isolated fixtures. Add meaningful assertions rather than chasing arbitrary coverage percentages.

## 8. Verification gates

For documentation-only edits, review the diff, relative links, commands and claims against the implementation. Follow [CONTRIBUTING.md](CONTRIBUTING.md) and report checks not run. For executable changes, apply the gates below.

Run from the repository root, using the Go version in go.mod:

```sh
# Check first-party Go formatting; exclude third-party vendor sources.
git ls-files -z -- '*.go' ':!vendor/**' ':!web/vendor/**' ':!atlas-fixed/vendor/**' | xargs -0 gofmt -l
go mod verify
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
go build ./...
CGO_ENABLED=0 GOOS=linux go build ./...
git diff --check
```

- Formatting must produce no output. Format only relevant files.
- Run focused tests during development and the full suite before review. Coverage and govulncheck are useful when relevant and available; report missing tools.
- Check first-party JavaScript modules in ES-module mode with Node, run go test ./web/ and exercise affected browser flows where available.
- Linux systemd, Unix sockets, privileges, PTY, filesystem and deployment runtime behavior require isolated Linux verification. macOS stubs and cross-compilation are not proof of Linux runtime correctness.
- Smoke tests use temporary data/socket directories and loopback addresses. Keep Unix socket paths short on macOS and clean up only artifacts created by the test.
- A new failing check blocks completion/merge. Report baseline failures and unavailable checks explicitly. Never skip, weaken or modify CI to hide errors.

## 9. Maintainer approval and definition of done

Obtain approval before material changes to architecture, privilege separation, access policy, auth, IPC, network exposure, public contracts, destructive data/schema migrations, audit/undo semantics, dependencies, toolchain, frameworks, external services, large rewrites, irreversible actions or out-of-scope changes. Routine scoped fixes restoring agreed invariants may proceed; this is not permission to broaden access or alter policy.

Ready for review means the requested behavior is implemented, applicable regression tests and checks pass, the full diff has been reviewed, and security/compatibility risks and limitations are explicit. Never call unverified code production-ready.

Every report includes changed files and reasons; preserved behavior; exact checks and pass/fail/not-run results; existing vs newly introduced failures; assumptions, risks and limitations; rollback or restore steps when relevant.

Protect existing functionality and data over speed.
