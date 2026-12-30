#!/usr/bin/env bash
set -euo pipefail

# Non-destructive LinkLab Remote VPS Agent installer.
# Hashes the pairing token into /etc/linklab-agent/agent.env (0600) — never logs plaintext.

PREFIX="${PREFIX:-/usr/local/bin}"
CONFIG_DIR="${CONFIG_DIR:-/etc/linklab-agent}"
LISTEN="${LINKLAB_AGENT_LISTEN:-127.0.0.1:8421}"

if [[ ! -f "./linklab-agent" ]]; then
  echo "Run this script from an unpacked LinkLab release directory." >&2
  exit 1
fi

TOKEN="${LINKLAB_PAIRING_TOKEN:-}"
if [[ -z "$TOKEN" ]]; then
  echo "Set LINKLAB_PAIRING_TOKEN from LinkLab console ('Nodes & VPS -> Pairing Token')." >&2
  exit 1
fi

TOKEN_HASH="$(printf '%s' "$TOKEN" | sha256sum | awk '{print $1}')"

install -m 0755 ./linklab-agent "${PREFIX}/linklab-agent"
install -d -m 0750 "${CONFIG_DIR}" /var/lib/linklab-agent/backups

cat > "${CONFIG_DIR}/agent.env" <<EOF
LINKLAB_AGENT_LISTEN=${LISTEN}
LINKLAB_AGENT_TOKEN_HASH=${TOKEN_HASH}
EOF
chmod 0600 "${CONFIG_DIR}/agent.env"

if [[ -d /run/systemd/system ]]; then
  install -m 0644 ./deploy/systemd/linklab-agent.service /etc/systemd/system/linklab-agent.service
  systemctl daemon-reload
  echo "Installed /etc/systemd/system/linklab-agent.service"
fi

echo "linklab-agent installed cleanly. Token hash stored in ${CONFIG_DIR}/agent.env (mode 0600)."
echo "Enable with: sudo systemctl enable --now linklab-agent"
