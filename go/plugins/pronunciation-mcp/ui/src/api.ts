export const API_BASE = import.meta.env.VITE_LEARNING_API_BASE ?? '';

const referenceSpeechMemoryCache = new Map<string, Promise<Blob>>();
const REFERENCE_SPEECH_CACHE_NAME = 'pronunciation-reference-speech-v1';

export type Scores = Record<string, number>;

export type PhonemeScore = {
  phoneme: string;
  score: number;
  ipa?: string | null;
  start_time?: number | null;
  end_time?: number | null;
  duration?: number | null;
  frame_start?: number | null;
  frame_end?: number | null;
  frame_count?: number | null;
  gop?: number | null;
  ctc_posterior?: number | null;
  acoustic_score?: number | null;
  alignment_source?: string | null;
  scoring_source?: string | null;
  category?: 'vowel' | 'consonant' | 'other' | null;
  correct?: boolean;
  correctness?: 'correct' | 'needs_practice' | 'missing' | null;
  word?: string | null;
  word_index?: number | null;
  heard_as?: string | null;
  mouth_tip?: string | null;
  fix_guide?: string | null;
};

export type SoundGroupSummary = {
  score: number;
  sounds: PhonemeScore[];
  guide?: string | null;
};

export type PronunciationBreakdown = {
  words: WordScore[];
  sentence_phonemes?: PhonemeScore[];
  vowels?: SoundGroupSummary;
  consonants?: SoundGroupSummary;
  frame_shift_ms?: number | null;
  alignment_backend?: string | null;
  scoring_backend?: string | null;
  overall_guide?: string | null;
};

export type WordScore = {
  word: string;
  score: number;
  ipa?: string | null;
  expected_ipa?: string | null;
  start_time?: number | null;
  end_time?: number | null;
  duration?: number | null;
  acoustic_score?: number | null;
  gop?: number | null;
  ctc_posterior?: number | null;
  alignment_source?: string | null;
  scoring_source?: string | null;
  heard_as?: string | null;
  issue?: string | null;
  practice_tip?: string | null;
  minimal_pair?: string | null;
  phonemes?: PhonemeScore[];
};

export type TeacherNotes = {
  correctness?: string | null;
  detail?: string | null;
  guide?: string | null;
  voice_improvement?: string | null;
};

export type Feedback = {
  relevancy?: string | null;
  grammar?: string | null;
  suggested_correction?: string | null;
  summary?: string | null;
  pronunciation?: string | null;
  next_practice?: string | null;
  strengths?: string | null;
  things_to_improve?: string | null;
  model_answer?: string | null;
  teacher_notes?: TeacherNotes | null;
};

export type AssessmentContext = {
  question?: string | null;
  context_description?: string | null;
  expected_answer?: string | null;
  media_url?: string | null;
  rubric?: 'xlms-short-answer-v1';
};

export type RequirementContextInput = {
  contextDescription?: string;
  expectedAnswer?: string;
  mediaUrl?: string;
};

export type WritingResponse = {
  kind: 'writing';
  prompt: string;
  answer: string;
  scores: { relevancy: number; grammar: number };
  feedback: Feedback;
  context?: AssessmentContext | null;
  metadata: Record<string, unknown>;
};

export type SpeakingResponse = {
  kind: 'speaking';
  prompt: string;
  recognized_text: string;
  scores: Scores;
  feedback: Feedback;
  pronunciation_breakdown: PronunciationBreakdown;
  recording: { replay_available: boolean; content_type?: string | null; audio_bytes?: number | null };
  context?: AssessmentContext | null;
  metadata: Record<string, unknown>;
};

export type PronunciationResponse = {
  kind: 'pronunciation';
  target_text: string;
  recognized_text: string;
  scores: Scores;
  words: WordScore[];
  pronunciation_breakdown: PronunciationBreakdown;
  feedback: Feedback;
  context?: AssessmentContext | null;
  metadata: Record<string, unknown>;
};

export type LearningResponse = WritingResponse | SpeakingResponse | PronunciationResponse;

async function parseJsonResponse<T>(response: Response): Promise<T> {
  let payload: unknown = null;
  try {
    payload = await response.json();
  } catch {
    // Keep a friendly fallback below.
  }
  if (!response.ok) {
    const message =
      typeof payload === 'object' && payload && 'error' in payload
        ? (payload as { error?: { message?: string } }).error?.message
        : undefined;
    throw new Error(message ?? `Request failed with ${response.status}`);
  }
  return payload as T;
}

export async function checkWriting(prompt: string, answer: string, level: string, context: RequirementContextInput = {}) {
  const response = await fetch(`${API_BASE}/v1/learning/writing/check`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      prompt,
      answer,
      level: level || undefined,
      context_description: context.contextDescription || undefined,
      expected_answer: context.expectedAnswer || undefined,
      media_url: context.mediaUrl || undefined,
    }),
  });
  return parseJsonResponse<WritingResponse>(response);
}


function audioUploadName(prefix: string, audio: Blob) {
  const type = audio.type.split(';')[0].toLowerCase();
  if (type.includes('mp4')) return `${prefix}.m4a`;
  if (type.includes('aac')) return `${prefix}.aac`;
  if (type.includes('ogg')) return `${prefix}.ogg`;
  if (type.includes('wav')) return `${prefix}.wav`;
  return `${prefix}.webm`;
}

export async function checkSpeaking(prompt: string, audio: Blob, level: string, context: RequirementContextInput = {}) {
  const form = new FormData();
  form.append('prompt', prompt);
  if (level) form.append('level', level);
  if (context.contextDescription) form.append('context_description', context.contextDescription);
  if (context.expectedAnswer) form.append('expected_answer', context.expectedAnswer);
  if (context.mediaUrl) form.append('media_url', context.mediaUrl);
  form.append('audio', audio, audioUploadName('speaking', audio));
  const response = await fetch(`${API_BASE}/v1/learning/speaking/check`, { method: 'POST', body: form });
  return parseJsonResponse<SpeakingResponse>(response);
}

export async function checkPronunciation(targetText: string, audio: Blob, level: string, context: RequirementContextInput = {}) {
  const form = new FormData();
  form.append('target_text', targetText);
  if (level) form.append('level', level);
  if (context.contextDescription) form.append('context_description', context.contextDescription);
  if (context.mediaUrl) form.append('media_url', context.mediaUrl);
  form.append('audio', audio, audioUploadName('pronunciation', audio));
  const response = await fetch(`${API_BASE}/v1/learning/pronunciation/check`, { method: 'POST', body: form });
  return parseJsonResponse<PronunciationResponse>(response);
}

export type ReferenceVoice = 'girl' | 'boy';

function referenceSpeechCacheKey(text: string, voice: ReferenceVoice) {
  const resolvedVoice = voice === 'girl' ? 'af_heart' : 'bm_george';
  return `${API_BASE}/v1/learning/pronunciation/speech?text=${encodeURIComponent(text.trim())}&voice=${encodeURIComponent(resolvedVoice)}`;
}

function referenceSpeechRequest(text: string, voice: ReferenceVoice) {
  const resolvedVoice = voice === 'girl' ? 'af_heart' : 'bm_george';
  return new Request(`${API_BASE}/v1/learning/pronunciation/speech`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ text, voice: resolvedVoice }),
  });
}

async function fetchReferenceSpeech(text: string, voice: ReferenceVoice) {
  const request = referenceSpeechRequest(text, voice);
  const cacheKey = referenceSpeechCacheKey(text, voice);
  const cache = typeof caches === 'undefined' ? null : await caches.open(REFERENCE_SPEECH_CACHE_NAME);
  const cachedResponse = cache ? await cache.match(cacheKey) : null;
  if (cachedResponse) return cachedResponse.blob();

  const response = await fetch(request.clone());
  if (!response.ok) {
    let message = `Request failed with ${response.status}`;
    try {
      const payload = await response.json();
      message = payload?.error?.message ?? message;
    } catch {
      // Use fallback message.
    }
    throw new Error(message);
  }
  if (cache) await cache.put(cacheKey, response.clone());
  return response.blob();
}

export async function getReferenceSpeech(text: string, voice: ReferenceVoice = 'boy') {
  const key = `${voice}:${text.trim()}`;
  let cached = referenceSpeechMemoryCache.get(key);
  if (!cached) {
    cached = fetchReferenceSpeech(text, voice).catch((error) => {
      referenceSpeechMemoryCache.delete(key);
      throw error;
    });
    referenceSpeechMemoryCache.set(key, cached);
  }
  const blob = await cached;
  return blob.slice(0, blob.size, blob.type);
}

export function preloadReferenceSpeech(text: string, voice: ReferenceVoice = 'boy') {
  if (!text.trim()) return;
  void getReferenceSpeech(text, voice).catch(() => {
    // Preloading is best-effort; the Listen button will show any real error.
  });
}
