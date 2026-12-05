# syntax=docker/dockerfile:1

FROM golang:1.23-bookworm AS go-builder

WORKDIR /src
COPY server.go .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/pico-build-server server.go

FROM ubuntu:24.04

ENV DEBIAN_FRONTEND=noninteractive \
    PICO_SDK_PATH=/opt/pico/pico-sdk \
    PICO_EXTRAS_PATH=/opt/pico/pico-extras \
    PICO_EXAMPLES_PATH=/opt/pico/pico-examples \
    PICO_PLAYGROUND_PATH=/opt/pico/pico-playground \
    FREERTOS_KERNEL_PATH=/opt/pico/freertos-kernel

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    git \
    cmake \
    ninja-build \
    python3 \
    gcc-arm-none-eabi \
    libnewlib-arm-none-eabi \
    libstdc++-arm-none-eabi-newlib \
    build-essential \
    && rm -rf /var/lib/apt/lists/*

RUN --mount=type=cache,target=/root/.cache/git \
    git clone --depth 1 --recurse-submodules --shallow-submodules https://github.com/raspberrypi/pico-sdk.git /opt/pico/pico-sdk \
    && git clone --depth 1 --recurse-submodules --shallow-submodules https://github.com/raspberrypi/pico-extras.git /opt/pico/pico-extras \
    && git clone --depth 1 --recurse-submodules --shallow-submodules https://github.com/raspberrypi/pico-examples.git /opt/pico/pico-examples \
    && git clone --depth 1 --recurse-submodules --shallow-submodules https://github.com/raspberrypi/pico-playground.git /opt/pico/pico-playground \
    && git clone --depth 1 --recurse-submodules --shallow-submodules https://github.com/raspberrypi/freertos-kernel.git /opt/pico/freertos-kernel

COPY --from=go-builder /out/pico-build-server /usr/local/bin/pico-build-server
RUN mkdir -p /srv/builds /srv/artifacts

EXPOSE 8085
CMD ["/usr/local/bin/pico-build-server"]