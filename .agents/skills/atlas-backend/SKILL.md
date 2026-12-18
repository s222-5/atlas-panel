---
name: atlas-backend
description: Change Atlas Panel HTTP handlers, authentication, sessions, roles, data storage, or SQLite migrations while preserving request and persisted-data contracts.
---

# Change Atlas HTTP or storage behavior

[Türkçe](SKILL.tr.md)

Start at the route in [server.go](../../../internal/server/server.go). Read the [engineering map](../../../docs/engineering-map.md) for identity and state contracts and the [developer guide](../../../docs/development.md) for existing API behavior.

1. Trace the route's wrappers through the handler to the actor, store and audit entry. The session, the Atlas role and any active root session express distinct authorization checks. Keep owner checks on the server when UI buttons change.
2. Keep the existing request and response shape for callers unless the task changes it. Verify the altered operation through its normal HTTP route, including the applicable rejection and stored state.
3. For schema changes, compare the SQLite bootstrap DDL and SQL reference. Exercise opening existing data as well as a fresh store when compatibility is affected. Read the migration and chain verifier when touching record formats.
4. For login and recovery changes, verify the lifetime, revocation or one-time consumption behavior affected by the change. Use existing session and test setup helpers.

Run `go test ./internal/server ./internal/auth ./internal/rootmode ./internal/db` for nearby regressions, or select the packages affected by the change. Add the relevant browser flow when the request shape or user-visible recovery changes. [HTTP tests](../../../internal/server/) · [Migration tests](../../../internal/db/migrate_test.go)
