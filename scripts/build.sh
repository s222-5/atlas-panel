#!/usr/bin/env bash
# Build the atlas-panel binary into dist/.
# Usage: scripts/build.sh          (output: dist/atlas-panel)
#        OUT=bin/atlas scripts/build.sh
set -euo pipefail
export GOTOOLCHAIN=local
cd "$(dirname "${BASH_SOURCE[0]}")/.."

OUT="${OUT:-dist/atlas-panel}"
mkdir -p "$(dirname "$OUT")"

CGO_ENABLED=0 go build -trimpath -o "$OUT" ./cmd/atlas-panel

echo "Built: $OUT"
"$OUT" version
