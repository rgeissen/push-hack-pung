# Builder for Pung on a Linux computer (docs/PUNG-LINUX.md): the Push's builder
# (docker/Dockerfile) for either processor. Ubuntu 22.04's glibc 2.35, so what is
# built here runs on Ubuntu 22.04 and later, Debian 12, Fedora 36 and later. GTK 3 and WebKitGTK 4.1 for the device
# window's helper (linux/window/pung-window.c), which a desktop has.
#   docker build --platform linux/arm64 --build-arg ARCH=arm64 -t pung-linux-builder:arm64 linux/
ARG ARCH=arm64
FROM ubuntu:22.04
ARG ARCH
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update -qq && apt-get install -qq -y --no-install-recommends \
      build-essential git ca-certificates wget pkg-config libasound2-dev python3 xxd file ninja-build \
      libgtk-3-dev libwebkit2gtk-4.1-dev libx11-dev \
    && rm -rf /var/lib/apt/lists/*
ARG GO_VERSION=1.25.4
RUN wget -q https://go.dev/dl/go${GO_VERSION}.linux-${ARCH}.tar.gz -O /tmp/go.tgz \
    && tar -C /usr/local -xzf /tmp/go.tgz && rm /tmp/go.tgz
ARG CMAKE_VERSION=3.30.5
RUN case ${ARCH} in arm64) C=aarch64 ;; *) C=x86_64 ;; esac \
    && wget -q https://github.com/Kitware/CMake/releases/download/v${CMAKE_VERSION}/cmake-${CMAKE_VERSION}-linux-$C.tar.gz -O /tmp/cmake.tgz \
    && tar -C /usr/local --strip-components=1 -xzf /tmp/cmake.tgz && rm /tmp/cmake.tgz
ENV PATH=/usr/local/go/bin:$PATH GOFLAGS=-buildvcs=false
