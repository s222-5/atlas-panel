# Atlas agent guardrails
Codex loads project skills from .agents/skills/. Review and trust project .codex/hooks.json via /hooks (CLI) or Settings > Hooks in supported clients. Python 3, Go 1.26, Git and Node are required. Hooks are best-effort: shell regex checks cannot catch every destructive action; Stop is a reminder, not proof of passed tests.

To enable Git hooks locally, first inspect git config --get core.hooksPath and existing hooks; do not overwrite another setup. Then run git config --local core.hooksPath .githooks. Hooks can be bypassed; use GitHub rulesets to require a PR and the actual Atlas guardrails verify check after its first run, and block force pushes/deletion. No repository settings are changed by these files.

Run sh scripts/atlas-verify.sh on the baseline first. Record pre-existing failures; don't weaken tests. Browser smoke and real Linux/systemd integration require isolated environments and separate evidence. Claude Code can explicitly read the same skills, but native Claude hooks are not configured. Optional third-party skills are not bundled or assumed trusted. Revert the guardrails commit to roll back.
