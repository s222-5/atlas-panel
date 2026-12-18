#!/usr/bin/env bash
# Install Atlas Panel on a Linux host (systemd required).
# Run as root: sudo scripts/install.sh
#
# What it does:
#   1. builds dist/atlas-panel (skip with BIN=/path/to/binary)
#   2. creates the unprivileged system user "atlas-panel"
#   3. creates data/config directories; systemd manages the socket directory
#   4. installs the binary, config example and systemd units
#   5. enables and starts both services
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

if [[ "$(id -u)" -ne 0 ]]; then
  echo "error: run as root: sudo scripts/install.sh" >&2
  exit 1
fi
if [[ "$(uname -s)" != "Linux" ]]; then
  echo "error: systemd install is only supported on Linux" >&2
  exit 1
fi
if ! command -v systemctl >/dev/null; then
  echo "error: systemctl not found (systemd required)" >&2
  exit 1
fi

BIN_SRC="${BIN:-dist/atlas-panel}"
BIN_DST="/usr/local/bin/atlas-panel"
UNIT_DIR="/etc/systemd/system"
CONFIG_DIR="/etc/atlas-panel"
DATA_DIR="/var/lib/atlas-panel"
SOCKET_DIR="/var/run/atlas-panel"
SOCKET_PATH="$SOCKET_DIR/atlas-panel.sock"
RUN_USER="atlas-panel"
BASH_BIN="$(command -v bash || echo /bin/bash)"

# 1. Build unless a prebuilt binary was supplied.
if [[ ! -x "$BIN_SRC" ]]; then
  echo "==> building $BIN_SRC"
  scripts/build.sh
fi

# 2. Unprivileged system user for the panel process.
if ! getent group "$RUN_USER" >/dev/null; then
  groupadd --system "$RUN_USER"
fi
if ! getent passwd "$RUN_USER" >/dev/null; then
  useradd --system --gid "$RUN_USER" --home-dir "$DATA_DIR" \
    --shell "$BASH_BIN" "$RUN_USER"
else
  usermod -s "$BASH_BIN" "$RUN_USER" 2>/dev/null || true
fi
usermod -aG tty "$RUN_USER" 2>/dev/null || true

# NOT: sudoers NOPASSWD entries intentionally omitted.
# The two-process model keeps the panel unprivileged; privileged operations
# go through the root helper over signed IPC, not via sudo from the panel.

# 3. Directories.
install -d -m 0750 -o "$RUN_USER" -g "$RUN_USER" "$DATA_DIR"
install -d -m 0755 -o root -g root "$CONFIG_DIR"

# 4. Binary.
install -m 0755 -o root -g root "$BIN_SRC" "$BIN_DST"

# 5. Config: ship the example once, never overwrite existing config.
if [[ ! -f "$CONFIG_DIR/config.yaml" ]]; then
  install -m 0644 config.example.yaml "$CONFIG_DIR/config.yaml"
fi

# 6. systemd units.
install -m 0644 systemd/atlas-panel.service "$UNIT_DIR/atlas-panel.service"
install -m 0644 systemd/atlas-panel-helper.service "$UNIT_DIR/atlas-panel-helper.service"
# Older releases enabled the helper independently at boot. Remove only
# our own legacy link so StopWhenUnneeded follows the panel lifetime.
legacy="$UNIT_DIR/multi-user.target.wants/atlas-panel-helper.service"
if [[ -L "$legacy" && "$legacy" -ef "$UNIT_DIR/atlas-panel-helper.service" ]]; then
  unlink "$legacy"
fi
systemctl daemon-reload
systemctl enable --now atlas-panel.service atlas-panel-helper.service

echo
echo "==> installed:"
echo "    binary : $BIN_DST ($("$BIN_DST" version))"
echo "    config : $CONFIG_DIR/config.yaml"
echo "    data   : $DATA_DIR"
echo "    socket : $SOCKET_PATH"
echo
echo "First-run setup token (one-time, valid for 15 minutes in a private root terminal):"
echo "    sudo cat /run/atlas-panel-setup/setup.token"
echo "Then open: https://<server>:2024"
