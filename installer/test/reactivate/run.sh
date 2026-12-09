#!/bin/sh
# installer/test/reactivate/run.sh: the Pung Installer's "Switch Pung back on" against a stand-in Push (2026-12-02).
# the whole: install state with one hack off -> Switch back on (the Push's word kept) -> an "update"
# (start-up scripts, push3's hook line and the SSH host keys gone) -> found again, recognised, switched
# back on -> another machine at the same address (new keys, another word): not taken
set -e
R=$(cd "$(dirname "$0")" && pwd); W=$(cd "$R/../../.." && pwd)
# the installer for Linux, and the stand-in Push image (ubuntu, sshd, python3: CLAUDE.md, "installer/")
mkdir -p "$W/build/ra"
docker run --rm --platform linux/amd64 -v "$W":/w -v push-hack-pung-gomod:/root/go/pkg/mod -w /w/installer push-hack-pung-builder sh -c "CGO_ENABLED=0 go build -o /w/build/ra/installer ."
docker image inspect pung-fakepush-amd64 >/dev/null 2>&1 || docker build --platform linux/amd64 -t pung-fakepush-amd64 "$R"
docker rm -f fpush pc >/dev/null 2>&1 || true; docker network create ra >/dev/null 2>&1 || true
docker run -d --name fpush --hostname fpush --network ra --platform linux/amd64 -v "$R":/r pung-fakepush-amd64 sh -c 'ssh-keygen -A >/dev/null; while true; do /usr/sbin/sshd -D -e; sleep 0.5; done' >/dev/null
docker run -d --name pc --network ra --platform linux/amd64 -v "$R":/r -v "$W/build/ra":/inst pung-fakepush-amd64 sleep 100000 >/dev/null
docker exec pc sh -c 'mkdir -p /root/.ssh && ssh-keygen -q -t ed25519 -N "" -f /root/.ssh/id_ed25519'
docker exec fpush sh /r/fpush-setup.sh
docker exec pc cat /root/.ssh/id_ed25519.pub | docker exec -i fpush sh -c 'mkdir -p /root/.ssh /home/ableton/.ssh; cat >> /root/.ssh/authorized_keys; cp /root/.ssh/authorized_keys /home/ableton/.ssh/; chown -R ableton /home/ableton/.ssh'
# installed: every hack has its start-up script but riffs (switched off by something)
docker exec fpush sh -c 'for id in push-manager push-catalog pung; do printf "#!/bin/sh\necho %s \$1\n" $id > /etc/init.d/push-hack-$id; chmod 755 /etc/init.d/push-hack-$id; done; printf "#!/bin/sh\necho display \$1\n" > /etc/init.d/push-hack-push-display; chmod 755 /etc/init.d/push-hack-push-display'
echo "== 1. one hack off, the Push met for the first time"
docker exec pc python3 /r/drive.py find expect-reactivate reactivate
echo "== 2. an Ableton update: /etc is new, the SSH host keys too"
# and this computer has a key the Push never let in, tried first (pung_id_rsa comes first): the same Push must still be recognised
docker exec pc sh -c 'ssh-keygen -q -t rsa -N "" -f /root/.ssh/pung_id_rsa'
docker exec fpush sh -c 'rm -f /etc/init.d/push-hack-* /etc/rc*.d/*push-hack-*; sed -i "/push_hook/d;/push-hack: push-display/d" /etc/init.d/push3; rm -f /etc/ssh/ssh_host_*; ssh-keygen -A >/dev/null; pkill -x sshd; rm -f /tmp/yes-pressed; pkill -f "[S]O_REUSEADDR" || true'
sleep 2
docker exec pc python3 /r/drive.py find expect-updated expect-reactivate reactivate
echo "== on the stand-in Push afterwards"
docker exec fpush sh -c 'echo "start-up scripts: $(ls /etc/init.d | grep -c push-hack) | rc links: $(ls /etc/rc*.d | grep -c push-hack) | hook in push3: $(grep -c push_hook /etc/init.d/push3) | Yes pressed: $(cat /tmp/yes-pressed 2>/dev/null)"; ps -eo args | grep -E "^sleep 100000" | wc -l | sed "s/^/hack programs running: /"'
echo "== 4. Pung removed from the Push (the review of 2026-12-09, P6): its identity in any case, everything on request"
docker exec fpush sh -c 'D=/data/push-hack/data/pung; mkdir -p $D/peer $D/presets/braids /data/.vst3/Pung.vst3 /data/settings/ssh /etc/rc3.d; echo k > $D/peer/key.pem; echo {} > $D/presets/braids/Pad.json; echo x > /data/.vst3/Pung.vst3/x; echo log > /data/push-hack/logs/pung.log; ln -sf /etc/init.d/push-hack-pung /etc/rc3.d/S99push-hack-pung'
docker exec pc sh -c 'cat /root/.ssh/pung_id_rsa.pub' | docker exec -i fpush sh -c 'cat > /data/settings/ssh/authorized_keys; echo "ssh-ed25519 AAAAC3NzaOTHERKEY someone-else" >> /data/settings/ssh/authorized_keys'
docker exec pc python3 /r/drive.py find remove-push
docker exec fpush sh -c 'if test ! -e /data/push-hack/hacks/pung && test ! -e /etc/init.d/push-hack-pung && test ! -e /etc/rc3.d/S99push-hack-pung && test ! -e /data/.vst3/Pung.vst3 && test ! -e /data/push-hack/logs/pung.log && test ! -e /data/push-hack/data/pung/peer && test -f /data/push-hack/data/pung/presets/braids/Pad.json && test -d /data/push-hack/hacks/push-manager && test -e /etc/init.d/push-hack-push-manager; then echo "ok   removed: service, program, plugin, log and identity gone; sounds kept; Push Hack stays"; else echo "FAIL the removal"; fi'
docker exec fpush sh -c 'mkdir -p /data/push-hack/hacks/pung /data/push-hack/data/pung/peer && printf "#!/bin/sh\nexec sleep 100000\n" > /data/push-hack/hacks/pung/pung && chmod 755 /data/push-hack/hacks/pung/pung && printf "{\"id\":\"pung\",\"binary\":\"pung\",\"version\":\"0.8.3\",\"port\":7720}\n" > /data/push-hack/hacks/pung/hack.json && printf "#!/bin/sh\necho pung \$1\n" > /etc/init.d/push-hack-pung && chmod 755 /etc/init.d/push-hack-pung && echo k > /data/push-hack/data/pung/peer/key.pem'
docker exec pc python3 /r/drive.py find remove-push-all
docker exec fpush sh -c 'if test ! -e /data/push-hack/data/pung && grep -q OTHERKEY /data/settings/ssh/authorized_keys && ! grep -q "$(cut -d" " -f2 /dev/null)x" /data/settings/ssh/authorized_keys && test "$(wc -l < /data/settings/ssh/authorized_keys)" -eq 1; then echo "ok   everything: its data gone, this computer s key gone, another key kept"; else echo "FAIL removing everything"; cat /data/settings/ssh/authorized_keys; fi'
echo "== 3. another machine at that address: new keys, another word"
docker exec fpush sh -c 'echo 0000000000000000000000000000000000000000000000000000000000000000 > /data/push-hack/.pung-installer-id; rm -f /etc/ssh/ssh_host_*; ssh-keygen -A >/dev/null; pkill -x sshd'
sleep 2
docker exec pc python3 /r/drive.py find expect-host-changed
