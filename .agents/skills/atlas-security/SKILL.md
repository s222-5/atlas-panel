---
name: atlas-security
description: Verify authorization, isolation and secret handling.
---

# Check Atlas security boundaries

[Türkçe](SKILL.tr.md)

Read the repository root [AGENTS.md](../../../AGENTS.md) first. Use [atlas-preserve](../atlas-preserve/SKILL.md) before editing.

Trace authorization through the HTTP handler and privileged helper. Check denial cases relevant to the change, including expired root mode, a second session and cross-account access. Use synthetic accounts and disposable data. Verify logs and reports exclude credentials and setup codes. Follow SECURITY.md for sensitive findings. Obtain approval before changing access policy.
