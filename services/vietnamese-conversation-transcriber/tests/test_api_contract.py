from __future__ import annotations

import importlib.util
import sys
import unittest
from pathlib import Path

from fastapi.testclient import TestClient

SERVICE_ROOT = Path(__file__).resolve().parents[1]
APP_PATH = SERVICE_ROOT / "app" / "main.py"

spec = importlib.util.spec_from_file_location("vietnamese_transcriber_app", APP_PATH)
assert spec and spec.loader
module = importlib.util.module_from_spec(spec)
sys.modules[spec.name] = module
spec.loader.exec_module(module)


class FakeEngine:
    loaded = True

    def _torch_device(self) -> str:
        return "test-device"

    async def transcribe(self, audio_path: Path, target_speakers: int, domain: str | None = None, accuracy_profile: str = "high"):
        assert audio_path.exists()
        return module.ConversationTranscriptionResponse(
            id="convtr_test",
            ok=True,
            model="vinai/PhoWhisper-large",
            diarization_model="pyannote/speaker-diarization-3.1",
            duration=2.5,
            speaker_count=target_speakers,
            text="SPEAKER_00: xin chào\nSPEAKER_01: chào bạn",
            segments=[
                module.Segment(id=0, speaker="SPEAKER_00", start=0.0, end=1.1, text="xin chào", confidence=0.91, speaker_confidence=0.96, role="sales_consultant"),
                module.Segment(id=1, speaker="SPEAKER_01", start=1.2, end=2.5, text="chào bạn", confidence=0.88, speaker_confidence=0.94, role="customer"),
            ],
            processing_seconds=0.01,
            warnings=[],
        )


module.engine = FakeEngine()
client = TestClient(module.app)


def _audio_upload():
    return {"file": ("sample.wav", b"RIFF....WAVEfmt fake audio", "audio/wav")}


class TranscriberApiContractTest(unittest.TestCase):
    def setUp(self) -> None:
        self._original_settings = module.settings

    def tearDown(self) -> None:
        module.settings = self._original_settings


    def test_browser_ui_includes_staff_voiceprint_controls(self):
        response = client.get("/")
        self.assertEqual(response.status_code, 200)
        html = response.text
        self.assertIn("Staff voiceprints", html)
        self.assertIn("staffAudio", html)
        self.assertIn("/v1/speakers/staff/enroll", html)
        self.assertIn("/v1/speakers/staff", html)

    def test_health_reports_contract_without_loading_models(self):
        response = client.get("/health")
        self.assertEqual(response.status_code, 200)
        data = response.json()
        self.assertIs(data["ok"], True)
        self.assertIs(data["loaded"], True)
        self.assertEqual(data["device"], "test-device")
        self.assertEqual(data["model"], "vinai/PhoWhisper-large")


    def test_cors_allows_staff_speaker_delete_from_browser(self):
        response = client.options(
            "/v1/speakers/staff/hanh",
            headers={
                "Origin": "https://codes.autobytaste.uk",
                "Access-Control-Request-Method": "DELETE",
                "Access-Control-Request-Headers": "content-type,authorization",
            },
        )
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.headers["access-control-allow-origin"], "https://codes.autobytaste.uk")
        self.assertIn("DELETE", response.headers["access-control-allow-methods"])

    def test_cors_allows_tastecode_web_origin_for_browser_uploads(self):
        response = client.options(
            "/v1/audio/conversation/transcriptions",
            headers={
                "Origin": "https://codes.autobytaste.uk",
                "Access-Control-Request-Method": "POST",
                "Access-Control-Request-Headers": "content-type,authorization",
            },
        )
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.headers["access-control-allow-origin"], "https://codes.autobytaste.uk")
        self.assertIn("POST", response.headers["access-control-allow-methods"])

    def test_conversation_transcription_json_returns_speaker_segments(self):
        response = client.post(
            "/v1/audio/conversation/transcriptions",
            files=_audio_upload(),
            data={"target_speakers": "2", "response_format": "json"},
        )
        self.assertEqual(response.status_code, 200)
        data = response.json()
        self.assertIs(data["ok"], True)
        self.assertEqual(data["speaker_count"], 2)
        self.assertEqual(data["segments"][0]["speaker"], "SPEAKER_00")
        self.assertEqual(data["segments"][1]["speaker"], "SPEAKER_01")
        self.assertEqual(data["segments"][0]["speaker_confidence"], 0.96)
        self.assertEqual(data["segments"][0]["role"], "sales_consultant")
        self.assertFalse(data["segments"][0]["needs_review"])
        self.assertIn("xin chào", data["text"])

    def test_conversation_transcription_text_and_srt_formats(self):
        text_response = client.post(
            "/v1/audio/conversation/transcriptions",
            files=_audio_upload(),
            data={"target_speakers": "2", "response_format": "text"},
        )
        self.assertEqual(text_response.status_code, 200)
        self.assertIn("SPEAKER_00: xin chào", text_response.text)

        srt_response = client.post(
            "/v1/audio/conversation/transcriptions",
            files=_audio_upload(),
            data={"target_speakers": "2", "response_format": "srt"},
        )
        self.assertEqual(srt_response.status_code, 200)
        self.assertIn("00:00:00,000 --> 00:00:01,100", srt_response.text)
        self.assertIn("SPEAKER_01: chào bạn", srt_response.text)

    def test_openai_style_alias_uses_same_conversation_contract(self):
        response = client.post(
            "/v1/audio/transcriptions",
            files=_audio_upload(),
            data={"model": "ignored", "language": "vi", "target_speakers": "2"},
        )
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.json()["segments"][0]["speaker"], "SPEAKER_00")

    def test_bearer_token_is_required_when_configured(self):
        module.settings = module.Settings(api_key="secret")
        missing = client.post(
            "/v1/audio/conversation/transcriptions",
            files=_audio_upload(),
            data={"target_speakers": "2"},
        )
        self.assertEqual(missing.status_code, 401)

        ok = client.post(
            "/v1/audio/conversation/transcriptions",
            headers={"Authorization": "Bearer secret"},
            files=_audio_upload(),
            data={"target_speakers": "2"},
        )
        self.assertEqual(ok.status_code, 200)

    def test_short_diarization_segments_are_clamped_to_real_duration(self):
        segments = module.Engine._clamp_segments_to_duration(
            [(0.0, 10.0, "raw-a"), (1.0, 12.0, "raw-b"), (3.0, 4.0, "raw-c")],
            2.5,
        )
        self.assertEqual(segments, [(0.0, 2.5, "raw-a"), (1.0, 2.5, "raw-b")])


    def test_speaker_quality_marks_short_turns_for_review(self):
        engine = module.Engine(module.Settings(embedding_smoothing=False, speaker_confidence_review_threshold=0.72))
        quality = engine._score_and_smooth_speakers(
            SERVICE_ROOT / "nonexistent.wav",
            [(0.0, 0.2, "SPEAKER_00"), (0.25, 1.25, "SPEAKER_01")],
        )
        self.assertLess(quality[0]["speaker_confidence"], 0.72)
        self.assertTrue(quality[0]["needs_review"])
        self.assertEqual(quality[1]["speaker_source"], "diarization")

    def test_transcription_exception_returns_json_503_not_raw_500(self):
        class BrokenEngine(FakeEngine):
            async def transcribe(self, audio_path: Path, target_speakers: int, domain: str | None = None, accuracy_profile: str = "high"):
                raise ValueError("diarization boom")

        original_engine = module.engine
        module.engine = BrokenEngine()
        try:
            response = client.post(
                "/v1/audio/conversation/transcriptions",
                files=_audio_upload(),
                data={"target_speakers": "2"},
            )
        finally:
            module.engine = original_engine
        self.assertEqual(response.status_code, 503)
        self.assertIn("Transcription failed", response.json()["detail"])
        self.assertIn("diarization boom", response.json()["detail"])


class AudioOptimizationTest(unittest.TestCase):
    def test_slang_normalization_keeps_casual_meaning(self):
        engine = module.Engine(module.Settings(slang_normalization=True))
        self.assertEqual(engine._postprocess_text('minh ko di duoc roi nha'), 'mình không di được rồi nhé')
        disabled = module.Engine(module.Settings(slang_normalization=False))
        self.assertEqual(disabled._postprocess_text('minh ko di duoc roi nha'), 'minh ko di duoc roi nha')


    def test_skincare_domain_corrections_cover_67036_terms(self):
        engine = module.Engine(module.Settings(domain_correction=True))
        raw = (
            'mi ra cô lum laser xiêu hai điện ri lăn phim phi kim piu '
            'cam nhé thảo vôi thoa truít mừn sê rum'
        )
        normalized = engine._postprocess_text(raw, domain='skincare_sales', accuracy_profile='high')
        self.assertIn('Miracolum', normalized)
        self.assertIn('laser CO2', normalized)
        self.assertIn('điện di', normalized)
        self.assertIn('lăn kim', normalized)
        self.assertIn('phi kim', normalized)
        self.assertIn('peel', normalized)
        self.assertIn('cam thảo', normalized)
        self.assertIn('bôi thoa', normalized)
        self.assertIn('treatment', normalized)
        self.assertIn('serum', normalized)

    def test_slice_audio_adds_context_without_exceeding_file_bounds(self):
        from pydub import AudioSegment

        tmp = SERVICE_ROOT / 'tmp_context_test.wav'
        out = None
        try:
            AudioSegment.silent(duration=2000, frame_rate=16000).set_channels(1).set_sample_width(2).export(tmp, format='wav')
            out = module.Engine._slice_audio(tmp, 0.5, 1.0, 0.2)
            self.assertAlmostEqual(module.Engine._audio_duration(out), 0.9, places=1)
        finally:
            tmp.unlink(missing_ok=True)
            if out:
                out.unlink(missing_ok=True)

    def test_long_diarization_turns_are_split_for_fast_whisper_slices(self):
        segments = module.Engine._split_long_segments(
            [(0.0, 61.0, 'SPEAKER_00'), (62.0, 70.0, 'SPEAKER_01')],
            max_seconds=25.0,
        )
        self.assertEqual(
            segments,
            [
                (0.0, 25.0, 'SPEAKER_00'),
                (25.0, 50.0, 'SPEAKER_00'),
                (50.0, 61.0, 'SPEAKER_00'),
                (62.0, 70.0, 'SPEAKER_01'),
            ],
        )

    def test_transformers_asr_requests_timestamps_for_long_whisper_inputs(self):
        calls = []

        class FakeWhisperPipeline:
            def __call__(self, path, **kwargs):
                calls.append((path, kwargs))
                if not kwargs.get('return_timestamps'):
                    raise ValueError(
                        'You have passed more than 3000 mel input features (> 30 seconds) ' 
                        'which automatically enables long-form generation which requires the model ' 
                        'to predict timestamp tokens. Please either pass `return_timestamps=True`.'
                    )
                return {'text': 'xin chào', 'chunks': []}

        engine = module.Engine(module.Settings())
        engine._asr = FakeWhisperPipeline()
        original_audio_duration = module.Engine._audio_duration
        module.Engine._audio_duration = staticmethod(lambda _path: 31.0)
        try:
            result = engine._call_transformers_asr(SERVICE_ROOT / 'long.wav')
        finally:
            module.Engine._audio_duration = original_audio_duration
        self.assertEqual(result['text'], 'xin chào')
        self.assertTrue(calls[0][1]['return_timestamps'])
        self.assertEqual(calls[0][1]['generate_kwargs']['language'], 'vi')
        self.assertEqual(calls[0][1]['generate_kwargs']['task'], 'transcribe')

    def test_transformers_asr_requests_vietnamese_transcription_for_short_phowhisper_inputs(self):
        calls = []

        class FakePhoWhisperPipeline:
            def __call__(self, path, **kwargs):
                calls.append((path, kwargs))
                return {'text': 'xin chào'}

        engine = module.Engine(module.Settings(asr_model='vinai/PhoWhisper-large'))
        engine._asr = FakePhoWhisperPipeline()
        original_audio_duration = module.Engine._audio_duration
        module.Engine._audio_duration = staticmethod(lambda _path: 12.0)
        try:
            result = engine._call_transformers_asr(SERVICE_ROOT / 'short.wav')
        finally:
            module.Engine._audio_duration = original_audio_duration
        self.assertEqual(result['text'], 'xin chào')
        self.assertNotIn('return_timestamps', calls[0][1])
        self.assertEqual(calls[0][1]['generate_kwargs']['language'], 'vi')
        self.assertEqual(calls[0][1]['generate_kwargs']['task'], 'transcribe')

    def test_domain_correction_fixes_real_skincare_call_terms(self):
        engine = module.Engine(module.Settings(domain_correction=True, slang_normalization=True))
        corrected = engine._postprocess_text(
            'em gui serum sau lay do se hai tai so pa cho da nong dat cham chiec',
            domain='skincare_sales',
            accuracy_profile='high',
        )
        self.assertIn('serum', corrected)
        self.assertIn('laser CO2', corrected)
        self.assertIn('spa', corrected)
        self.assertIn('nóng rát', corrected)
        self.assertIn('châm chích', corrected)

    def test_conversation_analysis_identifies_sales_roles_and_topics(self):
        segments = [
            module.Segment(id=0, speaker='SPEAKER_00', start=0, end=5, text='em gửi serum phục hồi sau laser CO2 cho spa', confidence=None),
            module.Segment(id=1, speaker='SPEAKER_01', start=5, end=6, text='vâng chị xem thêm', confidence=None),
        ]
        analysis = module.Engine._analyze_conversation(segments, 'skincare_sales', 'high')
        self.assertEqual(analysis.speaker_roles['SPEAKER_00'], 'sales_consultant')
        self.assertIn('post-laser/peel recovery', analysis.topics)
        self.assertIn('spa product pricing', analysis.topics)

    def test_conversation_profile_normalizes_low_voice_audio(self):
        from pydub import AudioSegment
        from pydub.generators import Sine

        src = SERVICE_ROOT / 'tmp_low_voice_test.wav'
        out = None
        try:
            low_voice = Sine(95).to_audio_segment(duration=700).apply_gain(-22)
            low_voice.set_frame_rate(44100).set_channels(2).export(src, format='wav')
            engine = module.Engine(module.Settings(audio_profile='conversation'))
            out = engine._normalize_audio_for_models(src)
            normalized = AudioSegment.from_file(out)
            self.assertEqual(normalized.channels, 1)
            self.assertEqual(normalized.frame_rate, 16000)
            self.assertGreater(normalized.dBFS, -18)
            self.assertTrue(any('low/deep voices' in note for note in engine._normalization_notes))
        finally:
            src.unlink(missing_ok=True)
            if out:
                out.unlink(missing_ok=True)


if __name__ == "__main__":
    unittest.main()


class SpeakerEnrollmentTest(unittest.TestCase):
    def test_voiceprint_matching_applies_staff_identity_to_segments(self):
        engine = module.Engine(module.Settings(
            speaker_identity_threshold=0.80,
            speaker_identity_review_threshold=0.72,
            speaker_identity_min_seconds=0.1,
        ))
        engine._embedding_model = object()
        engine._speaker_store = {
            "hanh": {
                "display_name": "Hạnh",
                "role": "sales_consultant",
                "sample_count": 1,
                "embeddings": [[1.0, 0.0]],
            },
            "lan": {
                "display_name": "Lan",
                "role": "sales_consultant",
                "sample_count": 1,
                "embeddings": [[0.0, 1.0]],
            },
        }
        engine._embed_audio_file = lambda _path: [1.0, 0.0]
        engine._slice_audio = lambda _audio_path, _start, _end, _context=0.0: SERVICE_ROOT / "fake.wav"
        segments = [
            module.Segment(id=0, speaker="SPEAKER_00", start=0.0, end=2.0, text="xin chào", role="customer"),
        ]
        identities = engine._identify_enrolled_speakers(SERVICE_ROOT / "fake.wav", segments)
        self.assertTrue(identities["SPEAKER_00"].matched)
        self.assertEqual(identities["SPEAKER_00"].staff_id, "hanh")
        self.assertEqual(identities["SPEAKER_00"].display_name, "Hạnh")
        updated = engine._apply_identities_to_segments(segments, identities)
        self.assertEqual(updated[0].speaker_id, "hanh")
        self.assertEqual(updated[0].speaker_name, "Hạnh")
        self.assertEqual(updated[0].identity_source, "voiceprint")
        self.assertEqual(updated[0].speaker_source, "verified")
        self.assertEqual(updated[0].role, "sales_consultant")

    def test_voiceprint_low_similarity_stays_unknown_and_needs_review(self):
        engine = module.Engine(module.Settings(
            speaker_identity_threshold=0.80,
            speaker_identity_review_threshold=0.72,
            speaker_identity_min_seconds=0.1,
        ))
        engine._embedding_model = object()
        engine._speaker_store = {
            "hanh": {"display_name": "Hạnh", "embeddings": [[1.0, 0.0]]},
        }
        engine._embed_audio_file = lambda _path: [0.0, 1.0]
        engine._slice_audio = lambda _audio_path, _start, _end, _context=0.0: SERVICE_ROOT / "fake.wav"
        segments = [module.Segment(id=0, speaker="SPEAKER_01", start=0.0, end=2.0, text="dạ")]
        identities = engine._identify_enrolled_speakers(SERVICE_ROOT / "fake.wav", segments)
        self.assertFalse(identities["SPEAKER_01"].matched)
        self.assertIsNone(identities["SPEAKER_01"].staff_id)
        self.assertTrue(identities["SPEAKER_01"].needs_review)
        updated = engine._apply_identities_to_segments(segments, identities)
        self.assertIsNone(updated[0].speaker_id)
        self.assertEqual(updated[0].identity_source, "unknown")
        self.assertTrue(updated[0].needs_review)


class StaffSpeakerApiTest(unittest.TestCase):
    def setUp(self) -> None:
        self._original_engine = module.engine
        self._original_settings = module.settings

    def tearDown(self) -> None:
        module.engine = self._original_engine
        module.settings = self._original_settings

    def test_staff_speaker_list_and_delete_endpoints(self):
        class StaffApiEngine(FakeEngine):
            def __init__(self):
                self.deleted = []

            async def list_staff_speakers(self):
                return [module.StaffSpeaker(staff_id="hanh", display_name="Hạnh", role="sales_consultant", sample_count=2, embedding_count=2)]

            async def delete_staff_speaker(self, staff_id: str):
                self.deleted.append(staff_id)
                return staff_id == "hanh"

        fake = StaffApiEngine()
        module.engine = fake
        listed = client.get("/v1/speakers/staff")
        self.assertEqual(listed.status_code, 200)
        self.assertEqual(listed.json()["count"], 1)
        self.assertEqual(listed.json()["speakers"][0]["staff_id"], "hanh")

        deleted = client.delete("/v1/speakers/staff/hanh")
        self.assertEqual(deleted.status_code, 200)
        self.assertEqual(deleted.json()["staff_id"], "hanh")
        self.assertEqual(fake.deleted, ["hanh"])

        missing = client.delete("/v1/speakers/staff/missing")
        self.assertEqual(missing.status_code, 404)


    def test_staff_speaker_enrollment_rejects_oversized_upload(self):
        module.settings = module.Settings(max_upload_mb=0)
        response = client.post(
            "/v1/speakers/staff/enroll",
            files={"file": ("sample.wav", b"x", "audio/wav")},
            data={"staff_id": "hanh"},
        )
        self.assertEqual(response.status_code, 413)
        self.assertIn("Audio upload exceeds", response.json()["detail"])

    def test_staff_speaker_enrollment_failure_returns_json_503(self):
        class EnrollmentBrokenEngine(FakeEngine):
            async def enroll_staff_speaker(self, audio_path: Path, staff_id: str, display_name: str | None = None, role: str | None = "sales_consultant"):
                assert audio_path.exists()
                raise RuntimeError("embedding unavailable")

        module.engine = EnrollmentBrokenEngine()
        response = client.post(
            "/v1/speakers/staff/enroll",
            files=_audio_upload(),
            data={"staff_id": "hanh", "display_name": "Hạnh", "role": "sales_consultant"},
        )
        self.assertEqual(response.status_code, 503)
        self.assertIn("Speaker enrollment failed", response.json()["detail"])
        self.assertIn("embedding unavailable", response.json()["detail"])
