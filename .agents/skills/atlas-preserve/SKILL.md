---
name: atlas-preserve
description: Map callers, contracts and existing tests before a change.
---

# Preserve existing behavior before editing Atlas

[Türkçe](SKILL.tr.md)

Read the repository root [AGENTS.md](../../../AGENTS.md) first.

Check the working tree and identify unrelated edits. Trace the affected route through its callers and tests using docs/engineering-map.md. Record the current behavior, including existing failures. Preserve access checks, IPC validation, audit records and undo semantics. Treat a confirmed defect as a regression case. Compare the final diff with the requested scope.
