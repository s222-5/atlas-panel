# Local checks for Atlas contributors

[Türkçe](atlas-agent-guardrails.tr.md)

Start with the [task guides](../AGENTS.md#task-guides). You can use them directly in any editor. No hooks are required.

## Run checks on demand

From a full checkout, use the Go version in go.mod, Git, Python 3 and Node.js. The race detector needs a supported host with a C compiler.

```sh
python3 -B -m unittest discover -s scripts -p 'test_atlas_agent_hook.py'
sh scripts/atlas-verify.sh
```

The first command checks command classification and sends synthetic Git references to the pre-push script. It does not contact a remote. The **Contributor checks** job in Atlas CI runs these tests and validates the example JSON and shell syntax without installing any hooks.

The second runs local verification, including Go tests and the Linux build. Run [browser tests](../e2e/README.en.md) and [Linux acceptance checks](VERIFICATION.md) separately. Record any checks you could not run.

## Optional integrations

Review both [Git hooks](../.githooks/) before enabling them. Inspect `git config --show-origin --get core.hooksPath` and existing hooks in the Git directory. If you already have hooks, keep them and run the checks manually.

For a checkout without existing hooks or a configured hooks path, `git config --local core.hooksPath .githooks` enables both scripts. The commit check requires all changes to be staged and refuses untracked files. The push check rejects updates to main and remote deletions. To undo this local setting, run `git config --local --unset core.hooksPath` only if you set it above.

The [agent hook example](examples/atlas-hooks.json) is inactive here. Inspect the [Python handler](../scripts/atlas_agent_hook.py) before enabling commands in a compatible client. It reads Git status, so local filenames may enter the conversation. The stop reminder can fire on unrelated edits. Never stage another person's work to clear a reminder.

The command filter recognizes common literal shell commands. Aliases, variable expansion and implicit push destinations can escape detection. Review the actual destination and diff before pushing. Hooks cannot enforce access control or prove that tests passed.
