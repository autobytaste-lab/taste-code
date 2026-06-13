package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

type Runtime struct {
	cfg    Config
	client *PronunciationClient
}

type pronunciationAssessment struct {
	Score               int                     `json:"score"`
	RecognizedText      string                  `json:"recognized_text"`
	ExpectedText        string                  `json:"expected_text,omitempty"`
	Incorrect           []string                `json:"incorrect,omitempty"`
	MissingWords        []string                `json:"missing_words,omitempty"`
	UnexpectedWords     []string                `json:"unexpected_words,omitempty"`
	PhonemeDetails      []phonemeWordAssessment `json:"phoneme_details,omitempty"`
	IDAAnalysis         idaAnalysis             `json:"ida_analysis,omitempty"`
	IDADetails          []idaErrorDetail        `json:"ida_details,omitempty"`
	ProblemSummary      []string                `json:"problem_summary,omitempty"`
	Recommendations     []string                `json:"recommendations"`
	ModelOnlyAssessment bool                    `json:"model_only_assessment"`
}

type phonemeWordAssessment struct {
	ExpectedWord     string   `json:"expected_word"`
	ExpectedPhonemes []string `json:"expected_phonemes"`
	HeardWord        string   `json:"heard_word,omitempty"`
	HeardPhonemes    []string `json:"heard_phonemes,omitempty"`
	Status           string   `json:"status"`
	Issue            string   `json:"issue,omitempty"`
}

type idaAnalysis struct {
	Scheme        string           `json:"scheme"`
	Counts        idaErrorCounts   `json:"counts"`
	TotalErrors   int              `json:"total_errors"`
	Summary       []string         `json:"summary"`
	Details       []idaErrorDetail `json:"details"`
	TeachingFocus []string         `json:"teaching_focus"`
}

type idaErrorCounts struct {
	Insertions  int `json:"insertions"`
	Deletions   int `json:"deletions"`
	Alterations int `json:"alterations"`
}

type idaErrorDetail struct {
	Type             string   `json:"type"`
	Label            string   `json:"label"`
	ExpectedWord     string   `json:"expected_word,omitempty"`
	HeardWord        string   `json:"heard_word,omitempty"`
	ExpectedPhonemes []string `json:"expected_phonemes,omitempty"`
	HeardPhonemes    []string `json:"heard_phonemes,omitempty"`
	Severity         string   `json:"severity"`
	TeachingNote     string   `json:"teaching_note"`
}

func NewRuntimeFromEnv(version string) (*Runtime, error) {
	cfg, err := NewConfigFromEnv(version)
	if err != nil {
		return nil, err
	}
	return NewRuntime(cfg, &http.Client{Timeout: cfg.HTTPTimeout}), nil
}

func NewRuntime(cfg Config, httpClient *http.Client) *Runtime {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: cfg.HTTPTimeout}
	}
	return &Runtime{cfg: cfg, client: NewPronunciationClient(cfg.ModelURL, cfg.HFToken, httpClient)}
}

func (r *Runtime) NewServer() *mcpserver.MCPServer {
	s := mcpserver.NewMCPServer(ServerName, r.cfg.Version, mcpserver.WithToolCapabilities(false), mcpserver.WithRecovery())
	r.registerStatusTools(s)
	r.registerAnalysisTools(s)
	return s
}

func boolPtr(value bool) *bool { return &value }

func readOnlyAnnotation() mcp.ToolOption {
	return mcp.WithToolAnnotation(mcp.ToolAnnotation{
		ReadOnlyHint:    boolPtr(true),
		DestructiveHint: boolPtr(false),
		IdempotentHint:  boolPtr(true),
		OpenWorldHint:   boolPtr(false),
	})
}

func modelAnalysisAnnotation() mcp.ToolOption {
	return mcp.WithToolAnnotation(mcp.ToolAnnotation{
		ReadOnlyHint:    boolPtr(false),
		DestructiveHint: boolPtr(false),
		IdempotentHint:  boolPtr(false),
		OpenWorldHint:   boolPtr(true),
	})
}

func (r *Runtime) registerStatusTools(s *mcpserver.MCPServer) {
	s.AddTool(mcp.NewTool(
		"pronunciation_status",
		mcp.WithDescription("Inspect pronunciation MCP configuration, local FastAPI endpoint, and credential presence without exposing token values."),
		readOnlyAnnotation(),
	), r.statusHandler)
}

func (r *Runtime) registerAnalysisTools(s *mcpserver.MCPServer) {
	s.AddTool(mcp.NewTool(
		"pronunciation_check",
		mcp.WithDescription("Pronunciation teaching/checking tool: ask the user to speak a short target sentence, then analyze their recorded WAV/FLAC/MP3/M4A audio with the local pronunciation model. Provide expected_text for score, incorrect words, and coaching recommendations."),
		mcp.WithString("audio_path", mcp.Description("Path to a local audio file. Relative paths resolve under TASTECODE_CWD, then TASTECODE_WORKSPACE. Supports .wav, .flac, .mp3, and phone .m4a/.aac files when the local API has ffmpeg.")),
		mcp.WithString("audio_base64", mcp.Description("Base64-encoded audio bytes. Use instead of audio_path for recorded audio captured in-memory; set content_type for .m4a/.aac bytes.")),
		mcp.WithString("expected_text", mcp.Description("Short reference sentence the user was asked to speak. Required for pronunciation score and teaching feedback.")),
		mcp.WithString("content_type", mcp.Description("Audio MIME type such as audio/wav, audio/flac, audio/mpeg, audio/m4a, audio/mp4, or application/octet-stream.")),
		mcp.WithString("language", mcp.Description("Optional BCP-47 language hint for reporting; the configured model determines actual language support.")),
		modelAnalysisAnnotation(),
	), r.checkHandler)
}

func (r *Runtime) statusHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return okResult(map[string]any{
		"server":              "pronunciation",
		"runtime_server_name": ServerName,
		"model_url":           r.cfg.ModelURL,
		"local_api_url":       r.cfg.LocalAPIURL,
		"model":               r.cfg.ModelID,
		"model_dir":           r.cfg.ModelDir,
		"transport":           "stdio",
		"stdio_framing":       "line",
		"has_hf_api_token":    r.cfg.HFToken != "",
		"max_audio_bytes":     r.cfg.MaxAudioBytes,
		"timeout_seconds":     int(r.cfg.HTTPTimeout.Seconds()),
		"workspace":           r.cfg.Workspace,
		"cwd":                 r.cfg.CWD,
		"tools":               []string{"pronunciation_status", "pronunciation_check"},
		"discovery":           map[string]any{"server": "pronunciation", "tool": "__list_tools"},
		"privacy":             []string{"Audio bytes are sent to the configured local FastAPI/model endpoint when pronunciation_check is called.", "HF_API_TOKEN and Authorization headers are never returned in tool output."},
	})
}

func (r *Runtime) checkHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	audio, source, err := r.readAudio(req)
	if err != nil {
		return errorResult("AUDIO_INPUT_INVALID", err.Error())
	}
	if int64(len(audio)) > r.cfg.MaxAudioBytes {
		return errorResult("AUDIO_TOO_LARGE", fmt.Sprintf("audio payload is %d bytes; maximum is %d", len(audio), r.cfg.MaxAudioBytes))
	}
	contentType := strings.TrimSpace(req.GetString("content_type", ""))
	if contentType == "" {
		contentType = contentTypeForAudioSource(source)
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	inference, err := r.client.Infer(ctx, audio, contentType)
	if err != nil {
		return errorResult("MODEL_INFERENCE_FAILED", err.Error())
	}
	expected := strings.TrimSpace(req.GetString("expected_text", ""))
	assessment := assessPronunciation(expected, inference.Transcript)
	return okResult(map[string]any{
		"assessment":         assessment,
		"source":             source,
		"audio_bytes":        len(audio),
		"content_type":       contentType,
		"language":           strings.TrimSpace(req.GetString("language", "")),
		"model":              r.cfg.ModelID,
		"raw_model_response": inference.Raw,
	})
}

func (r *Runtime) readAudio(req mcp.CallToolRequest) ([]byte, string, error) {
	path := strings.TrimSpace(req.GetString("audio_path", ""))
	encoded := strings.TrimSpace(req.GetString("audio_base64", ""))
	if path == "" && encoded == "" {
		return nil, "", fmt.Errorf("provide audio_path or audio_base64")
	}
	if path != "" && encoded != "" {
		return nil, "", fmt.Errorf("provide only one of audio_path or audio_base64")
	}
	if encoded != "" {
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, "", fmt.Errorf("audio_base64 decode failed: %w", err)
		}
		return data, "audio_base64", nil
	}
	resolved, err := r.resolveAudioPath(path)
	if err != nil {
		return nil, "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, "", err
	}
	if info.IsDir() {
		return nil, "", fmt.Errorf("audio_path is a directory: %s", resolved)
	}
	if info.Size() > r.cfg.MaxAudioBytes {
		return nil, "", fmt.Errorf("audio file is %d bytes; maximum is %d", info.Size(), r.cfg.MaxAudioBytes)
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return nil, "", err
	}
	return data, resolved, nil
}

func (r *Runtime) resolveAudioPath(path string) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	var bases []string
	if r.cfg.CWD != "" {
		bases = append(bases, r.cfg.CWD)
	}
	if r.cfg.Workspace != "" && r.cfg.Workspace != r.cfg.CWD {
		bases = append(bases, r.cfg.Workspace)
	}
	for _, base := range bases {
		candidate := filepath.Join(base, path)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	if len(bases) > 0 {
		return filepath.Join(bases[0], path), nil
	}
	return filepath.Abs(path)
}

func contentTypeForAudioSource(source string) string {
	if source == "audio_base64" {
		return "application/octet-stream"
	}
	switch strings.ToLower(filepath.Ext(source)) {
	case ".wav", ".wave":
		return "audio/wav"
	case ".flac":
		return "audio/flac"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a":
		return "audio/m4a"
	case ".aac":
		return "audio/aac"
	case ".mp4":
		return "audio/mp4"
	default:
		return ""
	}
}

var wordPattern = regexp.MustCompile(`[\p{L}\p{N}']+`)

func assessPronunciation(expected, recognized string) pronunciationAssessment {
	recognized = strings.TrimSpace(recognized)
	if strings.TrimSpace(expected) == "" {
		return pronunciationAssessment{Score: 0, RecognizedText: recognized, ModelOnlyAssessment: true, Recommendations: []string{"Provide expected_text to calculate a pronunciation score and identify missing or incorrect words."}}
	}
	expWords := normalizeWords(expected)
	recWords := normalizeWords(recognized)
	missing, unexpected, matches := comparePronunciationWords(expWords, recWords)
	phonemeDetails, problemSummary := phonemeAssessmentDetails(expWords, recWords)
	ida := idaErrorAnalysis(phonemeDetails)
	incorrectSet := map[string]struct{}{}
	for _, w := range missing {
		incorrectSet[w] = struct{}{}
	}
	for _, w := range unexpected {
		incorrectSet[w] = struct{}{}
	}
	incorrect := keys(incorrectSet)
	score := 0
	if len(expWords) > 0 {
		score = int(float64(matches)/float64(len(expWords))*100.0 + 0.5)
	}
	return pronunciationAssessment{Score: score, RecognizedText: recognized, ExpectedText: expected, Incorrect: incorrect, MissingWords: missing, UnexpectedWords: unexpected, PhonemeDetails: phonemeDetails, IDAAnalysis: ida, IDADetails: ida.Details, ProblemSummary: problemSummary, Recommendations: recommendations(score, missing, unexpected, problemSummary), ModelOnlyAssessment: false}
}

func idaErrorAnalysis(details []phonemeWordAssessment) idaAnalysis {
	analysis := idaAnalysis{Scheme: "IDA pronunciation error analysis (Insertion, Deletion, Alteration)"}
	for _, detail := range details {
		switch detail.Status {
		case "extra":
			analysis.Counts.Insertions++
			analysis.Details = append(analysis.Details, idaErrorDetail{Type: "insertion", Label: "Insertion", HeardWord: detail.HeardWord, HeardPhonemes: detail.HeardPhonemes, Severity: "minor", TeachingNote: fmt.Sprintf("Extra word or sound %q was heard but is not in the target sentence.", detail.HeardWord)})
		case "missing":
			analysis.Counts.Deletions++
			analysis.Details = append(analysis.Details, idaErrorDetail{Type: "deletion", Label: "Deletion", ExpectedWord: detail.ExpectedWord, ExpectedPhonemes: detail.ExpectedPhonemes, Severity: "major", TeachingNote: fmt.Sprintf("The target word %q was not recognized; say it clearly and avoid dropping it.", detail.ExpectedWord)})
		case "substituted":
			analysis.Counts.Alterations++
			analysis.Details = append(analysis.Details, idaErrorDetail{Type: "alteration", Label: "Alteration", ExpectedWord: detail.ExpectedWord, HeardWord: detail.HeardWord, ExpectedPhonemes: detail.ExpectedPhonemes, HeardPhonemes: detail.HeardPhonemes, Severity: "moderate", TeachingNote: fmt.Sprintf("%q was heard as %q; compare the expected and heard sounds.", detail.ExpectedWord, detail.HeardWord)})
		}
	}
	analysis.TotalErrors = analysis.Counts.Insertions + analysis.Counts.Deletions + analysis.Counts.Alterations
	analysis.Summary = []string{
		fmt.Sprintf("Insertions: %d extra word/sound segment(s).", analysis.Counts.Insertions),
		fmt.Sprintf("Deletions: %d missing target word(s).", analysis.Counts.Deletions),
		fmt.Sprintf("Alterations: %d changed or substituted word sound(s).", analysis.Counts.Alterations),
	}
	switch {
	case analysis.Counts.Deletions > 0:
		analysis.TeachingFocus = append(analysis.TeachingFocus, "Say every target word; use short pauses so words are not dropped.")
	case analysis.Counts.Alterations > 0:
		analysis.TeachingFocus = append(analysis.TeachingFocus, "Compare the expected and heard phonemes for changed words.")
	case analysis.Counts.Insertions > 0:
		analysis.TeachingFocus = append(analysis.TeachingFocus, "Remove extra filler sounds and keep the sentence concise.")
	default:
		analysis.TeachingFocus = append(analysis.TeachingFocus, "No IDA pronunciation errors detected.")
	}
	return analysis
}

func normalizeWords(text string) []string {
	matches := wordPattern.FindAllString(strings.ToLower(text), -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if strings.TrimSpace(m) != "" {
			out = append(out, strings.TrimSpace(m))
		}
	}
	return out
}

func phonemeAssessmentDetails(expected, recognized []string) ([]phonemeWordAssessment, []string) {
	used := make([]bool, len(recognized))
	details := make([]phonemeWordAssessment, 0, len(expected))
	var problems []string
	for _, exp := range expected {
		expPhonemes := phonemesForWord(exp)
		bestIndex := -1
		bestDistance := 1 << 30
		for i, rec := range recognized {
			if used[i] {
				continue
			}
			d := levenshtein(phoneticKey(exp), phoneticKey(rec))
			if wordsSimilar(exp, rec) {
				d -= 1000
			}
			if d < bestDistance {
				bestDistance = d
				bestIndex = i
			}
		}
		if bestIndex < 0 {
			issue := "missing word; no corresponding voice segment was recognized"
			details = append(details, phonemeWordAssessment{ExpectedWord: exp, ExpectedPhonemes: expPhonemes, Status: "missing", Issue: issue})
			problems = append(problems, fmt.Sprintf("%q is missing; say %s.", exp, strings.Join(expPhonemes, " ")))
			continue
		}
		rec := recognized[bestIndex]
		recPhonemes := phonemesForRecognizedToken(rec)
		if wordsSimilar(exp, rec) {
			used[bestIndex] = true
			details = append(details, phonemeWordAssessment{ExpectedWord: exp, ExpectedPhonemes: expPhonemes, HeardWord: rec, HeardPhonemes: recPhonemes, Status: "matched"})
			continue
		}
		used[bestIndex] = true
		issue := describePhonemeIssue(exp, rec, expPhonemes, recPhonemes)
		details = append(details, phonemeWordAssessment{ExpectedWord: exp, ExpectedPhonemes: expPhonemes, HeardWord: rec, HeardPhonemes: recPhonemes, Status: "substituted", Issue: issue})
		problems = append(problems, fmt.Sprintf("For %q, expected %s but heard %s (%q).", exp, strings.Join(expPhonemes, " "), strings.Join(recPhonemes, " "), rec))
	}
	for i, rec := range recognized {
		if used[i] {
			continue
		}
		recPhonemes := phonemesForRecognizedToken(rec)
		issue := "extra sound/word not present in the target sentence"
		details = append(details, phonemeWordAssessment{HeardWord: rec, HeardPhonemes: recPhonemes, Status: "extra", Issue: issue})
		problems = append(problems, fmt.Sprintf("Extra voice segment %q was heard as %s.", rec, strings.Join(recPhonemes, " ")))
	}
	return details, problems
}

func describePhonemeIssue(expected, recognized string, expectedPhonemes, heardPhonemes []string) string {
	if len(heardPhonemes) == 0 {
		return "the model could not identify the user voice phonemes for this word"
	}
	expKey := phoneticKey(expected)
	recKey := phoneticKey(recognized)
	switch {
	case expKey == "" || recKey == "":
		return "phoneme mismatch; compare the expected and heard sounds"
	case firstRune(expKey) != firstRune(recKey):
		return fmt.Sprintf("starts with the wrong sound: expected /%c/ but heard /%c/", firstRune(expKey), firstRune(recKey))
	case lastRune(expKey) != lastRune(recKey):
		return fmt.Sprintf("ends with the wrong sound: expected /%c/ but heard /%c/", lastRune(expKey), lastRune(recKey))
	default:
		return "middle vowel/consonant sounds differ; slow down and pronounce each phoneme clearly"
	}
}

func firstRune(value string) rune {
	for _, r := range value {
		return r
	}
	return 0
}

func lastRune(value string) rune {
	var last rune
	for _, r := range value {
		last = r
	}
	return last
}

func phonemesForWord(word string) []string {
	word = strings.ToLower(strings.TrimSpace(word))
	if phonemes, ok := commonEnglishPhonemes[word]; ok {
		return append([]string(nil), phonemes...)
	}
	return phonemeSymbolsFromKey(phoneticKey(word))
}

func phonemesForRecognizedToken(token string) []string {
	token = strings.ToLower(strings.TrimSpace(token))
	if token == "" {
		return nil
	}
	if looksIPALike(token) {
		return splitPhonemeRunes(token)
	}
	return phonemesForWord(token)
}

func looksIPALike(token string) bool {
	for _, r := range token {
		if r > 127 {
			return true
		}
	}
	return false
}

func splitPhonemeRunes(token string) []string {
	replacements := []struct{ old, new string }{
		{"aɪ", "aɪ "}, {"eɪ", "eɪ "}, {"oʊ", "oʊ "}, {"ɔɪ", "ɔɪ "}, {"aʊ", "aʊ "},
		{"tʃ", "tʃ "}, {"dʒ", "dʒ "},
	}
	for _, repl := range replacements {
		token = strings.ReplaceAll(token, repl.old, repl.new)
	}
	var out []string
	for _, field := range strings.Fields(token) {
		for _, r := range field {
			if r == 'ˈ' || r == 'ˌ' || r == 'ː' {
				continue
			}
			out = append(out, string(r))
		}
	}
	if len(out) == 0 {
		return phonemeSymbolsFromKey(phoneticKey(token))
	}
	return out
}

func phonemeSymbolsFromKey(key string) []string {
	var out []string
	for _, r := range key {
		out = append(out, string(r))
	}
	return out
}

var commonEnglishPhonemes = map[string][]string{
	"a":        {"AH"},
	"about":    {"AH", "B", "AW", "T"},
	"are":      {"AA", "R"},
	"code":     {"K", "OW", "D"},
	"hello":    {"HH", "EH", "L", "OW"},
	"is":       {"IH", "Z"},
	"sentence": {"S", "EH", "N", "T", "AH", "N", "S"},
	"shining":  {"SH", "AY", "N", "IH", "NG"},
	"short":    {"SH", "AO", "R", "T"},
	"sun":      {"S", "AH", "N"},
	"taste":    {"T", "EY", "S", "T"},
	"the":      {"DH", "AH"},
	"today":    {"T", "AH", "D", "EY"},
	"what":     {"W", "AH", "T"},
	"world":    {"W", "ER", "L", "D"},
	"you":      {"Y", "UW"},
}

func comparePronunciationWords(expected, recognized []string) ([]string, []string, int) {
	used := make([]bool, len(recognized))
	var missing []string
	matches := 0
	for _, exp := range expected {
		matchIndex := -1
		for i, rec := range recognized {
			if used[i] {
				continue
			}
			if wordsSimilar(exp, rec) {
				matchIndex = i
				break
			}
		}
		if matchIndex >= 0 {
			used[matchIndex] = true
			matches++
		} else {
			missing = append(missing, exp)
		}
	}
	var unexpected []string
	for i, rec := range recognized {
		if !used[i] {
			unexpected = append(unexpected, rec)
		}
	}
	return missing, unexpected, matches
}

func wordsSimilar(expected, recognized string) bool {
	expected = strings.TrimSpace(strings.ToLower(expected))
	recognized = strings.TrimSpace(strings.ToLower(recognized))
	if expected == "" || recognized == "" {
		return false
	}
	if expected == recognized {
		return true
	}
	expKey := phoneticKey(expected)
	recKey := phoneticKey(recognized)
	if expKey == "" || recKey == "" {
		return false
	}
	if expKey == recKey {
		return true
	}
	distance := levenshtein(expKey, recKey)
	limit := 0
	if len(expKey) >= 4 || len(recKey) >= 4 {
		limit = 1
	}
	if len(expKey) >= 7 || len(recKey) >= 7 {
		limit = 2
	}
	return distance <= limit
}

func phoneticKey(word string) string {
	word = strings.ToLower(strings.TrimSpace(word))
	replacements := []struct{ old, new string }{
		{"aɪ", "i"}, {"eɪ", "a"}, {"oʊ", "o"}, {"ɔɪ", "oi"}, {"aʊ", "ow"},
		{"tʃ", "ch"}, {"dʒ", "j"}, {"ʃ", "sh"}, {"ʒ", "zh"}, {"θ", "th"}, {"ð", "th"}, {"ŋ", "ng"},
		{"ɑ", "a"}, {"æ", "a"}, {"ɐ", "a"}, {"ɒ", "o"}, {"ɔ", "o"}, {"ə", "a"}, {"ɚ", "er"}, {"ɝ", "er"},
		{"ɛ", "e"}, {"ɜ", "e"}, {"ɪ", "i"}, {"iː", "i"}, {"ʊ", "u"}, {"uː", "u"}, {"ʌ", "u"},
		{"ɡ", "g"}, {"ɾ", "t"}, {"ʔ", ""}, {"ː", ""}, {"ˈ", ""}, {"ˌ", ""},
	}
	for _, repl := range replacements {
		word = strings.ReplaceAll(word, repl.old, repl.new)
	}
	var b strings.Builder
	last := rune(0)
	for _, r := range word {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if r == last && r != '0' {
				continue
			}
			b.WriteRune(r)
			last = r
		}
	}
	key := b.String()
	key = strings.ReplaceAll(key, "c", "k")
	if len(key) > 3 && strings.HasSuffix(key, "e") {
		key = strings.TrimSuffix(key, "e")
	}
	return key
}

func levenshtein(a, b string) int {
	ar := []rune(a)
	br := []rune(b)
	if len(ar) == 0 {
		return len(br)
	}
	if len(br) == 0 {
		return len(ar)
	}
	prev := make([]int, len(br)+1)
	cur := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		cur[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 0
			if ar[i-1] != br[j-1] {
				cost = 1
			}
			cur[j] = minInt(cur[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(br)]
}

func minInt(values ...int) int {
	min := values[0]
	for _, value := range values[1:] {
		if value < min {
			min = value
		}
	}
	return min
}

func multisetDiff(a, b []string) []string {
	counts := map[string]int{}
	for _, w := range b {
		counts[w]++
	}
	var diff []string
	for _, w := range a {
		if counts[w] > 0 {
			counts[w]--
		} else {
			diff = append(diff, w)
		}
	}
	return diff
}

func keys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func recommendations(score int, missing, unexpected, problemSummary []string) []string {
	var rec []string
	if score >= 90 {
		rec = append(rec, "Great pronunciation match. Keep practicing rhythm and intonation for consistency.")
	} else if score >= 70 {
		rec = append(rec, "Good attempt. Re-record slowly and emphasize the missing or substituted words.")
	} else {
		rec = append(rec, "Practice the phrase in smaller chunks, then re-record with clear pauses between difficult words.")
	}
	if len(missing) > 0 {
		rec = append(rec, "Focus on clearly pronouncing: "+strings.Join(uniqueSorted(missing), ", ")+".")
	}
	if len(unexpected) > 0 {
		rec = append(rec, "The model heard extra/substituted words: "+strings.Join(uniqueSorted(unexpected), ", ")+". Compare these against the target phrase.")
	}
	if len(problemSummary) > 0 {
		rec = append(rec, "Sound-level feedback: "+strings.Join(problemSummary, " "))
	}
	return rec
}

func uniqueSorted(values []string) []string {
	set := map[string]struct{}{}
	for _, v := range values {
		set[v] = struct{}{}
	}
	return keys(set)
}
