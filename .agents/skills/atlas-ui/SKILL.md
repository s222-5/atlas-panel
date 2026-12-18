---
name: atlas-ui
description: Check browser workflows, accessibility and translations.
---

# Maintain the Atlas interface

[Türkçe](SKILL.tr.md)

Read the repository root [AGENTS.md](../../../AGENTS.md) first. Use [atlas-preserve](../atlas-preserve/SKILL.md) before editing.

Inspect web/embed.go, the affected view and its browser tests. Trace event cleanup across navigation. Check keyboard focus, narrow screens, both themes and English and Turkish strings. Use the isolated fixture described in e2e/README.md. Report which workflows were exercised. An interface redesign requires separate approval.
