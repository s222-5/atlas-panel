# Contributing to Atlas Panel

[Türkçe](CONTRIBUTING.tr.md)

Atlas is a Go and SQLite application with an embedded web UI. You can run most Go and browser tests with a temporary local server. Production Linux behavior requires a disposable Linux host with systemd. [Engineering map](docs/engineering-map.md)

## Run a local panel

Install the Go version listed in [go.mod](go.mod). Run these commands from the repository root.

```sh
atlas_dev_dir="$(mktemp -d)"
ATLAS_DATA_DIR="$atlas_dev_dir" \
  ATLAS_SOCKET_PATH="$atlas_dev_dir/atlas-panel.sock" \
  ATLAS_FILE_ROOTS="$atlas_dev_dir" \
  ATLAS_LISTEN_ADDR=127.0.0.1:2024 \
  go run -mod=vendor ./cmd/atlas-panel
```

Open [the local panel](https://127.0.0.1:2024) and use the one-time setup token in the data directory’s `setup.token` file. Use a disposable account. The server generates a self-signed certificate for local HTTPS. On Linux the panel selects OS workspaces, which need the helper and Landlock for filesystem operations. Use the Playwright fixture to exercise file management with a temporary workspace on either platform. [Installation guide](docs/install.md) · [Browser tests](e2e/README.en.md)

## Pick a task

Start with an [existing issue](https://github.com/s222-5/atlas-panel/issues) or describe the behavior you want to change in the PR. Check [open pull requests](https://github.com/s222-5/atlas-panel/pulls) before starting; a proposed fix may already exist. For a small first change, see [starter tasks](docs/starter-issues.md). Keep unrelated refactors in separate PRs.

Atlas is currently focused on stabilization. Useful contributions include a minimal reproduction, a regression test for a confirmed defect, a correction to setup instructions, or clearer English and Turkish text. Discuss changes to privileges, stored data, undo behavior or dependencies with the maintainer before implementing them. Feature requests should describe the user problem and an observable result; they do not imply a release commitment.

Use the [bug report form](https://github.com/s222-5/atlas-panel/issues/new?template=bug_report.yml) for non-sensitive defects. Include the Atlas commit, operating system, reproduction steps and expected versus actual behavior. Use temporary data and remove credentials and host-specific details. English and Turkish reports are welcome.

## Working with a coding assistant

Start with [AGENTS.md](AGENTS.md#task-guides). Give the assistant a reproduction, the expected result and the affected area from the [engineering map](docs/engineering-map.md). Keep credentials and private logs out of the prompt. Review the diff and repeat the relevant checks before submitting. State which checks used a simulated environment.

[Local checks and optional hooks](docs/atlas-agent-guardrails.md) work independently of the editor. You can contribute without installing hooks or using an assistant.

## Verify the change

For Go changes, format the affected files and run the same checks as CI.

```sh
CGO_ENABLED=0 go build -mod=vendor ./...
go vet -mod=vendor ./...
go test -mod=vendor -race -count=1 ./...
```

For user flows, use Node.js 24 and the locked Playwright dependencies.

```sh
cd e2e
npm ci --ignore-scripts
npx --no-install playwright install --only-shell chromium
npm test
```

You can run one test file with `npm test -- files.spec.js`. See the [Playwright guide](e2e/README.en.md) for system Chrome and Linux browser dependencies.

## Open a pull request

Describe the user-visible change, how you verified it and any remaining test gap. For a UI change, include a screenshot or short recording when it helps review. For a change to the helper, IPC or Linux account isolation, identify the affected privilege boundary and describe the result from a disposable Linux environment if you ran one. Redact tokens and host-specific details from logs and screenshots.

List checks as passed, failed or not run, and explain any limitation. A Go build does not verify a real systemd deployment, and the browser fixture does not establish Linux account isolation. Documentation-only changes can use targeted source and link review; do not imply that executable tests were run.

The repository maintainer is [s222-5](https://github.com/s222-5). Use repository issues for public project questions and contribution coordination. Keep design decisions and verification evidence in the issue or pull request so future contributors can follow them. The maintainer reviews scope and decides what is merged and released.
