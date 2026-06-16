# syntax=docker/dockerfile:1

FROM golang:1.26-bookworm AS go-builder
ARG TARGETARCH
WORKDIR /src
COPY go/go.mod go/go.sum ./
RUN go mod download
COPY go/internal ./internal
COPY go/plugins/pronunciation-mcp ./plugins/pronunciation-mcp
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} go build -trimpath -ldflags="-s -w" -o /out/pronunciation-mcp ./plugins/pronunciation-mcp

FROM scratch AS standalone-go-binary
COPY bin/pronunciation-mcp /out/pronunciation-mcp

FROM python:3.11-slim-bookworm AS runtime
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PIP_NO_CACHE_DIR=1 \
    PRONUNCIATION_PLUGIN_DIR=/app \
    PRONUNCIATION_API_HOST=127.0.0.1 \
    PRONUNCIATION_API_PORT=18765 \
    PRONUNCIATION_HTTP_HOST=0.0.0.0 \
    PRONUNCIATION_HTTP_PORT=18766 \
    PRONUNCIATION_MODEL_URL=http://127.0.0.1:18765/transcribe \
    PRONUNCIATION_LOCAL_API_URL=http://127.0.0.1:18765/transcribe \
    PRONUNCIATION_FFMPEG_BIN=ffmpeg \
    PRONUNCIATION_DIAGNOSTICS=0 \
    PRONUNCIATION_READY_REQUIRES_MODEL=0 \
    PRONUNCIATION_PRELOAD_MODEL=0 \
    PRONUNCIATION_ENABLE_WARMUP_ENDPOINT=1 \
    HF_HOME=/app/.cache/huggingface \
    TRANSFORMERS_CACHE=/app/.cache/huggingface/transformers

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        curl \
        ffmpeg \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY go/plugins/pronunciation-mcp/python/requirements.txt /app/python/requirements.txt
RUN python -m pip install --upgrade pip \
    && python -m pip install -r /app/python/requirements.txt

COPY --from=go-builder /out/pronunciation-mcp /app/bin/pronunciation-mcp
COPY go/plugins/pronunciation-mcp/plugin.json /app/plugin.json
COPY go/plugins/pronunciation-mcp/README.md /app/README.md
COPY go/plugins/pronunciation-mcp/STANDALONE.md /app/STANDALONE.md
COPY go/plugins/pronunciation-mcp/.env.example /app/.env.example
COPY go/plugins/pronunciation-mcp/python /app/python
COPY go/plugins/pronunciation-mcp/models /app/models
COPY go/plugins/pronunciation-mcp/ui/dist /app/ui/dist
COPY go/plugins/pronunciation-mcp/scripts/standalone_required_models.txt /app/scripts/standalone_required_models.txt
COPY go/plugins/pronunciation-mcp/scripts/standalone_optional_models.txt /app/scripts/standalone_optional_models.txt
COPY go/plugins/pronunciation-mcp/scripts/docker_entrypoint.sh /app/scripts/docker_entrypoint.sh

RUN chmod +x /app/bin/pronunciation-mcp /app/scripts/docker_entrypoint.sh \
    && mkdir -p /app/.cache/huggingface \
    && useradd --create-home --uid 10001 --shell /usr/sbin/nologin appuser \
    && chown -R appuser:appuser /app

USER appuser
EXPOSE 18766
HEALTHCHECK --interval=30s --timeout=5s --start-period=90s --retries=3 \
  CMD curl -fsS http://127.0.0.1:${PRONUNCIATION_HTTP_PORT:-18766}/health || exit 1

ENTRYPOINT ["/app/scripts/docker_entrypoint.sh"]
