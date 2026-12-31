# syntax=docker/dockerfile:1
ARG BASE=ghcr.io/joshualawson/dx-base:latest
FROM ${BASE}
ARG TARGETARCH
ARG NODE_VERSION=22.19.0
ARG MERMAID_CLI_VERSION=12.2.0
LABEL org.opencontainers.image.source="https://github.com/joshualawson/dx" \
      org.opencontainers.image.title="dx-mermaid"
ENV PUPPETEER_SKIP_DOWNLOAD=true \
    PUPPETEER_EXECUTABLE_PATH=/usr/bin/chromium
RUN set -eux; \
    apt-get update; apt-get install -y --no-install-recommends chromium fonts-liberation fonts-noto-color-emoji; \
    rm -rf /var/lib/apt/lists/*; \
    printf 'export CHROMIUM_FLAGS="$CHROMIUM_FLAGS --no-sandbox --disable-gpu --disable-dev-shm-usage"\nexport XDG_CONFIG_HOME=/tmp/chromium/config XDG_CACHE_HOME=/tmp/chromium/cache\n' > /etc/chromium.d/dx; \
    case "${TARGETARCH}" in amd64) arch=x64 ;; arm64) arch=arm64 ;; *) exit 1 ;; esac; \
    archive="node-v${NODE_VERSION}-linux-${arch}.tar.xz"; \
    curl -fsSL "https://nodejs.org/dist/v${NODE_VERSION}/${archive}" -o "/tmp/${archive}"; \
    curl -fsSL "https://nodejs.org/dist/v${NODE_VERSION}/SHASUMS256.txt" -o /tmp/checksums; \
    cd /tmp; grep " ${archive}\$" checksums | sha256sum -c -; \
    tar -xJf "${archive}" -C /usr/local --strip-components=1; \
    rm "${archive}" checksums; \
    npm_config_cache=/tmp/npm npm install --global "@mermaid-js/mermaid-cli@${MERMAID_CLI_VERSION}"; \
    rm -rf /tmp/npm
CMD ["bash"]
