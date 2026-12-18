---
name: atlas-review
description: Review the diff, tests and remaining release risks.
---

# Review an Atlas change

[Türkçe](SKILL.tr.md)

Read the repository root [AGENTS.md](../../../AGENTS.md) first.

Compare the candidate with its intended base. Trace changed permissions, error paths and user-visible behavior. Use the checks in AGENTS.md section 8 and docs/VERIFICATION.md. Report findings by severity with file and line references. Separate regressions from baseline failures and list skipped checks. Leave merging to the maintainer unless explicitly authorized.
