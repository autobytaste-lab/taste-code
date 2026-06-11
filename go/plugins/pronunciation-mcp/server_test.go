package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestStatusDoesNotExposeToken(t *testing.T) {
	rt := testRuntime(t, nil)
	result, err := rt.statusHandler(context.Background(), call(nil))
	if err != nil {
		t.Fatalf("statusHandler returned error: %v", err)
	}
	text := resultText(t, result)
	if strings.Contains(text, "secret-hf-token") {
		t.Fatalf("status leaked token: %s", text)
	}
	var payload toolResponse
	decodeResult(t, result, &payload)
	if !payload.Success || payload.Data["has_hf_api_token"] != true {
		t.Fatalf("expected token presence metadata only: %+v", payload)
	}
}

func TestCheckHandlerPostsAudioAndReturnsAssessment(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret-hf-token" {
			t.Fatalf("Authorization header = %q", got)
		}
		if got := r.Header.Get("Content-Type"); got != "audio/wav" {
			t.Fatalf("Content-Type = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"text":"hello taste code"}`))
	}))
	defer api.Close()

	rt := testRuntime(t, api)
	result, err := rt.checkHandler(context.Background(), call(map[string]any{
		"audio_base64":  base64.StdEncoding.EncodeToString([]byte("fake-wav")),
		"content_type":  "audio/wav",
		"expected_text": "hello taste code today",
	}))
	if err != nil {
		t.Fatalf("checkHandler returned error: %v", err)
	}
	if strings.Contains(resultText(t, result), "secret-hf-token") {
		t.Fatalf("check leaked token: %s", resultText(t, result))
	}
	var payload toolResponse
	decodeResult(t, result, &payload)
	if !payload.Success {
		t.Fatalf("expected success: %s", resultText(t, result))
	}
	assessment, ok := payload.Data["assessment"].(map[string]any)
	if !ok {
		t.Fatalf("assessment missing: %+v", payload.Data)
	}
	if got := int(assessment["score"].(float64)); got != 75 {
		t.Fatalf("score = %d, want 75", got)
	}
	missing := assessment["missing_words"].([]any)
	if len(missing) != 1 || missing[0] != "today" {
		t.Fatalf("missing_words = %#v", missing)
	}
}

func TestCheckHandlerInfersM4AContentType(t *testing.T) {
	var gotContentType string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotContentType = r.Header.Get("Content-Type")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"text":"short sentence"}`))
	}))
	defer api.Close()

	rt := testRuntime(t, api)
	audioPath := rt.cfg.CWD + "/practice.m4a"
	if err := os.WriteFile(audioPath, []byte("fake-m4a"), 0o600); err != nil {
		t.Fatalf("write m4a fixture: %v", err)
	}
	result, err := rt.checkHandler(context.Background(), call(map[string]any{
		"audio_path":    audioPath,
		"expected_text": "short sentence",
	}))
	if err != nil {
		t.Fatalf("checkHandler returned error: %v", err)
	}
	if result.IsError {
		t.Fatalf("expected success, got %s", resultText(t, result))
	}
	if gotContentType != "audio/m4a" {
		t.Fatalf("Content-Type = %q, want audio/m4a", gotContentType)
	}
	var payload toolResponse
	decodeResult(t, result, &payload)
	if payload.Data["content_type"] != "audio/m4a" {
		t.Fatalf("payload content_type = %#v", payload.Data["content_type"])
	}
}

func TestCheckHandlerRejectsMultipleAudioSources(t *testing.T) {
	rt := testRuntime(t, nil)
	result, err := rt.checkHandler(context.Background(), call(map[string]any{"audio_path": "a.wav", "audio_base64": "YQ=="}))
	if err != nil {
		t.Fatalf("checkHandler transport error: %v", err)
	}
	if !result.IsError || !strings.Contains(resultText(t, result), "provide only one") {
		t.Fatalf("expected validation error, got %s", resultText(t, result))
	}
}

func TestContentTypeForAudioSource(t *testing.T) {
	cases := map[string]string{
		"recording.wav":  "audio/wav",
		"recording.WAVE": "audio/wav",
		"recording.flac": "audio/flac",
		"recording.mp3":  "audio/mpeg",
		"recording.m4a":  "audio/m4a",
		"recording.aac":  "audio/aac",
		"recording.mp4":  "audio/mp4",
		"recording.bin":  "",
		"audio_base64":   "application/octet-stream",
	}
	for source, want := range cases {
		if got := contentTypeForAudioSource(source); got != want {
			t.Fatalf("contentTypeForAudioSource(%q) = %q, want %q", source, got, want)
		}
	}
}

func TestAssessPronunciationModelOnlyWhenExpectedMissing(t *testing.T) {
	assessment := assessPronunciation("", "hello world")
	if !assessment.ModelOnlyAssessment || assessment.Score != 0 || assessment.RecognizedText != "hello world" {
		t.Fatalf("unexpected assessment: %+v", assessment)
	}
}

func TestAssessPronunciationMatchesIPALikeModelOutput(t *testing.T) {
	assessment := assessPronunciation("hello taste code", "hɛloʊ teɪst koʊd")
	if assessment.Score < 90 {
		t.Fatalf("score = %d, want high IPA-like match: %+v", assessment.Score, assessment)
	}
	if len(assessment.MissingWords) != 0 || len(assessment.UnexpectedWords) != 0 {
		t.Fatalf("expected no missing/unexpected words for IPA-like match: %+v", assessment)
	}
}

func TestWordsSimilarPhoneticKeys(t *testing.T) {
	cases := map[string]string{"hello": "hɛloʊ", "taste": "teɪst", "code": "koʊd"}
	for expected, recognized := range cases {
		if !wordsSimilar(expected, recognized) {
			t.Fatalf("wordsSimilar(%q, %q) = false", expected, recognized)
		}
	}
}

func TestExtractTranscriptSupportsArrayResponses(t *testing.T) {
	raw := []any{map[string]any{"text": "first result"}}
	if got := extractTranscript(raw); got != "first result" {
		t.Fatalf("extractTranscript = %q", got)
	}
}

func testRuntime(t *testing.T, api *httptest.Server) *Runtime {
	t.Helper()
	modelURL := DefaultModelURL
	client := &http.Client{Timeout: time.Second}
	if api != nil {
		modelURL = api.URL
		client = api.Client()
	}
	cfg := Config{Version: "test", ModelURL: modelURL, HFToken: "secret-hf-token", MaxAudioBytes: DefaultMaxAudioBytes, HTTPTimeout: time.Second, Workspace: t.TempDir(), CWD: t.TempDir()}
	return NewRuntime(cfg, client)
}

func call(args map[string]any) mcp.CallToolRequest {
	return mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: args}}
}

func decodeResult(t *testing.T, result *mcp.CallToolResult, target any) {
	t.Helper()
	if err := json.Unmarshal([]byte(resultText(t, result)), target); err != nil {
		t.Fatalf("decode result: %v\n%s", err, resultText(t, result))
	}
}

func resultText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if result == nil || len(result.Content) == 0 {
		t.Fatal("expected text result")
	}
	text, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("expected text content, got %T", result.Content[0])
	}
	return text.Text
}

func TestAssessPronunciationIncludesPhonemeDetailsAndProblemSummary(t *testing.T) {
	assessment := assessPronunciation("The sun is shining today.", "ɛloʊ wʌt ɑɹ ju tʊkɪŋ ʌbaʊt")
	if assessment.Score != 0 {
		t.Fatalf("score = %d, want 0", assessment.Score)
	}
	if len(assessment.PhonemeDetails) == 0 {
		t.Fatalf("expected phoneme details: %+v", assessment)
	}
	first := assessment.PhonemeDetails[0]
	if first.ExpectedWord != "the" || first.Status == "" || len(first.ExpectedPhonemes) == 0 || len(first.HeardPhonemes) == 0 || first.Issue == "" {
		t.Fatalf("first phoneme detail missing teaching fields: %+v", first)
	}
	if len(assessment.ProblemSummary) == 0 {
		t.Fatalf("expected problem summary: %+v", assessment)
	}
	if assessment.IDAAnalysis.Scheme == "" || assessment.IDAAnalysis.TotalErrors == 0 || len(assessment.IDADetails) != assessment.IDAAnalysis.TotalErrors {
		t.Fatalf("expected IDA analysis details: %+v", assessment.IDAAnalysis)
	}
	if assessment.IDAAnalysis.Counts.Insertions == 0 || assessment.IDAAnalysis.Counts.Alterations == 0 {
		t.Fatalf("expected insertion and alteration counts: %+v", assessment.IDAAnalysis.Counts)
	}
	joinedProblems := strings.Join(assessment.ProblemSummary, " ")
	if !strings.Contains(joinedProblems, "expected") || !strings.Contains(joinedProblems, "heard") {
		t.Fatalf("problem summary should explain expected vs heard sounds: %#v", assessment.ProblemSummary)
	}
	joinedRecommendations := strings.Join(assessment.Recommendations, " ")
	if !strings.Contains(joinedRecommendations, "Sound-level feedback") {
		t.Fatalf("recommendations should include sound-level feedback: %#v", assessment.Recommendations)
	}
}

func TestAssessPronunciationPhonemeDetailsForCorrectIPALikeOutput(t *testing.T) {
	assessment := assessPronunciation("hello taste code", "hɛloʊ teɪst koʊd")
	if len(assessment.PhonemeDetails) != 3 {
		t.Fatalf("phoneme detail count = %d, want 3: %+v", len(assessment.PhonemeDetails), assessment)
	}
	for _, detail := range assessment.PhonemeDetails {
		if detail.Status != "matched" {
			t.Fatalf("expected matched detail, got %+v", detail)
		}
		if len(detail.ExpectedPhonemes) == 0 || len(detail.HeardPhonemes) == 0 {
			t.Fatalf("expected both expected/heard phonemes, got %+v", detail)
		}
	}
	if len(assessment.ProblemSummary) != 0 {
		t.Fatalf("problem summary = %#v, want none", assessment.ProblemSummary)
	}
}
