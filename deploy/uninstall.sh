#!/usr/bin/env bash
set -euo pipefail

# Clean uninstall script preserving user data/config unless PURGE=1 is explicitly set.

PREFIX="${PREFIX:-/usr/local/bin}"
CONFIG_DIR="${CONFIG_DIR:-/etc/linklab}"
DATA_DIR="${DATA_DIR:-/var/lib/linklab}"

if [[ -d /run/systemd/system ]]; then
  systemctl disable --now linklab 2>/dev/null || true
  rm -f /etc/systemd/system/linklab.service
  systemctl daemon-reload
fi

rm -f "${PREFIX}/linklab"

if [[ "${PURGE:-0}" == "1" ]]; then
  rm -rf "${CONFIG_DIR}" "${DATA_DIR}"
  echo "LinkLab binary, config, and database purged."
else
  echo "LinkLab binary removed. Preserved ${CONFIG_DIR} and ${DATA_DIR} (set PURGE=1 to delete)."
fi
echo "Existing network, firewall, Yamabiko, and Tsubasa configurations were never touched."
