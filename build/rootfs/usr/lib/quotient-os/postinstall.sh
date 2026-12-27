#!/usr/bin/env bash
# The Quotient-specific part of an install. Runs inside the installed system
# (chroot) at the end of both the Calamares and the unattended installs.
# Commodity steps (partition, unpack, users, bootloader) are done by whichever
# installer called us; this is everything the Mainframe needs on top.
set -euo pipefail

# 1. How Quotient fits on this computer. The computer is a Mainframe and
#    nothing else, so these are decided here, not asked.
mkdir -p /etc/quotient
if [ ! -s /etc/quotient/install.conf ]; then
  cat > /etc/quotient/install.conf <<'EOF'
# /etc/quotient/install.conf — written by the Quotient Mainframe OS installer.
http_port=80
samba=off
firewall=auto
auto_update=on
desktop_shortcut=off
EOF
fi

# 1b. The seeded MicroK8s exists for Quotient. Without this marker the package
#     treats it as the owner's own cluster and refuses to touch it (harness N).
mkdir -p /var/lib/quotient/installed
[ -s /var/lib/quotient/installed/microk8s ] || date -Iseconds > /var/lib/quotient/installed/microk8s

# 2. Firewall on, before the package runs, so firewall=auto adds Quotient's ports.
ufw allow OpenSSH >/dev/null 2>&1 || true
sed -i 's/^ENABLED=.*/ENABLED=yes/' /etc/ufw/ufw.conf

# 3. The status console has tty1 (the image enables its unit).
systemctl disable getty@tty1.service >/dev/null 2>&1 || true

# 4. A 2 GiB swapfile (no swap partition): both installers end up here.
if [ ! -e /swapfile ]; then
  if fallocate -l 2G /swapfile 2>/dev/null; then
    chmod 600 /swapfile && mkswap -q /swapfile >/dev/null 2>&1 || rm -f /swapfile
  fi
fi
[ -e /swapfile ] && ! grep -q '^/swapfile' /etc/fstab && printf '/swapfile\tnone\tswap\tsw\t0 0\n' >> /etc/fstab
echo "postinstall done for $(cat /etc/hostname)"
