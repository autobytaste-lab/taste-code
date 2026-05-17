# TasteCode MLX Whisper Service

Local Apple Silicon speech-to-text sidecar for TasteCode microphone input.

## Run

```bash
cd go/plugins/voice/services/whisper_mlx
./run.sh
```

Defaults:

- model: `mlx-community/whisper-large-v3-turbo`
- host: `127.0.0.1`
- port: `8766`

Override with environment variables:

```bash
WHISPER_MLX_PORT=8766 \
WHISPER_MLX_MODEL=mlx-community/whisper-large-v3-turbo \
./run.sh
```

## API

Health:

```bash
curl http://127.0.0.1:8766/health
```

Transcribe:

```bash
curl -s \
  -F "file=@speech.webm" \
  -F "language=auto" \
  http://127.0.0.1:8766/v1/audio/transcriptions
```

TasteCode proxies this service from `/api/voice/transcribe`.
