FROM ubuntu:24.04

ARG BLOOD_VERSION=0.0.27

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates clang curl git lld \
    && rm -rf /var/lib/apt/lists/*

RUN arch="$(uname -m)" \
    && [ "$arch" = "aarch64" ] && arch=arm64; \
    archive="blood-${BLOOD_VERSION}-linux-${arch}.tar.gz" \
    && base="https://github.com/anomalyco/blood/releases/download/v${BLOOD_VERSION}" \
    && mkdir -p /tmp/blood /opt/blood && cd /tmp/blood \
    && curl -fsSLO "$base/$archive" && curl -fsSLO "$base/SHA256SUMS.txt" \
    && grep "  $archive\$" SHA256SUMS.txt | sha256sum -c - \
    && tar -xzf "$archive" -C /opt/blood \
    && rm -rf /tmp/blood

ENV PATH="/opt/blood:${PATH}"
