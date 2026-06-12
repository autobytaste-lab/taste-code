package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var errUnexpectedTestData = errors.New("unexpected test data")

func TestHandleVoiceUploadConvertsMultipartFileToWAV(t *testing.T) {
	originalConverter := runtimeVoiceUploadConverter
	runtimeVoiceUploadConverter = func(inputPath string) (string, string, string, bool, error) {
		data, err := os.ReadFile(inputPath)
		if err != nil {
			return "", "", "", false, err
		}
		if string(data) != "fake audio" {
			return "", "", "", false, errUnexpectedTestData
		}
		outputPath := strings.TrimSuffix(inputPath, filepath.Ext(inputPath)) + ".wav"
		if err := os.WriteFile(outputPath, []byte("fake wav"), 0o600); err != nil {
			return "", "", "", false, err
		}
		return outputPath, filepath.Base(outputPath), "audio/wav", true, nil
	}
	t.Cleanup(func() { runtimeVoiceUploadConverter = originalConverter })

	s := &Server{}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "C.m4a")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("fake audio"))
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/voice/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rr := httptest.NewRecorder()

	s.routes().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}
	var decoded runtimeUploadResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(filepath.Dir(decoded.Path)) }()
	if !decoded.OK || decoded.Name != "C.wav" || decoded.ContentType != "audio/wav" || decoded.Size != int64(len("fake wav")) {
		t.Fatalf("decoded = %+v", decoded)
	}
	if filepath.Ext(decoded.Path) != ".wav" {
		t.Fatalf("path = %q, want .wav", decoded.Path)
	}
	data, err := os.ReadFile(decoded.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "fake wav" {
		t.Fatalf("saved data = %q", string(data))
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(decoded.Path), "C.m4a")); !os.IsNotExist(err) {
		t.Fatalf("original upload still exists or stat failed: %v", err)
	}
}

func TestHandleAttachmentUploadRoutePersistsAudioFile(t *testing.T) {
	s := &Server{}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "C.m4a")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("fake audio"))
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/attachments/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rr := httptest.NewRecorder()

	s.routes().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}
	var decoded runtimeUploadResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(filepath.Dir(decoded.Path)) }()
	if !decoded.OK || decoded.Name != "C.m4a" || decoded.Size != int64(len("fake audio")) {
		t.Fatalf("decoded = %+v", decoded)
	}
}

// TestHandleVoiceTranscribeRequiresPost verifies the behavior covered by handle voice
// transcribe requires post.
func TestHandleVoiceTranscribeRequiresPost(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/voice/transcribe", nil)
	rr := httptest.NewRecorder()

	s.handleVoiceTranscribe(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusMethodNotAllowed)
	}
}

// TestHandleVoiceTranscribeRequiresFile verifies the behavior covered by handle voice
// transcribe requires file.
func TestHandleVoiceTranscribeRequiresFile(t *testing.T) {
	s := &Server{}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("language", "auto")
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/voice/transcribe", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rr := httptest.NewRecorder()

	s.handleVoiceTranscribe(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body=%s", rr.Code, http.StatusBadRequest, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "voice_file_required") {
		t.Fatalf("body = %s, want voice_file_required", rr.Body.String())
	}
}

// TestHandleVoiceTranscribeProxiesToWhisperService verifies the behavior covered by handle
// voice transcribe proxies to whisper service.
func TestHandleVoiceTranscribeProxiesToWhisperService(t *testing.T) {
	var gotLanguage string
	var gotModel string
	var gotFile string
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
			return
		}
		if r.URL.Path != "/v1/audio/transcriptions" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s", r.Method)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("ParseMultipartForm: %v", err)
		}
		gotLanguage = r.FormValue("language")
		gotModel = r.FormValue("model")
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Fatalf("FormFile: %v", err)
		}
		defer file.Close()
		gotFile = header.Filename
		data, _ := io.ReadAll(file)
		if string(data) != "fake audio" {
			t.Fatalf("file data = %q", string(data))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":       true,
			"text":     "hello tastecode",
			"language": "en",
			"model":    "test-model",
		})
	}))
	defer sidecar.Close()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "speech.webm")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("fake audio"))
	_ = writer.WriteField("language", "en")
	_ = writer.Close()

	s := &Server{audioInference: NewAudioInferenceManager(audioInferenceConfig{Enabled: true, AutoStart: false, BaseURL: sidecar.URL, CWD: t.TempDir(), Command: []string{"go"}, STTModel: defaultAudioSTTModel})}
	req := httptest.NewRequest(http.MethodPost, "/api/voice/transcribe", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rr := httptest.NewRecorder()

	s.handleVoiceTranscribe(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if gotLanguage != "en" {
		t.Fatalf("language = %q, want en", gotLanguage)
	}
	if gotModel != defaultAudioSTTModel {
		t.Fatalf("model = %q, want %q", gotModel, defaultAudioSTTModel)
	}
	if gotFile != "speech.webm" {
		t.Fatalf("filename = %q, want speech.webm", gotFile)
	}
	var decoded voiceTranscribeResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.OK || decoded.Text != "hello tastecode" || decoded.Language != "en" || decoded.Model != "test-model" {
		t.Fatalf("decoded = %+v", decoded)
	}
}

func TestHandleVoiceTranscribeOmitsAutoLanguage(t *testing.T) {
	var gotLanguage string
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("ParseMultipartForm: %v", err)
		}
		gotLanguage = r.FormValue("language")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"text": "hello"})
	}))
	defer sidecar.Close()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "speech.webm")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("fake audio"))
	_ = writer.WriteField("language", "auto")
	_ = writer.Close()

	s := &Server{audioInference: NewAudioInferenceManager(audioInferenceConfig{Enabled: true, AutoStart: false, BaseURL: sidecar.URL, CWD: t.TempDir(), Command: []string{"go"}, STTModel: defaultAudioSTTModel})}
	req := httptest.NewRequest(http.MethodPost, "/api/voice/transcribe", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rr := httptest.NewRecorder()
	s.handleVoiceTranscribe(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rr.Code, rr.Body.String())
	}
	if gotLanguage != "" {
		t.Fatalf("language = %q, want omitted", gotLanguage)
	}
}
