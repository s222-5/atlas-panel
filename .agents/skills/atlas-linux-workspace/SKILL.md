---
name: atlas-linux-workspace
description: Change Atlas Panel Linux workspace provisioning, file workers, terminal identity, signed helper IPC, or Linux service startup and permissions.
---

# Change Atlas Linux workspaces or the helper

[Türkçe](SKILL.tr.md)

Trace an authenticated request from [the server](../../../internal/server/workspaces.go) to the [workspace package](../../../internal/workspace/), [IPC](../../../internal/ipc/) and [systemd units](../../../systemd/). Read [identity and privileges](../../../docs/engineering-map.md#identity-and-privileges) before changing which process performs an operation.

- Confirm which process and Linux user perform the job. Keep workspace selection tied to the authenticated Atlas user. Restore and undo use the original audit owner's identity. Root mode changes Atlas privileges while preserving the workspace identity.
- Preserve the signed helper protocol and helper-side validation. When moving a service mutation or introducing a new handler, check authorization at both entry points. Keep helper failure explicit to callers.
- For a file operation, follow both the local manager and worker data flows. Check error propagation, incomplete request bodies and the state left behind after retry. The Linux worker enforces its Landlock rules on the thread running the operation.
- For a shell change, trace account provisioning, the PTY, WebSocket cleanup and audit events. File worker confinement and shell identity have different tests.

Start with `go test ./internal/workspace ./internal/ipc ./internal/services ./internal/terminal ./internal/server`. A Go or browser fixture test can exercise protocol and HTTP behavior. Use a disposable Linux install for actual account creation, Landlock, systemd startup and Unix socket ownership when those change. [Installation guide](../../../docs/install.md)
