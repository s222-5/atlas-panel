---
name: atlas-security
description: Audit or repair Atlas authorization, sessions, root mode, IPC, file access, terminal and data security.
---

# atlas-security

Read AGENTS.md. Use atlas-preserve. Inspect actual handlers and helper validation. Test unauthenticated, missing CSRF, wrong role, expired root, malformed IPC and cross-user cases as applicable. Preserve least privilege, audit integrity and locks. Fix unsafe behavior in scope; never use real hosts or disclose secrets. Report severity, evidence, regression tests and compatibility impact.
