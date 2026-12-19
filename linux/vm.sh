#!/usr/bin/env bash
# The Linux guest in UTM on this Mac ("Pung Linux", docs/PUNG-LINUX.md, "Machines to test on"; the x86-64 one with
# PUNG_VM="Pung Linux x86", and PUNG_VM_IP while its guest agent does not say its address):
#
#   linux/vm.sh put [arch]     the build (build/linux/<arch>/dist and modules) into ~/.local/share/Pung/app there,
#                              and Pung started under its user service
#   linux/vm.sh ssh [cmd...]   a shell there, as its player
#   linux/vm.sh shot <png>     what its screen shows now
set -euo pipefail
cd "$(dirname "$0")/.."
VM=${PUNG_VM:-Pung Linux}
UTMCTL=/Applications/UTM.app/Contents/MacOS/utmctl
IP=${PUNG_VM_IP:-$($UTMCTL ip-address "$VM" 2>/dev/null | grep -E '^[0-9]+\.' | head -1)}
[ -n "$IP" ] || { echo "linux/vm.sh: $VM has no address (is it running?)" >&2; exit 1; }
SSH="ssh -o BatchMode=yes -o StrictHostKeyChecking=accept-new -o ConnectTimeout=5 pung@$IP"
GUI='export XDG_RUNTIME_DIR=/run/user/1000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus WAYLAND_DISPLAY=wayland-0;'
case ${1:-} in
put)
  ARCH=${2:-arm64}; OUT=build/linux/$ARCH
  [ -x $OUT/dist/pung ] && [ -f $OUT/modules/chain/dsp.so ] || { echo "build first: linux/build.sh $ARCH; linux/build.sh $ARCH modules" >&2; exit 1; }
  $SSH "$GUI"' systemctl --user stop live.pung.service 2>/dev/null; mkdir -p ~/.local/share/Pung/app'
  (cd $OUT/dist && COPYFILE_DISABLE=1 tar --no-xattrs -cf - .) | $SSH 'cd ~/.local/share/Pung/app && rm -rf overrides && tar -xf -'
  (cd $OUT && COPYFILE_DISABLE=1 tar --no-xattrs -cf - modules) | $SSH 'cd ~/.local/share/Pung/app && rm -rf modules && tar -xf -'
  # the instrument catalog beside the program, as a release carries it (linux/package-pack.py)
  if [ -f $OUT/catalog/catalog.json ]; then
    (cd $OUT && COPYFILE_DISABLE=1 tar --no-xattrs -cf - catalog) | $SSH 'cd ~/.local/share/Pung/app && rm -rf catalog && tar -xf -'
  fi
  $SSH "$GUI"' ~/.local/share/Pung/app/pung -agent install && sleep 2 && ~/.local/share/Pung/app/pung -agent status && tail -5 ~/.local/state/Pung/pung.log' ;;
ssh) shift; $SSH "$GUI $*" ;;
shot)
  # GNOME's own tool where it is there (Wayland), else the X11 display's root window (an Xfce desktop: the x86-64 guest)
  $SSH "$GUI"' if command -v gnome-screenshot >/dev/null; then gnome-screenshot -f /tmp/shot.png;
    else DISPLAY=:0 XAUTHORITY=$HOME/.Xauthority import -window root /tmp/shot.png; fi' && scp -q pung@$IP:/tmp/shot.png "${2:?a file}" ;;
*) sed -n 2,8p "$0" >&2; exit 1 ;;
esac
