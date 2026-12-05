FROM golang:1.23-bookworm AS go-builder

WORKDIR /src
COPY server.go .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/pico-build-server server.go

FROM ubuntu:24.04

ENV DEBIAN_FRONTEND=noninteractive
ENV PICO_SDK_PATH=/opt/pico/pico-sdk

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

RUN git clone --depth 1 https://github.com/raspberrypi/pico-sdk.git /opt/pico/pico-sdk \
    && git -C /opt/pico/pico-sdk submodule update --init --depth 1

COPY --from=go-builder /out/pico-build-server /usr/local/bin/pico-build-server
RUN mkdir -p /srv/builds /srv/artifacts

EXPOSE 8085
CMD ["/usr/local/bin/pico-build-server"]
