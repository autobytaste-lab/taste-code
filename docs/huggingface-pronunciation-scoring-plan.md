# Hugging Face / Open-Source Pronunciation Scoring Implementation Plan

## Source requirements

This plan is based on the uploaded `Requirement.xlsx` attachment for short-answer speaking, pronunciation, and writing tasks. The requirements include:

- Speaking short-answer scoring from student audio.
- Pronunciation-only scoring for words/sentences.
- Writing short-answer scoring from typed text.
- Child-friendly feedback for Vietnamese primary-school English learners.
- API scores for:
  - `completeness_score`
  - `fluency_score`
  - `word_accuracy_score`
  - `transcript_score`
  - `pronunciation_score`
- Additional speaking/writing dimensions:
  - relevancy
  - grammar
  - correction/suggestion
- Avoid over-guessing from audio.
- Do not give high pronunciation score when the student says the wrong target word.
- Improve final-sound detection, especially `/s/`, `/t/`, `/d/`, `/k/`, `/g/`, `/p/`, `/b/`, `/m/`, `/n/`, `/ŋ/`.

## Key product decision

Do not use a single general chatbot to directly listen and grade pronunciation. General LLM/VLM audio scoring was shown in the requirement file to be inconsistent, especially for:

- wrong yes/no answers being over-scored,
- final sounds incorrectly marked missing,
- wrong target words receiving non-zero pronunciation scores.

Instead, use a multi-model acoustic + language pipeline:

```text
Audio
  -> audio validation / VAD / normalization
  -> ASR transcript model
  -> expected-answer resolver
  -> word alignment
  -> phoneme/GOP pronunciation scoring
  -> fluency metrics
  -> LLM relevancy + grammar + feedback
  -> unified JSON API response
```

## Recommended open-source model stack

### ASR transcript model

Use Hugging Face Whisper models:

- Preferred production balance: `openai/whisper-large-v3-turbo`
- Highest accuracy option: `openai/whisper-large-v3`
- Local/dev fallback: `openai/whisper-small` or `openai/whisper-medium`

ASR provides:

- transcript,
- segment/word timing where available,
- confidence/no-speech signals,
- input for relevancy and grammar scoring.

### Forced alignment / pronunciation model

Use an open-source CTC acoustic model for frame-level alignment/GOP-style scoring:

- `facebook/wav2vec2-large-960h-lv60-self`
- `facebook/wav2vec2-base-960h`
- `jonatasgrosman/wav2vec2-large-xlsr-53-english`

Optional higher-quality backend:

- Montreal Forced Aligner with English acoustic model + CMUdict.

The alignment backend must provide:

- expected word to audio-frame alignment,
- expected phoneme to audio-frame alignment,
- per-phoneme confidence/GOP-like values,
- final-consonant evidence.

### Phoneme dictionary / G2P

Use:

- `cmudict`
- `g2p-en`
- `phonemizer`
- `espeak-ng`

Resolution order:

1. CMUdict pronunciation if known.
2. G2P fallback for unknown words.
3. Convert ARPAbet/internal phonemes to IPA for display.

### LLM for relevancy, grammar, and feedback

Use an open-source instruction model:

- Preferred: `Qwen/Qwen2.5-7B-Instruct`
- Higher quality: `Qwen/Qwen2.5-14B-Instruct`
- Alternatives:
  - `meta-llama/Llama-3.1-8B-Instruct`
  - `google/gemma-2-9b-it`
  - `microsoft/Phi-3.5-mini-instruct`

The LLM should not invent pronunciation scores. It receives structured acoustic results and produces:

- relevancy score,
- grammar score,
- correction,
- child-friendly feedback,
- teacher notes.

### Optional image context model

For “Look and answer/write” tasks, prefer LMS-provided `context_description` for MVP.

Optional later model:

- `Qwen/Qwen2.5-VL-7B-Instruct`

## Required API score definitions

### `transcript_score`

Reliability of ASR transcript.

Suggested formula:

```text
transcript_score =
  0.45 * average_asr_confidence
+ 0.25 * alignment_confidence
+ 0.15 * audio_quality_score
+ 0.15 * speech_detected_score
```

If no speech is detected, return `0`.

### `completeness_score`

For read-aloud/pronunciation tasks:

```text
matched_expected_words / total_expected_words * 100
```

For open speaking tasks, evaluate whether expected meaning slots were included.

### `word_accuracy_score`

Expected-vs-spoken word match score.

Each expected word can be:

- correct,
- partial,
- substituted,
- omitted,
- inserted.

If target is `egg` and transcript is `car`:

```json
{
  "word_accuracy_score": 0,
  "completeness_score": 0,
  "pronunciation_score": 0
}
```

### `pronunciation_score`

Acoustic pronunciation quality against expected phonemes.

Suggested formula:

```text
pronunciation_score =
  0.50 * phoneme_accuracy
+ 0.20 * word_pronunciation_accuracy
+ 0.15 * final_sound_accuracy
+ 0.10 * stress_or_rhythm_score
+ 0.05 * alignment_confidence
```

Guardrail:

```text
if word_accuracy_score < 40:
    pronunciation_score <= word_accuracy_score + 10
```

### `fluency_score`

Speech flow/naturalness.

Suggested formula:

```text
fluency_score =
  0.35 * pause_score
+ 0.25 * speech_rate_score
+ 0.20 * continuity_score
+ 0.10 * hesitation_score
+ 0.10 * duration_reasonableness_score
```

For one-word tasks, return a delivery-based score with an explanatory note.

## Target APIs

### `POST /v1/learning/speaking/check`

Input:

```json
{
  "question": "Do you like milk?",
  "context_description": "",
  "expected_answer": "Yes, I do. / No, I don't.",
  "audio_base64": "...",
  "audio_mime_type": "audio/webm",
  "language": "en",
  "student_age_range": "6-11"
}
```

Required output includes:

```json
{
  "type": "speaking",
  "transcript": "Yes, I do.",
  "scores": {
    "overall_score": 94,
    "relevancy_score": 100,
    "grammar_score": 95,
    "pronunciation_score": 92,
    "completeness_score": 100,
    "fluency_score": 94,
    "word_accuracy_score": 96,
    "transcript_score": 98
  }
}
```

### `POST /v1/learning/pronunciation/check`

Input:

```json
{
  "target_text": "egg",
  "audio_base64": "...",
  "audio_mime_type": "audio/wav",
  "language": "en",
  "task_type": "word"
}
```

If student says wrong word:

```json
{
  "target_text": "egg",
  "transcript": "car",
  "scores": {
    "pronunciation_score": 0,
    "completeness_score": 0,
    "word_accuracy_score": 0,
    "transcript_score": 95,
    "fluency_score": 80
  },
  "quality_flags": {
    "possible_wrong_target_word": true
  }
}
```

### `POST /v1/learning/writing/check`

Input:

```json
{
  "question": "Where are you from? (Japan)",
  "student_answer": "I from Japan.",
  "expected_answer": "I am from Japan."
}
```

Output includes:

```json
{
  "scores": {
    "overall_score": 72,
    "relevancy_score": 95,
    "grammar_score": 60,
    "completeness_score": 90
  },
  "grammar": {
    "correction": "I am from Japan."
  }
}
```

## Implementation phases

### Phase 1 — deterministic API contract and guardrails

Goal: meet required response fields and prevent severe over-scoring.

Tasks:

- Add explicit score model fields:
  - `completeness_score`
  - `fluency_score`
  - `word_accuracy_score`
  - `transcript_score`
  - `pronunciation_score`
- Add model configuration/status endpoint fields:
  - ASR model id
  - alignment model id
  - LLM model id
  - pronunciation provider mode
  - ffmpeg availability
- Add expected-vs-transcript word alignment helper.
- Add wrong-target-word cap.
- Add low-transcript-confidence cap.
- Add final-consonant analysis scaffold.
- Add tests for `egg` vs `car`, final `/s/`, and required score fields.

Acceptance criteria:

- Pronunciation endpoint always returns the required score fields.
- Target `egg`, transcript `car` returns `word_accuracy_score = 0`, `completeness_score = 0`, `pronunciation_score = 0`.
- Speaking endpoint separates relevancy, grammar, pronunciation, completeness, fluency, word accuracy, transcript reliability.
- The system does not infer image context unless provided.

### Phase 2 — real phoneme/GOP scoring

Goal: replace heuristic pronunciation with acoustic evidence.

Tasks:

- Load CTC acoustic model from Hugging Face.
- Compute frame posterior probabilities.
- Align expected phoneme sequence to audio frames.
- Compute GOP-like phoneme score.
- Return phoneme timings and scores.
- Add final-consonant detector using acoustic frames.
- Calibrate score mapping using real children’s samples.

Acceptance criteria:

- Detect missing final `/s/` in `desks`/`yes`.
- Do not mark final `/s/` missing when acoustic evidence is present.
- Detect wrong vowel in minimal pairs.
- Detect wrong target word robustly.

### Phase 3 — child-friendly feedback

Goal: turn structured scoring into useful learner feedback.

Tasks:

- Feed acoustic/grammar/relevancy facts into LLM.
- Generate short positive feedback suitable for ages 6–11.
- Generate teacher notes.
- Support English and Vietnamese feedback language.
- Keep strict JSON schema validation.

### Phase 4 — VSTEP / longer speaking

Goal: support VSTEP-like longer responses and 10-point rubrics.

Tasks:

- Add VSTEP speaking endpoint.
- Score fluency/coherence, lexical resource, grammar, pronunciation, overall band.
- Use Whisper for transcript and Qwen 14B-class LLM for rubric scoring.
- Keep acoustic pronunciation score separate.

## Engineering guardrails

### Wrong target word cap

If expected text is exact and transcript is a different word/phrase:

```text
word_accuracy_score = 0
completeness_score = 0
pronunciation_score = 0
```

### Low transcript confidence cap

If `transcript_score < 50`:

```text
relevancy_score <= 60
grammar_score <= 60
```

### Final consonant check

For each word with final consonant, explicitly report:

```json
{
  "word": "desks",
  "expected_final_phoneme": "s",
  "final_sound_detected": true,
  "issue": null
}
```

### No context hallucination

If image/question context is required but not provided:

- do not guess image contents,
- return `needs_context = true`, or
- score only based on available text.

## Initial implementation target in this repository

The existing `go/plugins/pronunciation-mcp/python/pronunciation_api` already has:

- FastAPI routes,
- learning models,
- pronunciation provider,
- heuristic word/phoneme analysis,
- tests.

The first repository patch should therefore:

1. Add configurable model IDs for ASR/alignment/LLM/VLM.
2. Expose them through health/model status.
3. Ensure required score fields are present in pronunciation/speaking outputs.
4. Add stricter wrong-target-word guardrail for exact pronunciation tasks.
5. Add tests for the new contract.

Later patches can add the real Hugging Face CTC/GOP scorer behind the provider interface without breaking API consumers.
