#!/usr/bin/env bash
# First boot of an installed Quotient Mainframe OS: install the bundled
# quotient-server-tools package. Its postinst then runs the normal first-boot
# configuration (MicroK8s, manifests, Setup code), non-interactively because
# /etc/quotient/install.conf was written by the installer.
set -euo pipefail
MARK=/var/lib/quotient-os/.firstboot-done
LOG=/var/log/quotient-os-firstboot.log
exec >>"$LOG" 2>&1
echo "=== $(date -u +%FT%TZ) Quotient Mainframe OS first boot"

DEB=$(ls /var/lib/quotient-os/quotient-server-tools_*.deb | sort -V | tail -1)

# The seeded MicroK8s snap must be in place before postinst looks for it.
for _ in $(seq 1 60); do snap list microk8s >/dev/null 2>&1 && break; sleep 5; done
snap list microk8s || echo "warning: MicroK8s not seeded; configure will download it"

# First setup gives one account control of MicroK8s, which is as good as root: SUDO_USER, or else the first account in
# /etc/passwd with a person's uid. Here that is the screen's, made before the owner's. (The owner's uid says nothing: an
# installer that takes the next free one gives 59001.)
OWNER=$(awk -F: '$3 >= 1000 && $3 < 65534 && $1 != "quotient-kiosk" { print $1; exit }' /etc/passwd)
[ -n "$OWNER" ] || { echo "no owner account"; exit 1; }
mkdir -p /etc/systemd/system/quotient-configure.service.d
printf '[Service]\nEnvironment="SUDO_USER=%s"\n' "$OWNER" > /etc/systemd/system/quotient-configure.service.d/owner.conf
systemctl daemon-reload

export DEBIAN_FRONTEND=noninteractive
apt-get install -y -qq "$DEB"
touch "$MARK"
echo "=== done"
