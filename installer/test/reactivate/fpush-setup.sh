#!/bin/sh
# the stand-in Push: hacks on /data as an installed Pung has them, Ableton's push3 script's shape
set -e
PH=/data/push-hack
for id in push-manager push-catalog pung riffs; do
  mkdir -p $PH/hacks/$id
  printf '#!/bin/sh\nexec sleep 100000\n' > $PH/hacks/$id/$id; chmod 755 $PH/hacks/$id/$id
  printf '{"id":"%s","binary":"%s","version":"1.0"}\n' $id $id > $PH/hacks/$id/hack.json
done
mkdir -p $PH/hacks/push-display $PH/logs; echo so > $PH/hacks/push-display/push_hook.so
printf '{"id":"push-display","binary":"push_hook.so"}\n' > $PH/hacks/push-display/hack.json
printf '{"id":"pung","binary":"pung","version":"0.8.3","port":7720}\n' > $PH/hacks/pung/hack.json
chown -R ableton:users $PH
cat > /etc/init.d/push3 <<'P3'
#!/bin/sh
# (a stand-in for Ableton's push3 script: its start-stop-daemon line is where Push Display's hook goes)
start() {
  L="/data/.config/Ableton/Live 13.0b29"; mkdir -p "$L"
  # Live comes back and asks to recover the Set
  echo "$(date -u +%Y-%m-%dT%H:%M:%S).000000: info: Message Box: Live unexpectedly quit while you were working on the Live Set \"Untitled.\" Would you like to recover your work?" >> "$L/Log.txt"
  start-stop-daemon --version >/dev/null 2>&1 || true
}
case "$1" in start) start;; stop) ;; restart) start;; esac
P3
chmod 755 /etc/init.d/push3
# Push3's MIDI input, and a press on it: recorded, and Live then answers on 7704
cat > /usr/local/bin/aconnect <<'A'
#!/bin/sh
echo "client 142: 'RtMidi Input Client' [type=user,pid=1]"
echo "    0 'Ableton Internal Input'"
A
cat > /usr/local/bin/aplaymidi <<'A'
#!/bin/sh
echo "$@" >> /tmp/yes-pressed
nohup python3 -c 'import socket;s=socket.socket();s.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1);s.bind(("127.0.0.1",7704));s.listen(5)
while True: c,_=s.accept(); c.close()' >/dev/null 2>&1 &
A
chmod 755 /usr/local/bin/aconnect /usr/local/bin/aplaymidi
echo setup done
