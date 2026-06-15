from __future__ import annotations

from typing import Any


SHORT_ANSWER_RUBRIC = """
Use this score rubric exactly:
Relevancy: 90-100 fully relevant and matches expected answer; 80-89 mostly relevant with minor omissions; 70-79 relevant but incomplete/slightly inaccurate; 60-69 some relevance with significant issues; 40-59 limited relevance; 20-39 barely relevant; 0-19 irrelevant, incorrect, or no response.
Pronunciation: 90-100 near-perfect; 80-89 minor errors; 70-79 several errors but clear; 60-69 noticeable problems; 40-59 frequent errors; 20-39 serious issues; 0-19 unintelligible or cannot be evaluated.
Grammar: 90-100 grammatically accurate; 80-89 minor errors; 70-79 some errors but meaning clear; 60-69 multiple errors; 40-59 frequent errors; 20-39 serious problems; 0-19 largely incorrect or cannot be evaluated.
Important rules: evaluate only what the student actually wrote/said; if speech/text is unclear, say what is unclear; do not over-guess missing words; feedback must be short, positive, and easy for Vietnamese primary learners age 6-11.
""".strip()


def _context_block(*, question: str, context_description: str | None, expected_answer: str | None, media_url: str | None) -> str:
    return (
        f"Question: {question}\n"
        f"Context description: {context_description or 'not provided'}\n"
        f"Expected/model answer or key idea: {expected_answer or 'not provided'}\n"
        f"Media URL/context: {media_url or 'not provided'}"
    )


def writing_scoring_messages(
    *,
    prompt: str,
    answer: str,
    level: str | None,
    context_description: str | None = None,
    expected_answer: str | None = None,
    media_url: str | None = None,
) -> list[dict[str, str]]:
    level_text = level or "unspecified"
    return [
        {
            "role": "system",
            "content": (
                "You are a Vietnamese primary-school English teacher with 10+ years experience. "
                "Assess short-answer writing for children age 6-11. English only. Return only JSON with no markdown."
            ),
        },
        {
            "role": "user",
            "content": (
                "Score this writing answer according to the XLMS short-answer requirement. "
                "Return only JSON with keys scores.relevancy, scores.grammar, feedback.relevancy, feedback.grammar, "
                "feedback.suggested_correction, feedback.summary, feedback.strengths, feedback.things_to_improve, "
                "feedback.model_answer, and feedback.teacher_notes. "
                "feedback.teacher_notes must include correctness, detail, guide, and voice_improvement. "
                "Scores must be integers from 0 to 100. Use the expected/model answer and context when provided; "
                "do not mark an answer fully relevant if it contradicts the expected answer or picture/audio context.\n"
                f"Level: {level_text}\n{SHORT_ANSWER_RUBRIC}\n"
                f"{_context_block(question=prompt, context_description=context_description, expected_answer=expected_answer, media_url=media_url)}\n"
                f"Student written answer: {answer}"
            ),
        },
    ]


def speaking_scoring_messages(
    *,
    prompt: str,
    recognized_text: str,
    pronunciation_metrics: dict[str, Any],
    level: str | None,
    context_description: str | None = None,
    expected_answer: str | None = None,
    media_url: str | None = None,
) -> list[dict[str, str]]:
    level_text = level or "unspecified"
    return [
        {
            "role": "system",
            "content": (
                "You are a Vietnamese primary-school English speaking evaluator. English only. "
                "Return only JSON with no markdown. Evaluate only the transcript actually recognized from audio."
            ),
        },
        {
            "role": "user",
            "content": (
                "Score only relevancy and grammar for the student's spoken transcript, and give a suggested correction. "
                "Do not create pronunciation, accuracy, fluency, completeness, word, or phoneme scores; those are provided by the pronunciation system. "
                "Return only JSON with keys scores.relevancy, scores.grammar, feedback.relevancy, feedback.grammar, "
                "feedback.suggested_correction, feedback.summary, feedback.strengths, feedback.things_to_improve, "
                "feedback.model_answer, and feedback.teacher_notes. Include the recognized_text evidence in feedback when it helps explain the score. "
                "feedback.teacher_notes must include correctness, detail, guide, and voice_improvement. "
                "Scores must be integers from 0 to 100. Use the expected answer and context when provided. "
                "If the transcript is empty/unclear, score low and ask the learner to record again; do not guess. "
                "Use pronunciation metrics only as context for the notes, not for relevancy/grammar scoring.\n"
                f"Level: {level_text}\n{SHORT_ANSWER_RUBRIC}\n"
                f"{_context_block(question=prompt, context_description=context_description, expected_answer=expected_answer, media_url=media_url)}\n"
                f"Student spoken transcript: {recognized_text}\n"
                f"Pronunciation metrics for context: {pronunciation_metrics}"
            ),
        },
    ]


def pronunciation_feedback_messages(
    *,
    target_text: str,
    recognized_text: str,
    pronunciation_result: dict[str, Any],
    level: str | None,
) -> list[dict[str, str]]:
    level_text = level or "unspecified"
    return [
        {
            "role": "system",
            "content": (
                "You are an expert English pronunciation coach for Vietnamese primary learners age 6-11. English only. "
                "Return only JSON with no markdown. Base every recommendation on the provided pronunciation result; "
                "do not invent acoustic evidence or change any provided score."
            ),
        },
        {
            "role": "user",
            "content": (
                "Create learner feedback from this pronunciation assessment. Return only JSON with keys "
                "scores.pronunciation, scores.accuracy, scores.fluency, scores.completeness, "
                "feedback.summary, feedback.pronunciation, feedback.next_practice, feedback.strengths, "
                "feedback.things_to_improve, feedback.model_answer, and feedback.teacher_notes. "
                "feedback.teacher_notes must include correctness, detail, guide, and voice_improvement. "
                "Do not use generic teacher notes; each field must reference the actual scores, weak words, weak phonemes, recognized text, or target text. "
                "Copy scores exactly from pronunciation_result.scores. Do not rescore. "
                "The feedback must: 1) say what is correct and what is wrong from the lowest word/phoneme scores; "
                "2) give concrete mouth-shape and tongue/lip placement instructions for weak IPA sounds; "
                "3) say what to focus on first; 4) generate 2-4 short drills and next-practice examples; 5) stay short, friendly, and suitable for children.\n"
                f"Level: {level_text}\n{SHORT_ANSWER_RUBRIC}\n"
                f"Target text: {target_text}\n"
                f"Recognized text: {recognized_text}\n"
                f"pronunciation_result: {pronunciation_result}"
            ),
        },
    ]
