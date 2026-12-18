---
name: atlas-repair
description: Reproduce a defect and verify a focused regression fix.
---

# Fix a reproducible Atlas defect

[Türkçe](SKILL.tr.md)

Read the repository root [AGENTS.md](../../../AGENTS.md) first. Use [atlas-preserve](../atlas-preserve/SKILL.md) before editing.

Reproduce with temporary data or an injected runner. Write a focused test that fails for the same reason on the baseline. Fix the smallest responsible component and rerun the test. For a service listing bug, distinguish inactive, failed and unloaded units. Verify real systemd behavior in a disposable Linux VM.
