import { useEffect, useMemo, useRef, useState } from 'react';
import {
  API_BASE,
  LearningResponse,
  PhonemeScore,
  PronunciationBreakdown,
  WordScore,
  checkPronunciation,
  checkSpeaking,
  checkWriting,
  getReferenceSpeech,
  preloadReferenceSpeech,
  ReferenceVoice,
  RequirementContextInput,
} from './api';

type Tab = 'writing' | 'speaking' | 'pronunciation';
type BusyKind = 'checking' | 'recording' | 'listening' | null;

const tabInfo: Record<Tab, { icon: string; title: string; subtitle: string; action: string }> = {
  writing: {
    icon: '✍️',
    title: 'Writing Coach',
    subtitle: 'Write a short answer and get simple English feedback.',
    action: 'Check my writing',
  },
  speaking: {
    icon: '🎙️',
    title: 'Speaking Coach',
    subtitle: 'Record your answer and get speaking plus pronunciation feedback.',
    action: 'Check my speaking',
  },
  pronunciation: {
    icon: '🔊',
    title: 'Pronunciation Practice',
    subtitle: 'Listen, repeat, and see which words need more practice.',
    action: 'Check pronunciation',
  },
};

const busyText: Record<Exclude<BusyKind, null>, string> = {
  checking: 'Checking your answer… this can take a moment on local models.',
  recording: 'Recording… speak clearly, then press Stop.',
  listening: 'Preparing native speaker audio…',
};


const recordingMimeCandidates = [
  'audio/webm;codecs=opus',
  'audio/webm',
  'audio/mp4;codecs=mp4a.40.2',
  'audio/mp4',
  'audio/aac',
  'audio/ogg;codecs=opus',
  'audio/ogg',
];

function chooseRecordingMimeType() {
  if (typeof MediaRecorder === 'undefined' || typeof MediaRecorder.isTypeSupported !== 'function') {
    return '';
  }
  return recordingMimeCandidates.find((type) => MediaRecorder.isTypeSupported(type)) ?? '';
}

function audioMimeLabel(type: string) {
  if (!type) return 'browser default audio';
  return type.split(';')[0].replace('audio/', '').toUpperCase();
}

const pronunciationExamples = [
  'Do you like cookies?',
  'I like pizza because it is delicious.',
  'The teacher speaks very clearly.',
  'Thank you for helping me today.',
  'I think this weather is good.',
  'Three students practice English.',
  'Sheep are on the green hill.',
  'The ship is near the beach.',
  'My mother makes rice for dinner.',
  'I drink coffee after lunch.',
  'The world is very beautiful.',
  'Please bring clean clothes.',
  'I am hungry and want soup.',
  'My friend lives near school.',
  'This chocolate is really good.',
  'Can you say apple and bag?',
  'The bird is on the water.',
  'I speak with my teacher.',
  'Cheap cheese is not always good.',
  'Hello, I want to practice pronunciation.',
];


type WritingExample = {
  title?: string;
  prompt: string;
  answer: string;
  level: string;
  contextDescription?: string;
  expectedAnswer?: string;
  mediaUrl?: string;
};

type SpeakingExample = {
  title: string;
  prompt: string;
  level: string;
  contextDescription?: string;
  expectedAnswer?: string;
  mediaUrl?: string;
};

const requirementWritingExamples: WritingExample[] = [
  { title: 'Bicycle short answer', prompt: '- How do you go to the museum?\n- ____________________ (bicycle)\nExample: I go by train.', answer: 'by bicycle', expectedAnswer: 'I go by bicycle.', level: 'A1' },
  { title: 'From Japan', prompt: 'Where are you from? (Japan)', answer: 'I from Japan.', expectedAnswer: 'I am from Japan.', level: 'A1' },
  { title: 'Brazil yes/no', prompt: 'Is she from Brazil? (✗)', answer: 'No, she is.', expectedAnswer: 'No, she is not.', level: 'A1' },
  { title: 'Opposite sentence', prompt: 'Write a sentence using these words: cinema / opposite / school', answer: 'The cinema is opposite to the school', expectedAnswer: 'The cinema is opposite the school.', level: 'A2' },
  { title: 'Younger comparison', prompt: 'Write a sentence using these words: I / young / my brother', answer: 'I’m younger than my brother.', expectedAnswer: 'I am younger than my brother.', level: 'A2' },
  { title: 'Starts with fl', prompt: 'Write a word that starts with "fl"', answer: 'flow', expectedAnswer: 'A word beginning with fl, such as flower, fly, or flag.', level: 'A1' },
  { title: 'Past milk question', prompt: 'Did you drink milk last night?', answer: 'No, I didn’t, but my brother does.', expectedAnswer: 'No, I didn’t. / Yes, I did.', level: 'A2' },
  { title: 'Elephant vs mouse', prompt: 'Make a comparison: elephant vs mouse', answer: 'An elephant is biger than a mouse.', expectedAnswer: 'An elephant is bigger than a mouse.', level: 'A2' },
  { title: 'Rainforest animals', prompt: 'Brazil is a big country in South America. It has the Amazon rainforest. Many animals live there: jaguars, monkeys, parrots, and snakes. The Amazon River is also home to pink dolphins.\n\nQuestion: Name two animals that live in the rainforest.', answer: 'jaguars and monkeys', expectedAnswer: 'Jaguars and monkeys live in the rainforest.', level: 'A2' },
  { title: 'Look and write: zebra', prompt: 'What animal is it?', answer: "It's a zebra.", expectedAnswer: "It's a zebra.", mediaUrl: 'https://cdn-stg1.xlms.vn/public/LMS images/WW 2/1755231590-zz_zebra.jpg', level: 'A1' },
];

const requirementSpeakingExamples: SpeakingExample[] = [
  { title: 'Yes/no: milk', prompt: 'Do you like milk?', expectedAnswer: 'Yes, I do. / No, I don’t.', contextDescription: 'Short answer speaking question. Student may answer yes/no, a phrase, or a short sentence.', level: 'A1' },
  { title: 'Picture: Is it a doll?', prompt: 'Is it a doll?', expectedAnswer: 'No, it is not. / It is a train.', contextDescription: 'Teacher shows a picture of a train and asks if it is a doll. The expected meaning is no.', mediaUrl: 'https://cdn-stg1.xlms.vn/public/LMS images/WW 1/ww1-_lms_(1200_x_700_mm)/train.png', level: 'A1' },
  { title: 'Picture: What are these?', prompt: 'What are these?', expectedAnswer: 'They are keyboards.', contextDescription: 'The answer should be a full sentence using “They are” and contain the target object from the picture.', mediaUrl: 'https://cdn-stg1.xlms.vn/public/LMS images/SMT 3/1753839526-these_are_your_keyboard.png', level: 'A1' },
  { title: 'AI test: car picture', prompt: 'Is it a ball?', expectedAnswer: 'No, it is not.', contextDescription: 'Teacher shows a picture of a car and asks the student to confirm whether it is a ball. The expected answer is no. Do not infer yes from unclear audio.', level: 'A1' },
  { title: 'Cookies', prompt: 'Do you like cookies?', expectedAnswer: 'Yes, I do. / No, I don’t.', contextDescription: 'Short answer speaking question.', level: 'A1' },
];

const demoWritingExamples: WritingExample[] = [
  ...requirementWritingExamples,
  {
    prompt: 'Describe your favorite food.',
    answer: 'My favorite food is pizza because it is delicious.',
    level: 'A2',
  },
  {
    prompt: 'Write about your best friend.',
    answer: 'My best friend is kind and funny. We play games after school.',
    level: 'A2',
  },
  {
    prompt: 'What do you do every morning?',
    answer: 'Every morning I brush my teeth, eat breakfast, and go to school.',
    level: 'A2',
  },
  {
    prompt: 'Describe your classroom.',
    answer: 'My classroom is bright and clean. There are many desks and a big board.',
    level: 'A2',
  },
  {
    prompt: 'Write about your family.',
    answer: 'I live with my parents and my sister. My family helps me every day.',
    level: 'A2',
  },
  {
    prompt: 'What is your favorite animal? Why?',
    answer: 'My favorite animal is a dog because it is friendly and smart.',
    level: 'A2',
  },
  {
    prompt: 'Describe the weather today.',
    answer: 'Today is sunny and warm. I want to play outside with my friends.',
    level: 'A1',
  },
  {
    prompt: 'Write about a fun weekend.',
    answer: 'Last weekend I visited my grandmother. We cooked lunch and watched a movie.',
    level: 'A2',
  },
  {
    prompt: 'What sport do you like?',
    answer: 'I like football because it is exciting. I play with my friends on Sunday.',
    level: 'A2',
  },
  {
    prompt: 'Describe your favorite place.',
    answer: 'My favorite place is the library because it is quiet and has many books.',
    level: 'A2',
  },
  {
    prompt: 'Write an invitation to your birthday party.',
    answer: 'Please come to my birthday party on Saturday. We will eat cake and play games.',
    level: 'A2',
  },
  {
    prompt: 'Tell your teacher why you were late.',
    answer: 'I am sorry I was late. The bus arrived late this morning.',
    level: 'A2',
  },
  {
    prompt: 'Write about a person you admire.',
    answer: 'I admire my mother because she works hard and always teaches me good things.',
    level: 'B1',
  },
  {
    prompt: 'Should students do homework every day?',
    answer: 'I think students should do some homework every day because practice helps them remember lessons.',
    level: 'B1',
  },
  {
    prompt: 'Describe a problem at school and a solution.',
    answer: 'Some students throw trash on the floor. We should put more bins in the classroom.',
    level: 'B1',
  },
  {
    prompt: 'Write a short email asking for help.',
    answer: 'Dear teacher, I do not understand the homework. Could you please explain question three to me?',
    level: 'B1',
  },
  {
    prompt: 'Compare city life and country life.',
    answer: 'City life is busy and convenient, but country life is quieter and has cleaner air.',
    level: 'B1',
  },
  {
    prompt: 'Give advice to a friend who is nervous before a test.',
    answer: 'You should sleep early, review the main points, and take deep breaths before the test.',
    level: 'B1',
  },
  {
    prompt: 'Write about your dream job.',
    answer: 'My dream job is to be a doctor because I want to help sick people feel better.',
    level: 'B1',
  },
  {
    prompt: 'Do you prefer studying alone or with friends?',
    answer: 'I prefer studying with friends because we can share ideas and help each other understand difficult lessons.',
    level: 'B1',
  },
];

function scoreTone(score: number) {
  if (score >= 85) return 'great';
  if (score >= 70) return 'good';
  return 'practice';
}

function scoreLabel(score: number) {
  if (score >= 85) return 'Great';
  if (score >= 70) return 'Good';
  return 'Practice';
}

function phonemeCorrectLabel(sound: PhonemeScore) {
  if (sound.correct || sound.correctness === 'correct') return 'Correct';
  if (sound.correctness === 'missing') return 'Missing';
  return 'Practice';
}

function formatTimeRange(start?: number | null, end?: number | null) {
  if (typeof start !== 'number' || typeof end !== 'number') return null;
  return `${start.toFixed(2)}–${end.toFixed(2)}s`;
}

function formatPosterior(value?: number | null) {
  if (typeof value !== 'number') return null;
  return `${Math.round(value * 100)}%`;
}

function formatWordPhonemes(word: WordScore) {
  const phonemes = word.phonemes
    ?.map((sound) => sound.ipa || sound.phoneme)
    .filter((sound): sound is string => Boolean(sound));
  return phonemes?.length ? phonemes.join(' · ') : null;
}

function ScoreCard({ name, score }: { name: string; score: number }) {
  const tone = scoreTone(score);
  return (
    <div className={`score-card ${tone}`}>
      <div className="score-head">
        <span>{name}</span>
        <strong>{score}</strong>
      </div>
      <div className="score-track" aria-label={`${name} ${score} percent`}>
        <span style={{ width: `${score}%` }} />
      </div>
      <small>{scoreLabel(score)}</small>
    </div>
  );
}


function SoundGroup({ title, sounds, score, guide }: { title: string; sounds: PhonemeScore[]; score: number; guide?: string | null }) {
  if (!sounds.length && !guide) return null;
  return (
    <section className="sound-group-card">
      <div className="sound-group-head">
        <div>
          <h4>{title}</h4>
          <p>{guide}</p>
        </div>
        <strong className={scoreTone(score)}>{score}</strong>
      </div>
      {!!sounds.length && (
        <div className="sound-fix-list">
          {sounds.map((sound, index) => (
            <article key={`${title}-${sound.phoneme}-${index}`} className={`sound-fix ${scoreTone(sound.score)}`}>
              <div className="sound-fix-top">
                <code>/{sound.ipa || sound.phoneme}/</code>
                <b>{sound.score}</b>
              </div>
              <small>{phonemeCorrectLabel(sound)} · {sound.category || 'sound'}{sound.word ? ` · in “${sound.word}”` : ''}{sound.heard_as ? ` · heard near “${sound.heard_as}”` : ''}</small>
              {(sound.frame_start !== undefined || sound.gop !== undefined || sound.ctc_posterior !== undefined || sound.acoustic_score !== undefined) && (
                <small>
                  {formatTimeRange(sound.start_time, sound.end_time) || 'frame-level'}
                  {typeof sound.frame_start === 'number' && typeof sound.frame_end === 'number' ? ` · frames ${sound.frame_start}-${sound.frame_end}` : ''}
                  {typeof sound.gop === 'number' ? ` · GOP ${sound.gop.toFixed(2)}` : ''}
                  {formatPosterior(sound.ctc_posterior) ? ` · CTC ${formatPosterior(sound.ctc_posterior)}` : ''}
                  {typeof sound.acoustic_score === 'number' ? ` · acoustic ${sound.acoustic_score}` : ''}
                </small>
              )}
              {(sound.fix_guide || sound.mouth_tip) && <p>{sound.fix_guide || sound.mouth_tip}</p>}
            </article>
          ))}
        </div>
      )}
    </section>
  );
}

function SoundBreakdown({ breakdown }: { breakdown?: PronunciationBreakdown | null }) {
  if (!breakdown || (!breakdown.vowels && !breakdown.consonants && !breakdown.overall_guide && !breakdown.sentence_phonemes?.length)) return null;
  const sentencePhonemes = breakdown.sentence_phonemes ?? breakdown.words.flatMap((word) => word.phonemes ?? []);
  return (
    <div className="sound-breakdown">
      <div className="section-head">
        <div>
          <h3>Phoneme detail from your voice</h3>
          <p>Vowel and consonant scores show which mouth shapes and word endings need practice.</p>
        </div>
        <span className="ipa-badge">Sounds</span>
      </div>
      {(breakdown.alignment_backend || breakdown.scoring_backend || breakdown.frame_shift_ms) && (
        <p className="overall-guide">
          Alignment: {breakdown.alignment_backend || 'estimated'} · Scoring: {breakdown.scoring_backend || 'GOP/CTC'}
          {breakdown.frame_shift_ms ? ` · frame shift ${breakdown.frame_shift_ms}ms` : ''}
        </p>
      )}
      {breakdown.overall_guide && <p className="overall-guide">{breakdown.overall_guide}</p>}
      {!!sentencePhonemes.length && (
        <section className="sentence-phonemes">
          <h4>Correct phonemes in the example sentence</h4>
          <p>Each sound from the example sentence is marked Correct, Practice, or Missing based on your recording.</p>
          <div className="sentence-sound-grid">
            {sentencePhonemes.map((sound, index) => (
              <span key={`${sound.word || 'sentence'}-${sound.phoneme}-${index}`} className={`sentence-sound ${scoreTone(sound.score)}`} title={sound.fix_guide || sound.mouth_tip || undefined}>
                <code>/{sound.ipa || sound.phoneme}/</code>
                <small>{sound.word ? `${sound.word} · ` : ''}{phonemeCorrectLabel(sound)}</small>
              </span>
            ))}
          </div>
        </section>
      )}
      <SoundGroup title="Vowels" score={breakdown.vowels?.score ?? 0} sounds={breakdown.vowels?.sounds ?? []} guide={breakdown.vowels?.guide} />
      <SoundGroup title="Consonants" score={breakdown.consonants?.score ?? 0} sounds={breakdown.consonants?.sounds ?? []} guide={breakdown.consonants?.guide} />
    </div>
  );
}

function Words({ words }: { words: WordScore[] }) {
  if (!words.length) return null;
  const sortedWords = [...words].sort((a, b) => a.score - b.score);
  return (
    <div className="word-list">
      <div className="section-head">
        <div>
          <h3>IPA-aware word practice</h3>
          <p>Pronunciation detail is shown first: IPA, heard word, sound tips, and minimal pairs. Grammar is secondary here.</p>
        </div>
        <span className="ipa-badge">IPA</span>
      </div>
      <div className="word-cards">
        {sortedWords.map((word, index) => {
          const phonemeText = formatWordPhonemes(word);
          return (
            <article key={`${word.word}-${index}`} className={`word-detail ${scoreTone(word.score)}`}>
              <div className="word-detail-head">
                <div>
                  <h4>{word.word}</h4>
                  {(word.expected_ipa || word.ipa) && <code>/{word.expected_ipa || word.ipa}/</code>}
                </div>
                <strong>{word.score}</strong>
              </div>
              {phonemeText && (
                <p className="phoneme-line">
                  <b>Phonemes:</b> <code>/{phonemeText}/</code>
                </p>
              )}
              {formatTimeRange(word.start_time, word.end_time) && <p><b>Aligned time:</b> {formatTimeRange(word.start_time, word.end_time)} · {word.alignment_source || 'frame alignment'}</p>}
              {(typeof word.gop === 'number' || typeof word.ctc_posterior === 'number' || typeof word.acoustic_score === 'number') && (
                <p><b>Acoustic:</b> {typeof word.acoustic_score === 'number' ? `${word.acoustic_score}/100` : 'n/a'}{typeof word.gop === 'number' ? ` · GOP ${word.gop.toFixed(2)}` : ''}{formatPosterior(word.ctc_posterior) ? ` · CTC ${formatPosterior(word.ctc_posterior)}` : ''} · {word.scoring_source || 'GOP/CTC'}</p>
              )}
              {word.heard_as && <p><b>Heard as:</b> {word.heard_as}</p>}
              {word.issue && <p><b>Focus:</b> {word.issue}</p>}
              {word.practice_tip && <p><b>Mouth tip:</b> {word.practice_tip}</p>}
              {word.minimal_pair && <p><b>Minimal pair:</b> {word.minimal_pair}</p>}
              {!!word.phonemes?.length && (
                <div className="sound-row" aria-label={`Phonemes for ${word.word}`}>
                  {word.phonemes.map((sound, soundIndex) => (
                    <span key={`${word.word}-${sound.phoneme}-${soundIndex}`} className={`sound-chip ${scoreTone(sound.score)}`} title={sound.mouth_tip || undefined}>
                      <small>Phoneme</small> <code>/{sound.ipa || sound.phoneme}/</code> <small>{sound.category?.[0]?.toUpperCase()} · {phonemeCorrectLabel(sound)}{typeof sound.gop === 'number' ? ` · GOP ${sound.gop.toFixed(1)}` : ''}</small> <b>{sound.score}</b>
                    </span>
                  ))}
                </div>
              )}
            </article>
          );
        })}
      </div>
    </div>
  );
}

function ResultPanel({ result }: { result: LearningResponse | null }) {
  if (!result) {
    return (
      <aside className="empty-state">
        <span>🌱</span>
        <h2>Your feedback will appear here</h2>
        <p>Choose a practice mode, follow the steps, and press the green check button.</p>
      </aside>
    );
  }

  const scores = Object.entries(result.scores);
  const feedback = result.feedback;
  const breakdown = result.kind === 'speaking' || result.kind === 'pronunciation' ? result.pronunciation_breakdown : null;
  const words = result.kind === 'speaking' ? result.pronunciation_breakdown.words : result.kind === 'pronunciation' ? result.words : [];

  return (
    <aside className="result-panel">
      <div className="result-title">
        <span>✅</span>
        <div>
          <h2>Feedback ready</h2>
          <p>Use the cards below to decide what to practice next.</p>
        </div>
      </div>

      {'recognized_text' in result && (
        <div className="transcript">
          <small>We heard</small>
          <p>{result.recognized_text || 'No clear speech detected.'}</p>
        </div>
      )}

      <div className="score-grid">
        {scores.map(([name, score]) => (
          <ScoreCard key={name} name={name.replace(/_/g, ' ')} score={score} />
        ))}
      </div>

      <div className="feedback-box">
        <h3>Teacher notes</h3>
        {feedback.teacher_notes && (
          <div className="teacher-note-grid">
            {feedback.teacher_notes.correctness && (
              <section className="teacher-note-card">
                <b>Correctness</b>
                <p>{feedback.teacher_notes.correctness}</p>
              </section>
            )}
            {feedback.teacher_notes.detail && (
              <section className="teacher-note-card">
                <b>Detail</b>
                <p>{feedback.teacher_notes.detail}</p>
              </section>
            )}
            {feedback.teacher_notes.guide && (
              <section className="teacher-note-card">
                <b>Guide to speak correctly</b>
                <p>{feedback.teacher_notes.guide}</p>
              </section>
            )}
            {feedback.teacher_notes.voice_improvement && (
              <section className="teacher-note-card">
                <b>How to improve your voice</b>
                <p>{feedback.teacher_notes.voice_improvement}</p>
              </section>
            )}
          </div>
        )}
        {feedback.summary && <p>{feedback.summary}</p>}
        {feedback.relevancy && <p><b>Answer:</b> {feedback.relevancy}</p>}
        {feedback.grammar && result.kind === 'writing' && <p><b>Grammar:</b> {feedback.grammar}</p>}
        {'pronunciation' in feedback && feedback.pronunciation && <p><b>Pronunciation:</b> {feedback.pronunciation}</p>}
        {'next_practice' in feedback && feedback.next_practice && <p><b>Next practice:</b> {feedback.next_practice}</p>}
        {feedback.suggested_correction && <p><b>Try saying:</b> “{feedback.suggested_correction}”</p>}
      </div>

      <SoundBreakdown breakdown={breakdown} />
      <Words words={words} />
    </aside>
  );
}

export function App() {
  const [tab, setTab] = useState<Tab>('pronunciation');
  const writingExamples = demoWritingExamples;
  const [prompt, setPrompt] = useState(writingExamples[0].prompt);
  const [answer, setAnswer] = useState(writingExamples[0].answer);
  const [targetText, setTargetText] = useState('Do you like cookies?');
  const [contextDescription, setContextDescription] = useState('Short-answer assessment. Check relevancy against the question/context and do not over-guess unclear audio.');
  const [expectedAnswer, setExpectedAnswer] = useState('Yes, I do. / No, I don’t.');
  const [mediaUrl, setMediaUrl] = useState('');
  const [referenceVoice, setReferenceVoice] = useState<ReferenceVoice>('boy');
  const [level, setLevel] = useState('A2');
  const [audioBlob, setAudioBlob] = useState<Blob | null>(null);
  const [audioUrl, setAudioUrl] = useState('');
  const [audioMimeType, setAudioMimeType] = useState('');
  const [result, setResult] = useState<LearningResponse | null>(null);
  const [writingIndex, setWritingIndex] = useState(0);
  const [speakingIndex, setSpeakingIndex] = useState(0);
  const [pronunciationIndex, setPronunciationIndex] = useState(0);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState<BusyKind>(null);
  const recorder = useRef<MediaRecorder | null>(null);
  const recordingStream = useRef<MediaStream | null>(null);
  const chunks = useRef<Blob[]>([]);

  const info = tabInfo[tab];
  const progress = useMemo(() => {
    if (busy === 'recording') return 45;
    if (busy === 'listening') return 65;
    if (busy === 'checking') return 82;
    if (result) return 100;
    return tab === 'writing' ? 30 : audioBlob ? 65 : 25;
  }, [audioBlob, busy, result, tab]);

  function stopRecordingTracks() {
    recordingStream.current?.getTracks().forEach((track) => track.stop());
    recordingStream.current = null;
  }

  function clearRecording() {
    setAudioBlob(null);
    setAudioMimeType('');
    setAudioUrl((oldUrl) => {
      if (oldUrl) URL.revokeObjectURL(oldUrl);
      return '';
    });
  }

  useEffect(() => {
    return () => {
      if (recorder.current?.state === 'recording') {
        recorder.current.stop();
      }
      recorder.current = null;
      stopRecordingTracks();
      if (audioUrl) URL.revokeObjectURL(audioUrl);
    };
  }, [audioUrl]);

  useEffect(() => {
    pronunciationExamples.forEach((example) => preloadReferenceSpeech(example, referenceVoice));
  }, [referenceVoice]);

  useEffect(() => {
    preloadReferenceSpeech(targetText, referenceVoice);
  }, [targetText, referenceVoice]);

  async function run(action: () => Promise<LearningResponse>) {
    setError('');
    setBusy('checking');
    try {
      setResult(await action());
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  }

  async function startRecording() {
    setError('');
    setResult(null);
    clearRecording();
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === 'undefined') {
      setError('Recording is not supported in this browser. Please use Safari 14.1+, Chrome, Edge, or Firefox over HTTPS.');
      return;
    }
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true },
      });
      recordingStream.current = stream;
      chunks.current = [];
      const preferredMimeType = chooseRecordingMimeType();
      const mediaRecorder = preferredMimeType ? new MediaRecorder(stream, { mimeType: preferredMimeType }) : new MediaRecorder(stream);
      mediaRecorder.ondataavailable = (event) => {
        if (event.data.size > 0) chunks.current.push(event.data);
      };
      mediaRecorder.onerror = () => {
        setError('Recording failed. Please close other apps using the microphone and try again.');
        stopRecordingTracks();
        setBusy(null);
      };
      mediaRecorder.onstop = () => {
        const contentType = mediaRecorder.mimeType || preferredMimeType || chunks.current[0]?.type || 'audio/webm';
        const blob = new Blob(chunks.current, { type: contentType });
        if (blob.size === 0) {
          setError('No audio was captured. Please hold Record, speak clearly, then press Stop.');
          clearRecording();
        } else {
          setAudioBlob(blob);
          setAudioMimeType(contentType);
          setAudioUrl((oldUrl) => {
            if (oldUrl) URL.revokeObjectURL(oldUrl);
            return URL.createObjectURL(blob);
          });
        }
        stopRecordingTracks();
        recorder.current = null;
        setBusy(null);
      };
      recorder.current = mediaRecorder;
      mediaRecorder.start(250);
      setAudioMimeType(mediaRecorder.mimeType || preferredMimeType);
      setBusy('recording');
    } catch (err) {
      stopRecordingTracks();
      setBusy(null);
      setError('Microphone permission is needed. Please allow the microphone and try again.');
    }
  }

  function stopRecording() {
    if (recorder.current?.state === 'recording') {
      recorder.current.stop();
    } else {
      stopRecordingTracks();
      setBusy(null);
    }
  }

  function switchTab(next: Tab) {
    if (recorder.current?.state === 'recording') recorder.current.stop();
    setTab(next);
    setError('');
    setResult(null);
  }

  function resetIndependentTest() {
    clearRecording();
    setResult(null);
    setError('');
  }

  function selectWritingExample(example: WritingExample, index = writingExamples.indexOf(example)) {
    setWritingIndex(Math.max(0, index));
    setPrompt(example.prompt);
    setAnswer(example.answer);
    setLevel(example.level);
    setContextDescription(example.contextDescription ?? '');
    setExpectedAnswer(example.expectedAnswer ?? '');
    setMediaUrl(example.mediaUrl ?? '');
    resetIndependentTest();
  }

  function selectSpeakingExample(example: SpeakingExample, index = requirementSpeakingExamples.indexOf(example)) {
    setSpeakingIndex(Math.max(0, index));
    setPrompt(example.prompt);
    setLevel(example.level);
    setContextDescription(example.contextDescription ?? '');
    setExpectedAnswer(example.expectedAnswer ?? '');
    setMediaUrl(example.mediaUrl ?? '');
    resetIndependentTest();
  }

  function selectPronunciationExample(example: string, index = pronunciationExamples.indexOf(example)) {
    setPronunciationIndex(Math.max(0, index));
    setTargetText(example);
    resetIndependentTest();
  }

  function nextWritingExample() {
    const next = (writingIndex + 1) % writingExamples.length;
    selectWritingExample(writingExamples[next], next);
  }

  function nextSpeakingExample() {
    const next = (speakingIndex + 1) % requirementSpeakingExamples.length;
    selectSpeakingExample(requirementSpeakingExamples[next], next);
  }

  function nextPronunciationExample() {
    const next = (pronunciationIndex + 1) % pronunciationExamples.length;
    selectPronunciationExample(pronunciationExamples[next], next);
  }

  const requirementContext: RequirementContextInput = { contextDescription, expectedAnswer, mediaUrl };

  async function listenReference() {
    setError('');
    setBusy('listening');
    try {
      const blob = await getReferenceSpeech(targetText, referenceVoice);
      const url = URL.createObjectURL(blob);
      const audio = new Audio(url);
      audio.onended = () => URL.revokeObjectURL(url);
      await audio.play();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  }

  const disabled = busy !== null;

  return (
    <main>
      <header className="hero">
        <div>
          <span className="eyebrow">English Learning Lab</span>
          <h1>Friendly flash-card practice</h1>
          <p>Pick one card, test it, get feedback, then move to the next card. Every test starts clean and independent.</p>
        </div>
        <div className="api-pill" title={API_BASE}>API connected: {API_BASE}</div>
      </header>

      <div className="progress-wrap" aria-label="Practice progress">
        <div className="progress-label"><span>{busy ? busyText[busy] : 'Ready to practice'}</span><b>{progress}%</b></div>
        <div className="progress-bar"><span style={{ width: `${progress}%` }} /></div>
      </div>

      <nav className="mode-tabs" aria-label="Practice modes">
        {(Object.keys(tabInfo) as Tab[]).map((key) => (
          <button key={key} className={tab === key ? 'active' : ''} onClick={() => switchTab(key)} disabled={disabled}>
            <span>{tabInfo[key].icon}</span>{tabInfo[key].title}
          </button>
        ))}
      </nav>

      <div className="layout">
        <section className="practice-card">
          <div className="card-title">
            <span className="big-icon">{info.icon}</span>
            <div>
              <h2>{info.title}</h2>
              <p>{info.subtitle}</p>
            </div>
          </div>

          <label className="field small-field">
            <span>Level</span>
            <select value={level} onChange={(event) => setLevel(event.target.value)} disabled={disabled}>
              <option>A1</option><option>A2</option><option>B1</option><option>B2</option><option>C1</option>
            </select>
          </label>

          {tab === 'writing' && (
            <>
              <div className="flash-card">
                <div className="flash-card-top">
                  <span className="flash-kicker">Card {writingIndex + 1} of {writingExamples.length}</span>
                  <span className="level-pill">{level}</span>
                </div>
                <h3>{writingExamples[writingIndex]?.title || 'Writing test'}</h3>
                <p className="flash-prompt">{prompt}</p>
                {mediaUrl && <img className="flash-media" src={mediaUrl} alt="Question media" />}
                <label className="field friendly-field">Your answer<textarea value={answer} onChange={(event) => setAnswer(event.target.value)} disabled={disabled} /></label>
                <div className="flash-actions">
                  <button className="secondary" disabled={disabled} onClick={nextWritingExample}>Next card</button>
                  <button className="primary" disabled={disabled || !prompt.trim() || !answer.trim()} onClick={() => run(() => checkWriting(prompt, answer, level, requirementContext))}>✨ Test this card</button>
                </div>
              </div>
              <details className="picker-details">
                <summary>Choose another writing flash card</summary>
                <div className="writing-card-grid compact-grid">
                  {writingExamples.map((example, index) => (
                    <button key={`${example.prompt}-${index}`} className={writingIndex === index ? 'writing-test-card active' : 'writing-test-card'} disabled={disabled} onClick={() => selectWritingExample(example, index)}>
                      <div className="writing-test-head"><b>{example.title || `Card ${index + 1}`}</b><span>{example.level}</span></div>
                      <p>{example.prompt}</p>
                    </button>
                  ))}
                </div>
              </details>
              <details className="advanced-details" open={showAdvanced} onToggle={(event) => setShowAdvanced(event.currentTarget.open)}>
                <summary>Teacher setup / advanced fields</summary>
                <label className="field">Question<textarea value={prompt} onChange={(event) => setPrompt(event.target.value)} disabled={disabled} /></label>
                <label className="field">Expected/model answer<textarea value={expectedAnswer} onChange={(event) => setExpectedAnswer(event.target.value)} disabled={disabled} /></label>
                <label className="field">Context description<textarea value={contextDescription} onChange={(event) => setContextDescription(event.target.value)} disabled={disabled} /></label>
                <label className="field">Media URL<input value={mediaUrl} onChange={(event) => setMediaUrl(event.target.value)} disabled={disabled} placeholder="image/audio URL from requirement" /></label>
              </details>
            </>
          )}

          {tab === 'speaking' && (
            <>
              <div className="flash-card speaking-card">
                <div className="flash-card-top"><span className="flash-kicker">Card {speakingIndex + 1} of {requirementSpeakingExamples.length}</span><span className="level-pill">{level}</span></div>
                <h3>{requirementSpeakingExamples[speakingIndex]?.title || 'Speaking test'}</h3>
                <p className="flash-prompt">{prompt}</p>
                {mediaUrl && <img className="flash-media" src={mediaUrl} alt="Question media" />}
                <div className="simple-steps"><span>1. Record</span><span>2. Stop</span><span>3. Test card</span></div>
                <div className="button-row">
                  <button className="secondary" disabled={disabled} onClick={startRecording}>🎙️ Record</button>
                  <button className="danger" disabled={busy !== 'recording'} onClick={stopRecording}>⏹ Stop</button>
                </div>
                {audioUrl && (
                  <div className="replay-box">
                    <b>Replay your recording</b>
                    <small>{audioBlob ? `${Math.max(1, Math.round(audioBlob.size / 1024))} KB · ${audioMimeLabel(audioMimeType || audioBlob.type)}` : audioMimeLabel(audioMimeType)}</small>
                    <audio key={audioUrl} controls preload="metadata" playsInline src={audioUrl} />
                  </div>
                )}
                <div className="flash-actions">
                  <button className="secondary" disabled={disabled} onClick={nextSpeakingExample}>Next card</button>
                  <button className="primary" disabled={disabled || !audioBlob || !prompt.trim()} onClick={() => audioBlob && run(() => checkSpeaking(prompt, audioBlob, level, requirementContext))}>✅ Test this card</button>
                </div>
              </div>
              <details className="picker-details">
                <summary>Choose another speaking flash card</summary>
                <div className="example-grid compact-grid">{requirementSpeakingExamples.map((example, index) => (<button key={example.title} className={speakingIndex === index ? 'example active' : 'example'} disabled={disabled} onClick={() => selectSpeakingExample(example, index)}><b>{index + 1}</b>{example.title}</button>))}</div>
              </details>
              <details className="advanced-details" open={showAdvanced} onToggle={(event) => setShowAdvanced(event.currentTarget.open)}>
                <summary>Teacher setup / advanced fields</summary>
                <label className="field">Question<textarea value={prompt} onChange={(event) => setPrompt(event.target.value)} disabled={disabled} /></label>
                <label className="field">Expected/model answer<textarea value={expectedAnswer} onChange={(event) => setExpectedAnswer(event.target.value)} disabled={disabled} /></label>
                <label className="field">Context description<textarea value={contextDescription} onChange={(event) => setContextDescription(event.target.value)} disabled={disabled} /></label>
                <label className="field">Media URL<input value={mediaUrl} onChange={(event) => setMediaUrl(event.target.value)} disabled={disabled} /></label>
              </details>
            </>
          )}

          {tab === 'pronunciation' && (
            <>
              <div className="flash-card pronunciation-card">
                <div className="flash-card-top"><span className="flash-kicker">Card {pronunciationIndex + 1} of {pronunciationExamples.length}</span><span className="level-pill">Repeat</span></div>
                <h3>Listen and repeat</h3>
                <p className="flash-prompt big-sentence">{targetText}</p>
                <label className="field small-field">
                  <span>Speaker</span>
                  <select value={referenceVoice} onChange={(event) => setReferenceVoice(event.target.value as ReferenceVoice)} disabled={disabled}>
                    <option value="girl">Girl speaker</option>
                    <option value="boy">Boy speaker</option>
                  </select>
                </label>
                <div className="simple-steps"><span>1. Listen</span><span>2. Record</span><span>3. Test card</span></div>
                <div className="button-row">
                  <button className="secondary" disabled={disabled || !targetText.trim()} onClick={listenReference}>🔊 Listen</button>
                  <button className="secondary" disabled={disabled} onClick={startRecording}>🎙️ Record</button>
                  <button className="danger" disabled={busy !== 'recording'} onClick={stopRecording}>⏹ Stop</button>
                </div>
                {audioUrl && (
                  <div className="replay-box">
                    <b>Replay your recording</b>
                    <small>{audioBlob ? `${Math.max(1, Math.round(audioBlob.size / 1024))} KB · ${audioMimeLabel(audioMimeType || audioBlob.type)}` : audioMimeLabel(audioMimeType)}</small>
                    <audio key={audioUrl} controls preload="metadata" playsInline src={audioUrl} />
                  </div>
                )}
                <div className="flash-actions">
                  <button className="secondary" disabled={disabled} onClick={nextPronunciationExample}>Next card</button>
                  <button className="primary" disabled={disabled || !audioBlob || !targetText.trim()} onClick={() => audioBlob && run(() => checkPronunciation(targetText, audioBlob, level, { contextDescription, mediaUrl }))}>✅ Test this card</button>
                </div>
              </div>
              <details className="picker-details">
                <summary>Choose another pronunciation flash card</summary>
                <div className="example-grid compact-grid">
                  {pronunciationExamples.map((example, index) => (
                    <button key={example} className={pronunciationIndex === index ? 'example active' : 'example'} disabled={disabled} onClick={() => selectPronunciationExample(example, index)}><b>{index + 1}</b>{example}</button>
                  ))}
                </div>
              </details>
              <details className="advanced-details" open={showAdvanced} onToggle={(event) => setShowAdvanced(event.currentTarget.open)}>
                <summary>Teacher setup / advanced fields</summary>
                <label className="field">Practice sentence<textarea value={targetText} onChange={(event) => setTargetText(event.target.value)} disabled={disabled} /></label>
                <label className="field">Context description<textarea value={contextDescription} onChange={(event) => setContextDescription(event.target.value)} disabled={disabled} /></label>
                <label className="field">Media URL<input value={mediaUrl} onChange={(event) => setMediaUrl(event.target.value)} disabled={disabled} /></label>
              </details>
            </>
          )}

          {error && <p className="error">⚠️ {error}</p>}
        </section>

        <ResultPanel result={result} />
      </div>
    </main>
  );
}
