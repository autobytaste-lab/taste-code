package webui

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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
	var gotFile string
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	t.Setenv("TASTECODE_WHISPER_MLX_URL", sidecar.URL)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "speech.webm")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("fake audio"))
	_ = writer.WriteField("language", "en")
	_ = writer.Close()

	s := &Server{}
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
