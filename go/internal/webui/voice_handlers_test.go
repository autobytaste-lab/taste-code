// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	part, err := writer.CreateFormFile("file", "speech.wav")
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
	if gotFile != "speech.wav" {
		t.Fatalf("filename = %q, want speech.wav", gotFile)
	}
	var decoded voiceTranscribeResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.OK || decoded.Text != "hello tastecode" || decoded.Language != "en" || decoded.Model != "test-model" {
		t.Fatalf("decoded = %+v", decoded)
	}
}

func TestHandleVoiceTranscribeConvertsBrowserRecordingBeforeProxy(t *testing.T) {
	originalConverter := runtimeVoiceUploadConverter
	runtimeVoiceUploadConverter = func(inputPath string) (string, string, string, bool, error) {
		data, err := os.ReadFile(inputPath)
		if err != nil {
			return "", "", "", false, err
		}
		if string(data) != "fake webm audio" {
			return "", "", "", false, errUnexpectedTestData
		}
		outputPath := strings.TrimSuffix(inputPath, filepath.Ext(inputPath)) + ".wav"
		if err := os.WriteFile(outputPath, []byte("fake wav audio"), 0o600); err != nil {
			return "", "", "", false, err
		}
		return outputPath, filepath.Base(outputPath), "audio/wav", true, nil
	}
	t.Cleanup(func() { runtimeVoiceUploadConverter = originalConverter })

	var gotFile string
	var gotData string
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
			return
		}
		if r.URL.Path != "/v1/audio/transcriptions" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("ParseMultipartForm: %v", err)
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Fatalf("FormFile: %v", err)
		}
		defer file.Close()
		gotFile = header.Filename
		data, _ := io.ReadAll(file)
		gotData = string(data)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"text": "converted"})
	}))
	defer sidecar.Close()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "speech.webm")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("fake webm audio"))
	_ = writer.Close()

	s := &Server{audioInference: NewAudioInferenceManager(audioInferenceConfig{Enabled: true, AutoStart: false, BaseURL: sidecar.URL, CWD: t.TempDir(), Command: []string{"go"}, STTModel: defaultAudioSTTModel})}
	req := httptest.NewRequest(http.MethodPost, "/api/voice/transcribe", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rr := httptest.NewRecorder()

	s.handleVoiceTranscribe(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if gotFile != "speech.wav" {
		t.Fatalf("filename = %q, want speech.wav", gotFile)
	}
	if gotData != "fake wav audio" {
		t.Fatalf("data = %q, want converted wav", gotData)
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
	part, err := writer.CreateFormFile("file", "speech.wav")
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

func TestHandleVoiceTranscribeAutostartsVLLMMLXInference(t *testing.T) {
	if helperArgIndex := voiceTranscribeHelperArgIndex(); helperArgIndex >= 0 {
		runVoiceTranscribeVLLMMLXHelper(t, os.Args[helperArgIndex+1])
		return
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	baseURL := "http://" + listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	model := "mlx-community/whisper-large-v3-turbo-test"
	cmd := []string{os.Args[0], "-test.run=TestHandleVoiceTranscribeAutostartsVLLMMLXInference", "--", "helper-vllm-mlx-audio", baseURL}
	manager := NewAudioInferenceManager(audioInferenceConfig{
		Enabled:   true,
		AutoStart: true,
		BaseURL:   baseURL,
		CWD:       t.TempDir(),
		Command:   cmd,
		STTModel:  model,
	})
	manager.startTimeout = 5 * time.Second
	t.Cleanup(func() { _ = manager.Stop(context.Background()) })

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "speech.wav")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("fake vllm-mlx audio"))
	_ = writer.WriteField("language", "en")
	_ = writer.Close()

	s := &Server{audioInference: manager}
	req := httptest.NewRequest(http.MethodPost, "/api/voice/transcribe", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rr := httptest.NewRecorder()

	s.handleVoiceTranscribe(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rr.Code, http.StatusOK, rr.Body.String())
	}
	var decoded voiceTranscribeResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.OK || decoded.Text != "autostarted vllm mlx transcription" || decoded.Language != "en" || decoded.Model != model {
		t.Fatalf("decoded = %+v", decoded)
	}
	status := manager.Status(context.Background())
	if status.State != "running" || status.Ownership != "tastecode" || status.PID == 0 {
		t.Fatalf("audio inference was not autostarted and tracked: %+v", status)
	}
}

func voiceTranscribeHelperArgIndex() int {
	for i, arg := range os.Args {
		if arg == "helper-vllm-mlx-audio" && i+1 < len(os.Args) {
			return i
		}
	}
	return -1
}

func runVoiceTranscribeVLLMMLXHelper(t *testing.T, baseURL string) {
	t.Helper()
	if baseURL == "" {
		fmt.Fprintln(os.Stderr, "missing helper base url")
		os.Exit(2)
	}
	hostPort := strings.TrimPrefix(baseURL, "http://")
	hostPort = strings.TrimPrefix(hostPort, "https://")
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
		case "/v1/audio/transcriptions":
			if r.Method != http.MethodPost {
				http.Error(w, "method", http.StatusMethodNotAllowed)
				return
			}
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if got := r.FormValue("language"); got != "en" {
				http.Error(w, "language="+got, http.StatusBadRequest)
				return
			}
			model := r.FormValue("model")
			file, header, err := r.FormFile("file")
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			defer file.Close()
			data, _ := io.ReadAll(file)
			if header.Filename != "speech.wav" || string(data) != "fake vllm-mlx audio" {
				http.Error(w, "bad file", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"text":     "autostarted vllm mlx transcription",
				"language": "en",
				"model":    model,
			})
		default:
			http.NotFound(w, r)
		}
	})}
	listener, err := net.Listen("tcp", hostPort)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
