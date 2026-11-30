#!/bin/sh
set -eu
cd "$(git rev-parse --show-toplevel)"
git diff --check
git diff --cached --check
unformatted=$(find cmd internal web -type f -name '*.go' -exec gofmt -l {} +)
if [ -n "$unformatted" ]; then printf '%s\n' "$unformatted" >&2; exit 1; fi
go build ./...
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
find web/js -type f -name '*.js' -exec sh -c 'for file do node --input-type=module --check < "$file" || exit 1; done' sh {} +
python3 -m unittest discover -s scripts -p 'test_atlas_agent_hook.py'
echo 'Checks passed; live Linux/systemd and browser smoke remain separate.'
