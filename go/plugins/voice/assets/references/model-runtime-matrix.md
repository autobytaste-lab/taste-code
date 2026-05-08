# Model Runtime Matrix

| Area | Lightweight MVP | Advanced Optional | Notes |
|---|---|---|---|
| STT | openai-whisper small/base | faster-whisper, whisperx | WhisperX may need more setup/GPU. |
| TTS | edge-tts | kokoro | Edge-TTS is easiest for MVP. |
| Voice clone | planning only | F5-TTS, E2-TTS, CosyVoice | Require consent gate and large model warnings. |
| Translation | deep-translator | Azure Translator | Redact keys. |
| Separation | planning only | Demucs | Can be slow/heavy. |
| Media | ffmpeg, yt-dlp | muxing pipelines | Keep outputs in workspace. |
