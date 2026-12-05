#!/bin/bash
# Runs inside the Raspberry Pi OS image (chroot), called by build-image.sh.
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
export LC_ALL=C.UTF-8 LANG=C.UTF-8

ZEV_USER=zev
ZEV_HOME=/home/$ZEV_USER

echo "--- Base image: $(. /etc/os-release; echo "$PRETTY_NAME")"

# Do not start services while installing packages.
printf '#!/bin/sh\nexit 101\n' > /usr/sbin/policy-rc.d
chmod +x /usr/sbin/policy-rc.d
install -m 755 /opt/zev-image/systemctl-shim /usr/local/sbin/systemctl
hash -r

# Raspberry Pi OS Lite has no git; install.sh needs it (and sudo) before it starts.
apt-get update -qq
apt-get install -y -qq git sudo ca-certificates curl >/dev/null

SSH_KEYS_BEFORE=$(find /etc/ssh -maxdepth 1 -name "ssh_host_*_key" 2>/dev/null | wc -l)

# Service user for the app. No password: nobody logs in as "zev". The
# person's own login (for SSH) comes from the Raspberry Pi Imager settings.
if ! id "$ZEV_USER" >/dev/null 2>&1; then
    # System user (uid below 1000): Raspberry Pi OS treats uid 1000 as "the"
    # login user and renames it when a user is set up headless (userconf).
    useradd -r -m -d "$ZEV_HOME" -s /bin/bash -c "ZEV Billing" "$ZEV_USER"
fi
passwd -l "$ZEV_USER" >/dev/null
usermod -aG dialout "$ZEV_USER" 2>/dev/null || true

# The code of the commit being built, as a normal git checkout of main, so
# the update button in the app (git pull origin main) works as on any Pi.
mv /opt/zev-image/zev-billing "$ZEV_HOME/zev-billing"
cd "$ZEV_HOME/zev-billing"
git checkout -q -B main
chown -R "$ZEV_USER:$ZEV_USER" "$ZEV_HOME"
sudo -u "$ZEV_USER" git -C "$ZEV_HOME/zev-billing" config pull.ff only 2>/dev/null || true
# Tracking info for "git pull" without a network fetch (the commit is on GitHub
# once the image is released; the first update fetches it normally).
sudo -u "$ZEV_USER" git -C "$ZEV_HOME/zev-billing" update-ref refs/remotes/origin/main HEAD
sudo -u "$ZEV_USER" git -C "$ZEV_HOME/zev-billing" branch -q --set-upstream-to=origin/main main

# The normal installer, without questions and without pulling.
SUDO_USER="$ZEV_USER" ZEV_NONINTERACTIVE=1 ZEV_SKIP_PULL=1 \
    bash "$ZEV_HOME/zev-billing/install.sh" </dev/null

# Nothing may be left over that is specific to this build: database, login
# secret and licence id are created on the Pi's first start.
rm -f "$ZEV_HOME"/zev-billing/backend/*.db* "$ZEV_HOME"/zev-billing/backend/.jwt_secret*

# Hostname: the app answers at http://zev-billing.local (the Raspberry Pi
# Imager settings may choose another name).
echo zev-billing > /etc/hostname
sed -i 's/\braspberrypi\b/zev-billing/g' /etc/hosts
grep -q zev-billing /etc/hosts || echo "127.0.1.1	zev-billing" >> /etc/hosts
apt-get install -y -qq avahi-daemon >/dev/null
systemctl enable avahi-daemon >/dev/null 2>&1 || true

# Show where to go on the console (HDMI) and on SSH login.
cat > /etc/motd <<'MOTD'

  ZEV Billing
  Open http://zev-billing.local (or this Pi's IP address) in a browser.
  The first visit asks you to create the administrator account.

MOTD

# Make the image unique per Pi on first boot.
if [ "$SSH_KEYS_BEFORE" -eq 0 ]; then rm -f /etc/ssh/ssh_host_*; fi
truncate -s 0 /etc/machine-id
rm -f /var/lib/dbus/machine-id

# Smaller image: caches and build leftovers (updates rebuild them as needed).
apt-get clean
rm -rf /var/lib/apt/lists/*
sudo -u "$ZEV_USER" bash -lc 'export PATH=$PATH:/usr/local/go/bin; go clean -cache' || true
sudo -u "$ZEV_USER" npm cache clean --force >/dev/null 2>&1 || true
rm -rf /root/.cache /root/.npm /root/go
rm -f /usr/local/sbin/systemctl /usr/sbin/policy-rc.d
find /var/log -type f -exec truncate -s 0 {} +

# Diagnostics for the build log.
echo "--- First-boot setup units in this image:"
ls /usr/lib/systemd/system /etc/systemd/system 2>/dev/null | grep -Ei 'userconf|cloud|firstboot|resize|regenerate|sshswitch' | sort -u || true
dpkg -l cloud-init userconf-pi raspberrypi-sys-mods rpi-cloud-init-mods 2>/dev/null | grep '^ii' || true
echo "--- cmdline.txt: $(cat /boot/firmware/cmdline.txt 2>/dev/null)"
ls /boot/firmware | grep -Ei 'user-data|network-config|meta-data|firstrun|userconf' || true
echo "--- Disk use: $(du -sh /usr /home /var 2>/dev/null | tr '\n' ' ')"
echo "--- Installed:"
/usr/local/go/bin/go version || true
node --version || true
ls -la "$ZEV_HOME/zev-billing/backend/zev-billing" "$ZEV_HOME/zev-billing/frontend/dist/index.html"
