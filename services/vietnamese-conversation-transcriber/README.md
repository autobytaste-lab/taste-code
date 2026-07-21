# Vietnamese Conversation Transcriber Service

Deployable FastAPI service for Vietnamese conversational audio between two people.

- ASR model: `vinai/PhoWhisper-large`
- Speaker classification/diarization: `pyannote/speaker-diarization-3.1`
- Default speaker count: `2`
- Main API: `POST /v1/audio/conversation/transcriptions`
- OpenAI-style alias: `POST /v1/audio/transcriptions`

## Remote deployment on `192.168.100.103`

On the remote machine:

```bash
cd services/vietnamese-conversation-transcriber
cp .env.example .env
# edit .env and set HF_TOKEN. Optional: set TRANSCRIBE_API_KEY.
docker build -t vietnamese-conversation-transcriber .
docker run --rm -p 8767:8767 \
  --env-file .env \
  -v "$PWD/data:/data" \
  -e SPEAKER_ENROLLMENT_PATH=/data/speaker_enrollments.json \
  vietnamese-conversation-transcriber
```

If the remote machine has NVIDIA GPU support, run with Docker GPU access:

```bash
docker run --rm --gpus=all -p 8767:8767 \
  --env-file .env \
  -v "$PWD/data:/data" \
  -e SPEAKER_ENROLLMENT_PATH=/data/speaker_enrollments.json \
  vietnamese-conversation-transcriber
```

Note: Docker 29 on the tested GB10 host requires `--gpus=all` with `=`, not `--gpus all`.

Health check from another machine:

```bash
curl http://192.168.100.103:8767/health
```

## Browser UI

Open the service root in a browser to upload real audio and view speaker-labeled transcript segments:

- LAN: `http://192.168.100.103:8767/`
- Public tunnel: `https://speaker.autobytaste.uk/`

The UI sends the same API request as curl. If `TRANSCRIBE_API_KEY` is configured, enter that bearer token in the UI token field before uploading. The current deployed token is intentionally not embedded in the page source.

The browser result view includes:

- speaker cards with start/end timestamps
- matched staff names and voice confidence when enrolled voiceprints match
- plain text transcript
- raw JSON response
- model, duration, speaker count, processing time, and warnings

The browser page also includes staff voiceprint management controls for listing, enrolling, and deleting consented internal sales-staff reference recordings.

## Transcribe a two-person conversation

```bash
curl -X POST http://192.168.100.103:8767/v1/audio/conversation/transcriptions \
  -H "Authorization: Bearer change-me" \
  -F "file=@conversation.wav" \
  -F "target_speakers=2"
```

Response shape:

```json
{
  "ok": true,
  "model": "vinai/PhoWhisper-large",
  "speaker_count": 2,
  "text": "SPEAKER_00: ...\nSPEAKER_01: ...",
  "segments": [
    {
      "speaker": "SPEAKER_00",
      "start": 0.32,
      "end": 3.91,
      "text": "...",
      "speaker_confidence": 0.96,
      "speaker_source": "embedding_smoothing",
      "speaker_id": "hanh",
      "speaker_name": "Hạnh",
      "identity_confidence": 0.87,
      "identity_source": "voiceprint",
      "role": "sales_consultant",
      "needs_review": false
    },
    {
      "speaker": "SPEAKER_01",
      "start": 4.10,
      "end": 8.44,
      "text": "...",
      "speaker_confidence": 0.68,
      "speaker_source": "diarization",
      "role": "customer",
      "needs_review": true
    }
  ]
}
```

For plain text or SRT:

```bash
-F "response_format=text"
-F "response_format=srt"
```


## Staff voice enrollment and identification

The service can now use pre-recorded sales staff audio as enrolled voiceprints. Diarization still produces stable turn labels such as `SPEAKER_00`; after transcription, the service compares each diarized speaker against enrolled staff embeddings and annotates the result with staff identity when the acoustic match is strong enough.

Important: staff voiceprints are biometric/personal data. Get staff consent, restrict access to `SPEAKER_ENROLLMENT_PATH`, and delete enrollments when no longer needed. The feature is intended for internal sales staff, not customer identity tracking.

### Enroll a sales staff recording

Use clean, single-speaker recordings. 30 seconds is the minimum; 2–5 minutes across several samples per staff member is better. Recordings from the same call-center microphone/channel as production calls work best.

```bash
curl -X POST http://192.168.100.103:8767/v1/speakers/staff/enroll \
  -H "Authorization: Bearer change-me" \
  -F "staff_id=hanh" \
  -F "display_name=Hạnh" \
  -F "role=sales_consultant" \
  -F "file=@hanh-reference.wav"
```

Enroll multiple samples by repeating the request with the same `staff_id`; the service stores one normalized embedding per sample.

List and delete enrollments:

```bash
curl -H "Authorization: Bearer change-me" \
  http://192.168.100.103:8767/v1/speakers/staff

curl -X DELETE -H "Authorization: Bearer change-me" \
  http://192.168.100.103:8767/v1/speakers/staff/hanh
```

### Persisting voiceprints in Docker

Enrollment data must survive container restarts. Mount a host directory or Docker volume and point `SPEAKER_ENROLLMENT_PATH` into it:

```bash
mkdir -p data
chmod 700 data
docker run -d --name vietnamese-conversation-transcriber \
  --restart unless-stopped \
  --gpus=all \
  -p 8767:8767 \
  --env-file .env \
  -v "$PWD/data:/data" \
  -e SPEAKER_ENROLLMENT_PATH=/data/speaker_enrollments.json \
  vietnamese-conversation-transcriber:latest
```

Do not commit the generated `speaker_enrollments.json`; it contains biometric embeddings.

### Identity output on transcriptions

When a diarized speaker matches an enrolled voiceprint above `SPEAKER_IDENTITY_THRESHOLD`, the response includes both per-speaker and per-segment identity metadata:

```json
{
  "speakers": {
    "SPEAKER_00": {
      "speaker": "SPEAKER_00",
      "staff_id": "hanh",
      "display_name": "Hạnh",
      "role": "sales_consultant",
      "confidence": 0.87,
      "matched": true,
      "needs_review": false,
      "candidates": [
        {"staff_id": "hanh", "display_name": "Hạnh", "role": "sales_consultant", "confidence": 0.87}
      ]
    }
  },
  "segments": [
    {
      "speaker": "SPEAKER_00",
      "speaker_id": "hanh",
      "speaker_name": "Hạnh",
      "identity_confidence": 0.87,
      "identity_source": "voiceprint",
      "speaker_source": "verified",
      "role": "sales_consultant"
    }
  ]
}
```

If the best match is below threshold, the speaker remains unknown and `needs_review` is set for low-confidence identity matches.

Tuning knobs:

```bash
-e SPEAKER_ENROLLMENT_PATH=/data/speaker_enrollments.json
-e SPEAKER_IDENTITY_THRESHOLD=0.80
-e SPEAKER_IDENTITY_REVIEW_THRESHOLD=0.72
-e SPEAKER_IDENTITY_MIN_SECONDS=1.5
-e SPEAKER_IDENTITY_TOP_K=3
```

`SPEAKER_IDENTITY_THRESHOLD` should be calibrated with your own staff recordings and real sales calls. Start conservatively and keep an “unknown” fallback rather than forcing a name for every speaker.

## Accuracy notes

Speaker correctness is handled by diarization before ASR:

1. pyannote separates the recording into speaker turns with `num_speakers=2`.
2. Adjacent turns from the same speaker are merged.
3. Each speaker turn is transcribed independently with PhoWhisper Vietnamese.
4. Output uses stable labels `SPEAKER_00` and `SPEAKER_01`.

For best correctness, use a single-channel WAV/FLAC with clear voices, low background noise, and minimal overlapping speech. If diarization returns more/fewer speakers, the API includes a warning.

## Runtime notes from tested deployment

- The default ASR model is `vinai/PhoWhisper-large` and loads through the Hugging Face Transformers ASR pipeline. NeMo support remains available when `ASR_MODEL` is overridden to an NVIDIA `.nemo` model such as Parakeet.
- If `HF_TOKEN` is missing or pyannote cannot load, the API still returns `HTTP 200` with whole-file `SPEAKER_00` transcription plus a warning. Configure `HF_TOKEN` and accept the pyannote model terms on Hugging Face to enable real two-speaker diarization.
- Tested remote command used:

```bash
docker run -d --name vietnamese-conversation-transcriber \
  --restart unless-stopped \
  --gpus=all \
  -p 8767:8767 \
  -e TRANSCRIBE_API_KEY="tastecode-vietnamese-transcriber" \
  -e TARGET_SPEAKERS=2 \
  -e DEVICE=auto \
  -e MAX_UPLOAD_MB=512 \
  -v "$PWD/data:/data" \
  -e SPEAKER_ENROLLMENT_PATH=/data/speaker_enrollments.json \
  vietnamese-conversation-transcriber:latest
```



## Speaker classification confidence and 99% evaluation

The API now returns speaker-quality metadata for every segment:

- `speaker_confidence`: heuristic confidence from diarization and optional pyannote embedding smoothing.
- `speaker_source`: `diarization`, `embedding_smoothing`, `fallback`, or future verified/manual sources.
- `needs_review`: true when the label is below `SPEAKER_CONFIDENCE_REVIEW_THRESHOLD`.
- `role`: domain role when role heuristics can infer it, separate from the acoustic speaker label.
- `overlap`: reserved for overlapped-speech regions.

Optional embedding smoothing is enabled by default when `HF_TOKEN` is present and `pyannote/embedding` can load. Disable it with:

```bash
-e EMBEDDING_SMOOTHING=false
```

Tune the review threshold with:

```bash
-e SPEAKER_CONFIDENCE_REVIEW_THRESHOLD=0.72
```

To measure whether a deployment reaches the 99% target, use the evaluator with labeled gold segments:

```bash
python eval/run_eval.py predicted_response.json --gold gold_segments.json --pretty
```

Or a combined file:

```json
{
  "gold": [{"start": 0.0, "end": 1.2, "speaker": "consultant"}],
  "predicted": [{"start": 0.0, "end": 1.2, "speaker": "SPEAKER_00"}]
}
```

The evaluator maps arbitrary predicted labels to gold speakers by maximum timeline overlap and reports:

- `speaker_time_accuracy`
- `speaker_turn_accuracy`
- `speaker_confusion_rate`
- predicted→gold speaker mapping

A production 99% claim should be based on `speaker_time_accuracy >= 0.99` on representative Vietnamese conversations, with low-confidence/overlap regions either corrected or counted separately.
