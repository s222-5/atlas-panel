# Security review plan and current evidence

[Türkçe](SECURITY_ANALYSIS.tr.md)

Status: partial source review, 2026-12-14. No independent audit or claim of exploit-free operation. Use disposable Linux systems, synthetic accounts and non-production data for verification.

## Trust boundaries

Browser -> HTTPS panel -> signed IPC -> privileged helper -> systemd, account file worker and account PTY. SQLite and the undo blob store retain sensitive state. Atlas root mode gates privileged panel operations; it must not change ordinary workspace Linux identity. Landlock confines the file worker, not every shell process.

## Existing controls observed

- Argon2id password hashing (64 MiB memory parameter, three passes, parallelism four), legacy PBKDF2 compatibility: [crypto](../internal/auth/crypto.go).
- CSRF double-submit comparison and CSP: [middleware](../internal/server/middleware.go).
- HMAC-SHA256 signed requests: [signer](../internal/ipc/signer.go).
- HTTPS same-origin WebSocket check: [terminal handler](../internal/server/terminal.go).
- Landlock ABI >= 3, account-scoped file operations: [Landlock](../internal/workspace/landlock_linux.go).
- Audit and content-addressed undo: [audit](../internal/audit/audit.go), [undo](../internal/undo/undo.go).

Presence of controls is not proof of correct enforcement. Hash chains alone do not prove resistance to an attacker able to rewrite all stored state.

## Release-blocking verification

| Area | Acceptance evidence |
| --- | --- |
| Undo safety | Later edits survive default batch undo; conflict response has no unintended partial deletion; both direct and worker paths tested; legacy records handled conservatively |
| Identity | Ordinary account cannot read, write or undo another account's data; PTY UID/GID verified; root expiration and revocation enforced |
| Helper | Invalid, stale or replayed requests rejected as specified; socket permissions and caller trust boundary verified; only allowed actions reach systemd |
| Files | Traversal, symlink, archive escape, upload size and partial transfer cases covered; no cross-account effects |
| Sessions | Invalid credentials, rate limiting, logout, expiration, session revocation and CSRF checks pass; live terminal closes appropriately |
| Recovery | Database, WAL and blob consistency; interrupted operations, backup/restore and migration tested |
| Deployment | systemd units, data permissions, TLS configuration and documented private-network access reviewed |
| Dependencies | Scan with govulncheck and review bundled dependency notices; record tool version, commit, date and actionable results |

The baseline batch undo data-loss risk was reproduced with regression tests and is addressed in the PR #8 integrity patch. See [verification](VERIFICATION.md) for scope and limits. Other rows are verification tasks, not asserted vulnerabilities. Do not mark them passed without evidence.

## Disclosure

Follow [SECURITY.md](../SECURITY.md) for private reporting when GitHub enables the form, or for requesting a private contact without publishing sensitive details. The policy does not enable the repository setting. Atlas remains a preview evaluated on disposable VMs/private networks, as described in README.
