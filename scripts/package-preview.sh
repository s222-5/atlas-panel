#!/usr/bin/env bash
# Build from a clean checkout. This command never publishes or installs Atlas.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
export GOTOOLCHAIN=local GOARCH=amd64 GOOS=linux GOWORK=off
if [[ -n "$(git status --porcelain --untracked-files=normal)" ]]; then
  echo "Use a clean checkout for preview packaging." >&2
  exit 1
fi
rev=$(git rev-parse HEAD)
version=$(sed -n 's/^const version = "\([^"]*\)"$/\1/p' cmd/atlas-panel/main.go)
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+-preview\.[0-9]+$ ]] || exit 1
name="atlas-panel-$version-linux-amd64"
bash scripts/verify-preview.sh
tmp=$(mktemp -d dist/.package.XXXXXXXX)
trap 'rm -rf -- "$tmp"' EXIT
root="$tmp/$name"
mkdir -p "$root/dist"
cp dist/atlas-panel-linux-amd64 "$root/dist/atlas-panel"
if [[ "$(uname -s)/$(uname -m)" == Linux/x86_64 ]]; then
  [[ "$("$root/dist/atlas-panel" version)" == "atlas-panel $version" ]]
fi
git archive "$rev" docs/preview-0.1.0.md LICENSE THIRD_PARTY_NOTICES.md go.mod vendor/modules.txt \
  web/vendor/MANIFEST.json SECURITY.md KURULUM.md config.example.yaml \
  scripts/install.sh systemd/atlas-panel{,-helper}.service \
  | tar -xf - -C "$root"
shopt -s nocasematch
git ls-files -z -- vendor web/vendor | while IFS= read -r -d '' file; do
  case "${file##*/}" in
    licen[sc]e*|notice*|copying*|copyright*|authors*)
      mkdir -p "$root/${file%/*}"
      cp "$file" "$root/$file"
      ;;
  esac
done
cp "$(go env GOROOT)/LICENSE" "$root/LICENSE-Go"
test -s "$root/web/vendor/xterm/LICENSE-xterm"
test -x "$root/dist/atlas-panel"
chmod 0755 "$root/scripts/install.sh"
printf '%s\n' "$rev" > "$root/REVISION"
(
  cd "$tmp"
  tar -czf "$name.tar.gz" "$name"
  if command -v sha256sum >/dev/null; then
    sha256sum "$name.tar.gz" > "$name.tar.gz.sha256"
  else
    shasum -a 256 "$name.tar.gz" > "$name.tar.gz.sha256"
  fi
)
mv "$tmp/$name.tar.gz" "$tmp/$name.tar.gz.sha256" dist/
echo "Packaged $name from $rev"
