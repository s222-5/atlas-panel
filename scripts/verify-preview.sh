#!/usr/bin/env bash
# Run with bash scripts/verify-preview.sh. Requires govulncheck on PATH.
# For offline checks set ATLAS_VULN_DB to a fresh file:///... database.
set -euo pipefail
export GOTOOLCHAIN=local
cd "$(dirname "${BASH_SOURCE[0]}")/.."

export GOOS=linux GOARCH="${GOARCH:-amd64}" CGO_ENABLED=0 GOWORK=off
db="${ATLAS_VULN_DB:-https://vuln.go.dev}"
command -v govulncheck >/dev/null || { echo "Missing govulncheck" >&2; exit 1; }

# Build once. Never promote an unscanned candidate or run a foreign binary.
mkdir -p dist
tmp="$(mktemp -d dist/.preview.XXXXXXXX)"
trap 'rm -f "$tmp/atlas-panel"; rmdir "$tmp"' EXIT
candidate="$tmp/atlas-panel"
go build -mod=vendor -trimpath -o "$candidate" ./cmd/atlas-panel
go version "$candidate"

# Still run the binary scan if the source scan fails.
status=0
govulncheck -db "$db" -mode=source ./... || status=$?
govulncheck -db "$db" -mode=binary "$candidate" || status=$?
if (( status != 0 )); then
    echo "Preview checks failed. No new binary promoted." >&2
    exit "$status"
fi

out="dist/atlas-panel-linux-$GOARCH"
if [[ -d "$out" ]]; then
    echo "Output path is a directory: $out" >&2
    exit 1
fi
mv -f "$candidate" "$out"
echo "Scanned: $out"
