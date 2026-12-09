#!/bin/sh
# the stand-in Move's file system: what the installer and the Move's Pung look at, laid out as on a Move
set -e
useradd -m -s /bin/sh ableton
mkdir -p /run/sshd /home/ableton/.ssh && touch /home/ableton/.ssh/authorized_keys
chmod 700 /home/ableton/.ssh && chmod 600 /home/ableton/.ssh/authorized_keys && chown -R ableton /home/ableton/.ssh
ssh-keygen -A >/dev/null
S=/data/UserData/schwung
mkdir -p $S/host $S/modules/sound_generators/sfz $S/modules/sound_generators/braids $S/modules/tools $S/presets/braids \
  /data/UserData/boot-targets/schwung /opt/move
echo 1.9.5 > $S/host/version.txt
mkdir -p $S/bin && printf "#!/bin/sh\n" > $S/bin/boot-select && chmod 755 $S/bin/boot-select
echo '{"id":"sfz","name":"SFZ","component_type":"sound_generator","version":"0.6.7","assets":{"path":"instruments","label":"Sample Libraries","extensions":[".sfz",".dspreset"]}}' > $S/modules/sound_generators/sfz/module.json
echo '{"id":"braids","name":"Braids","component_type":"sound_generator","version":"0.3.0"}' > $S/modules/sound_generators/braids/module.json
echo '{"name":"Dust Pad","module":"braids","version":1,"state":{"timbre":0.4}}' > $S/presets/braids/Dust_Pad.json
# Move's own program: a sleeping process under its name (pidof MoveOriginal), and Schwung's manager on 7700
cp /bin/sleep /opt/move/MoveOriginal
cat > $S/schwung-entry.sh <<'X'
#!/bin/sh
(python3 -m http.server 7700 --directory /data/UserData/schwung >/dev/null 2>&1 </dev/null &)
exec /opt/move/MoveOriginal infinity
X
# Schwung's restart: Move's processes ended, the selector started again (it runs the default target)
cat > $S/restart-move.sh <<'X'
#!/bin/sh
pkill -x MoveOriginal
sleep 1
(setsid /opt/move/Move >/dev/null 2>&1 </dev/null &)
X
# the selector: the registry's default target, else Schwung
cat > /opt/move/Move <<'X'
#!/bin/sh
# Boot selector (the banner Schwung's own selector carries: an Ableton update puts a Move's own binary back)
t=$(head -n 1 /data/UserData/boot-targets/default 2>/dev/null); [ -n "$t" ] || t=schwung
e=$(sed -n 's/.*"exec"[ \t]*:[ \t]*"\([^"]*\)".*/\1/p' /data/UserData/boot-targets/$t/boot.json 2>/dev/null | head -n 1)
[ -n "$e" ] && [ -x "$e" ] && exec "$e"
exec /data/UserData/schwung/schwung-entry.sh
X
printf '{\n  "name": "Schwung",\n  "exec": "%s/schwung-entry.sh"\n}\n' $S > /data/UserData/boot-targets/schwung/boot.json
# a player's own start before Pung Sync (as Movy, a standalone tool, is on the owner's Move): the removal gives it back
mkdir -p /data/UserData/boot-targets/movy
printf '{\n  "name": "Movy",\n  "exec": "%s/schwung-entry.sh"\n}\n' $S > /data/UserData/boot-targets/movy/boot.json
printf movy > /data/UserData/boot-targets/default
# a Pung Sync folder left from an install before Schwung was uninstalled: what it remembers as removed is forgotten
mkdir -p /data/UserData/pung/peer && echo '{"stale":true}' > /data/UserData/pung/peer/known.json
chmod 755 $S/schwung-entry.sh $S/restart-move.sh /opt/move/Move
chown -R ableton /data/UserData
cat > /fmove/start.sh <<'X'
#!/bin/sh
/usr/sbin/sshd
su ableton -c '(setsid /opt/move/Move >/dev/null 2>&1 </dev/null &)'
exec python3 /fmove/movemanager.py
X
