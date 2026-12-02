# the stand-in Push: ubuntu 22.04 (the Push's glibc), sshd, python3; /data as on a Push
FROM ubuntu:22.04
RUN apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq openssh-server python3 wget ca-certificates init-system-helpers procps >/dev/null && rm -rf /var/lib/apt/lists/*
RUN useradd -m -s /bin/sh ableton && mkdir -p /run/sshd /data /root/.ssh /home/ableton/.ssh \
 && mkdir -p "/data/Music/Ableton/User Library" && chown -R ableton:users /data && chmod 777 /data
CMD ["/usr/sbin/sshd", "-D", "-e"]
