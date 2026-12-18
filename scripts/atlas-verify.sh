#!/bin/sh
set -eu
cd "$(git rev-parse --show-toplevel)"
python3 -m json.tool docs/examples/atlas-hooks.json > /dev/null
for hook in .githooks/pre-commit .githooks/pre-push; do
  sh -n "$hook"
done
git diff --check
git diff --cached --check
unformatted=$(git ls-files -z -- '*.go' ':!vendor/**' ':!web/vendor/**' ':!atlas-fixed/vendor/**' | xargs -0 gofmt -l)
if [ -n "$unformatted" ]; then printf '%s\n' "$unformatted" >&2; exit 1; fi
go mod verify
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
go build ./...
CGO_ENABLED=0 GOOS=linux go build ./...
find web/js -type f -name '*.js' -exec sh -c 'for file do node --input-type=module --check < "$file" || exit 1; done' sh {} +
python3 -B -m unittest discover -s scripts -p 'test_atlas_agent_hook.py'
echo 'Checks passed; live Linux/systemd and browser smoke remain separate.'
