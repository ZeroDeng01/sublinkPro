# syntax=docker/dockerfile:1

# Assumes build/ contains the prebuilt production binaries with embedded frontend assets.

FROM alpine:latest

ARG TARGETARCH
ARG TARGETVARIANT

WORKDIR /app

ENV GIN_MODE=release

# Install dependencies and cloudflared
RUN apk add --no-cache tzdata ca-certificates curl postgresql-client mariadb-client mariadb-connector-c && \
    cp /usr/share/zoneinfo/Asia/Shanghai /etc/localtime && \
    echo "Asia/Shanghai" > /etc/timezone && \
    arch="${TARGETARCH:-$(uname -m)}" && \
    variant="${TARGETVARIANT:-}" && \
    case "$arch" in \
      amd64|x86_64) cloudflared_arch="amd64" ;; \
      arm64|aarch64) cloudflared_arch="arm64" ;; \
      arm) cloudflared_arch="arm" ;; \
      armv7*|armv6*) cloudflared_arch="arm" ;; \
      386|i386|i686) cloudflared_arch="386" ;; \
      *) echo "unsupported cloudflared architecture: $arch" >&2; exit 1 ;; \
    esac && \
    if [ "$arch" = "arm" ] && [ -n "$variant" ] && [ "$variant" != "v7" ]; then \
      echo "unsupported cloudflared ARM variant: $variant" >&2; exit 1; \
    fi && \
    curl -fsSL "https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-${cloudflared_arch}" -o /usr/local/bin/cloudflared && \
    chmod +x /usr/local/bin/cloudflared && \
    cloudflared version

# Create directories
RUN mkdir -p /app/db /app/logs /app/template /app/backups && \
    chmod 777 /app/db /app/logs /app/template && chmod 1777 /app/backups

# Mount the artifacts for this step so only the selected binary enters the image layers.
RUN --mount=type=bind,source=build,target=/tmp/build \
    arch="${TARGETARCH:-$(uname -m)}" && \
    variant="${TARGETVARIANT:-}" && \
    binary_arch="${arch}${variant}" && \
    if [ "$arch" = "arm64" ]; then binary_arch="arm64"; fi && \
    if [ "$arch" = "arm" ] && [ -z "$variant" ]; then binary_arch="armv7"; fi && \
    if [ "$arch" = "386" ]; then binary_arch="x86"; fi && \
    cp "/tmp/build/sublinkPro-linux-${binary_arch}" /app/sublinkPro && \
    chmod +x /app/sublinkPro

EXPOSE 8000

CMD ["/app/sublinkPro"]
