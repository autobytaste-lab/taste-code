# syntax=docker/dockerfile:1.7

ARG GO_VERSION=1.26.2
ARG FLUTTER_VERSION=stable

FROM golang:${GO_VERSION}-bookworm AS go-build
WORKDIR /src/go
COPY go/go.mod go/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download
COPY go/ ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags='-s -w' -o /out/tastecode-web ./cmd/tastecode

FROM ghcr.io/cirruslabs/flutter:${FLUTTER_VERSION} AS flutter-build
WORKDIR /src
COPY clients/flutter/tastecode_ui/pubspec.yaml clients/flutter/tastecode_ui/pubspec.lock* ./clients/flutter/tastecode_ui/
WORKDIR /src/clients/flutter/tastecode_ui
RUN flutter config --enable-web && flutter pub get
WORKDIR /src
COPY clients/flutter/tastecode_ui ./clients/flutter/tastecode_ui
WORKDIR /src/clients/flutter/tastecode_ui
# Browser calls stay same-origin. nginx proxies /api/ to the private Go runtime.
RUN flutter build web --release --dart-define=TASTECODE_API_BASE=

FROM debian:bookworm-slim AS runtime
LABEL org.opencontainers.image.title="tastecode-web" \
      org.opencontainers.image.description="Hardened TasteCode web runtime" \
      org.opencontainers.image.source="https://github.com/autobytaste-lab/taste-code"

RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl nginx dumb-init \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd --system --gid 10001 tastecode \
 && useradd --system --uid 10001 --gid 10001 --home-dir /var/lib/tastecode --shell /usr/sbin/nologin tastecode \
 && mkdir -p /app/web /var/lib/tastecode /etc/tastecode /run/nginx /var/cache/nginx/client_temp \
 && chown -R tastecode:tastecode /var/lib/tastecode /etc/tastecode /run/nginx /var/cache/nginx \
 && rm -f /etc/nginx/sites-enabled/default

COPY --from=go-build /out/tastecode-web /usr/local/bin/tastecode-web
COPY --from=flutter-build /src/clients/flutter/tastecode_ui/build/web/ /app/web/
COPY deploy/tastecode-web/nginx/nginx.conf /etc/nginx/nginx.conf
COPY deploy/tastecode-web/scripts/entrypoint.sh /usr/local/bin/tastecode-web-entrypoint

RUN chmod 0755 /usr/local/bin/tastecode-web /usr/local/bin/tastecode-web-entrypoint \
 && chmod -R a=rX /app/web \
 && chmod 0755 /etc/nginx \
 && chmod 0644 /etc/nginx/nginx.conf

USER tastecode:tastecode

EXPOSE 8780
VOLUME ["/var/lib/tastecode", "/etc/tastecode"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD curl -fsS http://127.0.0.1:8780/api/health >/dev/null || exit 1

ENTRYPOINT ["/usr/bin/dumb-init", "--", "/usr/local/bin/tastecode-web-entrypoint"]
