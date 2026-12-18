# Verification and evidence

[Türkçe](VERIFICATION.tr.md)

Atlas is an early preview. Record the exact commit, tool versions, environment and command whenever publishing a result. A test discovered by a runner, a successful cross-build and a working production deployment establish different things.

## Automated gates

[Atlas CI](../.github/workflows/ci.yml) runs three jobs for pull requests to `main` and pushes to `main`:

- **Contributor checks** validate the optional hook configuration, shell syntax and hook policies.
- **Atlas Verification** checks Go modules, formatting, static analysis, tests, races, JavaScript syntax and helper startup order. It also builds for Linux with CGO disabled and checks the preview build or packages and verifies a preview build according to the source version.
- **Browser regressions** install Go from `go.mod`, Node 24 and the locked browser dependencies, audit the dependencies and run the Playwright suite with Chromium.

Check all three jobs on the commit under review. The historical results below apply only to the baseline and fix described in [PR #8](https://github.com/s222-5/atlas-panel/pull/8).

## Undo regression evidence

The HTTP regressions were run against unchanged baseline `757718731cd576eaf5d9fad5feef064a0d34f356` using a Go overlay. They reproduced both defects: default Undo could delete a later edit after copy/archive operations, and ZIP creation could overwrite an existing destination. The tests then passed with the integrity fix.

Relevant tests exercise:

- Digests of the bytes actually written, including empty files and complete ZIP output.
- Single-file and directory copy, ZIP creation, ZIP/TAR extraction and selected members.
- An edit after a successful preview, a conflict preserving the batch, and a subsequent clean retry.
- Conservative treatment of legacy create entries and content-based compatibility when older evidence is available.
- Worker-side replacement symlinks, original audit-owner history and execution-time revalidation.
- An existing ZIP destination remaining unchanged.

The local worker tests invoke the worker's operation and history functions with temporary filesystem roots. They do not prove a deployed process's real UID/GID or Landlock policy. Filesystem checks and mutations are not a single atomic transaction against external concurrent writers.

## Historical test environment for PR #8

The unchanged baseline's full Go 1.26.0 suite was attempted in the preparation environment. Five tests could not create Unix sockets (`operation not permitted`): `TestCallPing`, `TestCallUnknownType`, `TestServiceListAndActionFlow`, `TestServiceActionUndoRoundTrip` and `TestHelperRootGate`. Other packages passed. These are reported as environment failures; they are not silently skipped or treated as successful full-suite verification.

Local compilation in the worktree also needed `-buildvcs=false` because VCS status stamping failed in this environment. That flag disables embedded VCS metadata; it is not added to the normal CI build. The Linux runner remains the source of evidence for the unchanged full test and build commands.

## Disposable Linux acceptance before a stable release

Use a fresh VM with systemd and Landlock ABI 3 or newer. Keep the VM name, commit, OS/kernel, commands, observed outcomes and relevant redacted logs with the release candidate.

1. Follow [installation](install.md), verify the panel/helper users and socket ownership, and create two disposable Atlas accounts.
2. Verify each file worker and terminal uses the intended Linux identity. Exercise allowed operations and denials across both workspaces, including symlinks and archive paths.
3. Use a disposable systemd unit to verify root-mode entry/expiry, service operations and undo. Never target a real production service for this check.
4. Verify session revocation and terminal cleanup. Confirm unauthenticated and insufficiently privileged requests cannot perform the corresponding action.
5. Back up the data directory consistently; restore SQLite and required blobs in another disposable instance. Exercise recovery and interrupted operations without losing the original VM.

These deployment checks are still required. CI fixture success does not mark them complete. Record measured resource results using the [performance protocol](PERFORMANCE.md); do not infer a benchmark from the implementation language or executable size.
