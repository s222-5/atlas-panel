# Contributing to Atlas Panel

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

Open [the local panel](https://127.0.0.1:2024) and use the one-time setup token printed in the terminal. Use a disposable account. The server generates a self-signed certificate for local HTTPS. On Linux the panel selects OS workspaces, which need the helper and Landlock for filesystem operations. Use the Playwright fixture to exercise file management with a temporary workspace on either platform. [Installation guide](KURULUM.md) · [Browser tests](e2e/README.md)

## Pick a task

Start with a GitHub issue or describe the behavior you want to change in the PR. The [starter issue drafts](docs/starter-issues.md) show how to propose a task with a clear result and a test. Keep unrelated refactors in separate PRs.

For AI-assisted work, include the issue and the linked area from [AGENTS.md](AGENTS.md) in the task context. Those instructions point to the source files, domain-specific skill and checks. Review the resulting diff and run the checks yourself before submitting.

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

You can run one test file with `npm test -- files.spec.js`. See the [Playwright guide](e2e/README.md) for system Chrome and Linux browser dependencies.

## Open a pull request

Describe the user-visible change, how you verified it and any remaining test gap. For a UI change, include a screenshot or short recording when it helps review. For a change to the helper, IPC or Linux account isolation, identify the affected privilege boundary and describe the result from a disposable Linux environment if you ran one. Redact tokens and host-specific details from logs and screenshots.
