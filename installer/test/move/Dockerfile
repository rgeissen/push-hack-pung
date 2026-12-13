# A stand-in Ableton Move with Schwung, for the Pung Installer's Move target (run.sh): SSH as ableton, a
# fake Move Manager on port 80 (movemanager.py: the page, the six-digit code, the key), Schwung's folders,
# its entry and restart script, and the Move's boot selector reading Schwung's registry of boot targets.
# arm64: the Move's own Pung runs in it as it does on a Move. Nothing of Ableton's or Schwung's code is in the image:
# Schwung's manager (MIT), which runs Pung Sync as a module's background service, is built by run.sh from a Schwung
# checkout and mounted at /fmove/bin when the stand-in runs.
FROM --platform=linux/arm64 ubuntu:22.04
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      openssh-server python3 wget procps iproute2 ca-certificates && rm -rf /var/lib/apt/lists/*
COPY fmove-setup.sh movemanager.py /fmove/
RUN sh /fmove/fmove-setup.sh
CMD ["sh", "/fmove/start.sh"]
