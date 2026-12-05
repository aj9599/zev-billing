#!/bin/bash
# Builds the ready-made ZEV Billing SD card image from the official
# Raspberry Pi OS Lite (64-bit) image.
#
#   sudo image/build-image.sh <raspios-lite-arm64.img.xz> <output.img>
#
# Must run as root on a 64-bit ARM Linux machine (the GitHub workflow uses
# the free ubuntu-24.04-arm runner), because the app is installed and built
# inside the image with chroot. The ZEV Billing code is taken from the
# repository this script lives in (the exact commit being built), not from
# GitHub, so a test build of a branch contains that branch.
#
# What ends up in the image:
#   - everything install.sh sets up (Go, Node.js, nginx, Mosquitto, Chromium,
#     the built app, the systemd service), installed for the system user "zev"
#   - hostname "zev-billing", so the app answers at http://zev-billing.local
#   - no admin account and no password: the app asks for one on first open
#   - no SSH login of its own: WLAN, user and SSH come from the Raspberry Pi
#     Imager settings (or plug in a network cable)
set -euo pipefail

BASE="${1:?base image (.img.xz or .img) missing}"
OUT="${2:?output image path missing}"
GROW_MB="${GROW_MB:-4096}"   # room for toolchains + build, shrunk again at the end
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(cd "$HERE/.." && pwd)"
WORK="$(mktemp -d)"
MNT="$WORK/root"
LOOP=""

[ "$EUID" -eq 0 ] || { echo "Run as root"; exit 1; }
[ "$(uname -m)" = "aarch64" ] || { echo "Needs a 64-bit ARM machine (aarch64)"; exit 1; }

cleanup() {
    set +e
    for m in boot/firmware dev/pts dev proc sys run tmp; do
        mountpoint -q "$MNT/$m" && umount -l "$MNT/$m"
    done
    mountpoint -q "$MNT" && umount -l "$MNT"
    [ -n "$LOOP" ] && losetup -d "$LOOP"
    rm -rf "$WORK"
}
trap cleanup EXIT

echo "==> Unpacking base image"
case "$BASE" in
    *.xz) xz -dc "$BASE" > "$OUT" ;;
    *)    cp "$BASE" "$OUT" ;;
esac

echo "==> Growing root partition by ${GROW_MB} MB"
truncate -s +"${GROW_MB}M" "$OUT"
parted -s "$OUT" resizepart 2 100%
LOOP=$(losetup -fP --show "$OUT")
e2fsck -fy "${LOOP}p2" || [ $? -le 1 ]
resize2fs "${LOOP}p2"

echo "==> Mounting"
mkdir -p "$MNT"
mount "${LOOP}p2" "$MNT"
mount "${LOOP}p1" "$MNT/boot/firmware"
mount --bind /dev "$MNT/dev"
mount --bind /dev/pts "$MNT/dev/pts"
mount -t proc proc "$MNT/proc"
mount -t sysfs sys "$MNT/sys"
mount -t tmpfs tmpfs "$MNT/run"
mount -t tmpfs tmpfs "$MNT/tmp"

# DNS for the chroot (restored afterwards)
RESOLV_BAK=""
if [ -e "$MNT/etc/resolv.conf" ] || [ -L "$MNT/etc/resolv.conf" ]; then
    RESOLV_BAK="$WORK/resolv.conf.orig"
    cp -P "$MNT/etc/resolv.conf" "$RESOLV_BAK"
    rm -f "$MNT/etc/resolv.conf"
fi
cp -L /etc/resolv.conf "$MNT/etc/resolv.conf"

echo "==> Copying ZEV Billing source"
mkdir -p "$MNT/opt/zev-image"
cp "$HERE/chroot-setup.sh" "$HERE/systemctl-shim" "$MNT/opt/zev-image/"
# A clean clone of the commit being built (no node_modules, no build output).
git clone -q --no-local "$REPO" "$MNT/opt/zev-image/zev-billing"
git -C "$MNT/opt/zev-image/zev-billing" remote set-url origin https://github.com/aj9599/zev-billing.git

echo "==> Installing inside the image (this takes a while)"
chroot "$MNT" /bin/bash /opt/zev-image/chroot-setup.sh

echo "==> Cleaning up"
rm -rf "$MNT/opt/zev-image"
rm -f "$MNT/etc/resolv.conf"
[ -n "$RESOLV_BAK" ] && cp -P "$RESOLV_BAK" "$MNT/etc/resolv.conf"

for m in boot/firmware dev/pts dev proc sys run tmp; do umount "$MNT/$m"; done
umount "$MNT"

echo "==> Shrinking root file system"
e2fsck -fy "${LOOP}p2" || [ $? -le 1 ]
resize2fs -M "${LOOP}p2"
BLOCKS=$(dumpe2fs -h "${LOOP}p2" 2>/dev/null | awk -F: '/^Block count/{gsub(/ /,"",$2);print $2}')
BSIZE=$(dumpe2fs -h "${LOOP}p2" 2>/dev/null | awk -F: '/^Block size/{gsub(/ /,"",$2);print $2}')
# Leave 256 MB of headroom; the Pi grows the partition to the whole card on first boot.
FS_BYTES=$(( BLOCKS * BSIZE + 256 * 1024 * 1024 ))
resize2fs "${LOOP}p2" "$(( FS_BYTES / 1024 ))K"
zerofree "${LOOP}p2" 2>/dev/null || true
START=$(partx -g -o START -n 2 "$OUT" | tr -d ' ')
END_SECTOR=$(( START + FS_BYTES / 512 - 1 ))
losetup -d "$LOOP"; LOOP=""
echo "Yes" | parted ---pretend-input-tty "$OUT" unit s resizepart 2 "$END_SECTOR" >/dev/null
truncate -s $(( (END_SECTOR + 1) * 512 )) "$OUT"

echo "==> Done: $OUT ($(du -h "$OUT" | cut -f1))"
