---
name: atlas-undo
description: Change Atlas Panel audit actions, undo recording, batch undo, conflict detection, cascade, redo, or approval flows while preserving file and service state.
---

# Change Atlas audit and undo behavior

[Türkçe](SKILL.tr.md)

Trace the original mutation, audit entry, undo metadata, preview and execution. Start with the [undo HTTP handlers](../../../internal/server/audit_undo.go), [engine](../../../internal/undo/undo.go) and [store](../../../internal/db/undo.go). Read the undo section of the [engineering map](../../../docs/engineering-map.md#undo-and-filesystem-effects).

- Preserve actor ownership and the root gate for service undo and redo. Keep the original account's filesystem authority in the production worker.
- A single audit ID can have multiple undo entries. Check the preview and execution for the whole group. If a sequence can partially apply, preserve completed IDs and the retry behavior. Check cascade order with at least two newer edits when changing cascade behavior.
- Use evidence of the bytes or state written by the original action when comparing later state. Consider legacy entries without a digest. A successful preview is preliminary. Revalidate at execution, including the [production file worker](../../../internal/workspace/file_worker.go) when a file effect changes.
- When editing blob records, follow creation, redo references and cleanup. Recovery data needs to remain available for the lifetime of the action.

Use [engine tests](../../../internal/undo/engine_api_test.go) and [HTTP undo tests](../../../internal/server/audit_undo_test.go). For changes to batch preview or conflict behavior, exercise [the browser undo scenarios](../../../e2e/tests/services-audit.spec.js) and verify that conflicting operations leave unrelated content intact.
