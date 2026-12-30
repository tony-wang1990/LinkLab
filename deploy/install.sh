#!/usr/bin/env bash
set -euo pipefail

# Non-destructive LinkLab installer.
# Never modifies existing routing, firewall, DNS, DHCP, Yamabiko, or Tsubasa configs.

PREFIX="${PREFIX:-/usr/local/bin}"
CONFIG_DIR="${CONFIG_DIR:-/etc/linklab}"
DATA_DIR="${DATA_DIR:-/var/lib/linklab}"

if [[ ! -f "./linklab" ]]; then
  echo "Run this script from an unpacked LinkLab release directory." >&2
  exit 1
fi

install -m 0755 ./linklab "${PREFIX}/linklab"
install -d -m 0750 "${CONFIG_DIR}" "${DATA_DIR}"

if [[ ! -f "${CONFIG_DIR}/linklab.yaml" ]]; then
  install -m 0640 ./deploy/examples/linklab.example.yaml "${CONFIG_DIR}/linklab.yaml"
  echo "Installed default config at ${CONFIG_DIR}/linklab.yaml"
else
  echo "Preserved existing ${CONFIG_DIR}/linklab.yaml"
fi

if [[ -d /run/systemd/system ]]; then
  install -m 0644 ./deploy/systemd/linklab.service /etc/systemd/system/linklab.service
  systemctl daemon-reload
  echo "Installed systemd unit: /etc/systemd/system/linklab.service"
fi

echo ""
echo "LinkLab installed without touching existing network configs."
echo "Next steps:"
echo "  1) Inspect/edit ${CONFIG_DIR}/linklab.yaml"
echo "  2) Initialize admin account: LINKLAB_ADMIN_PASSWORD='...' ${PREFIX}/linklab init --data-dir ${DATA_DIR}"
echo "  3) Start service: sudo systemctl enable --now linklab"
