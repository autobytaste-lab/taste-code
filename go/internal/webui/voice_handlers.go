package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const maxVoiceTranscribeBytes = 64 << 20

type voiceTranscribeResponse struct {
	OK       bool                     `json:"ok"`
	Text     string                   `json:"text"`
	Language string                   `json:"language,omitempty"`
	Model    string                   `json:"model,omitempty"`
	Segments []map[string]interface{} `json:"segments,omitempty"`
}

type runtimeUploadResponse struct {
	OK          bool   `json:"ok"`
	Path        string `json:"path"`
	Name        string `json:"name"`
	ContentType string `json:"contentType,omitempty"`
	Size        int64  `json:"size"`
}

var unsafeVoiceUploadFileNamePattern = regexp.MustCompile(`[\x00-\x1f\x7f/\\:*?"<>|]+`)

type runtimeUploadConvertFunc func(inputPath string) (outputPath string, outputName string, outputContentType string, cleanupInput bool, err error)

var runtimeVoiceUploadConverter runtimeUploadConvertFunc = convertRuntimeVoiceUploadToWAV

func (s *Server) audioInferenceConfig() audioInferenceConfig {
	if s != nil && s.audioInference != nil {
		return s.audioInference.Config()
	}
	workspaceRoot := ""
	if s != nil {
		workspaceRoot = s.cfg.CWD
	}
	return resolveAudioInferenceConfig(workspaceRoot)
}

func (s *Server) readyAudioInferenceBaseURL(ctx context.Context) (string, audioInferenceStatus, error) {
	if s != nil && s.audioInference != nil {
		return s.audioInference.ReadyBaseURL(ctx)
	}
	workspaceRoot := ""
	if s != nil {
		workspaceRoot = s.cfg.CWD
	}
	manager := NewAudioInferenceManager(resolveAudioInferenceConfig(workspaceRoot))
	return manager.ReadyBaseURL(ctx)
}

// Server.handleVoiceTranscribe implements the handle voice transcribe operation for the Server
// receiver.
func (s *Server) handleVoiceTranscribe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxVoiceTranscribeBytes)
	if err := r.ParseMultipartForm(maxVoiceTranscribeBytes); err != nil {
		writeAPIError(w, http.StatusBadRequest, APIError{
			Code:    "invalid_voice_upload",
			Message: "Voice upload must be multipart form data with a file field.",
			Detail:  err.Error(),
		})
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, APIError{
			Code:    "voice_file_required",
			Message: "A voice audio file is required.",
			Field:   "file",
		})
		return
	}
	defer file.Close()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	forwardFile := file
	forwardName := header.Filename
	if converted, cleanup, err := prepareVoiceTranscriptionUpload(file, header.Filename); err != nil {
		writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, "voice_proxy_failed", "Failed to prepare voice audio for transcription."))
		return
	} else if converted != nil {
		defer func() {
			_ = converted.Close()
			if cleanup != "" {
				_ = os.RemoveAll(cleanup)
			}
		}()
		forwardFile = converted
		forwardName = strings.TrimSuffix(header.Filename, filepath.Ext(header.Filename)) + ".wav"
	}
	part, err := writer.CreateFormFile("file", forwardName)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, "voice_proxy_failed", "Failed to prepare voice transcription request."))
		return
	}
	if _, err := io.Copy(part, forwardFile); err != nil {
		writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, "voice_proxy_failed", "Failed to read uploaded voice audio."))
		return
	}
	language := strings.TrimSpace(r.FormValue("language"))
	if language != "" && !strings.EqualFold(language, "auto") {
		_ = writer.WriteField("language", language)
	}
	baseURL, _, err := s.readyAudioInferenceBaseURL(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, APIError{
			Code:       "voice_service_unavailable",
			Message:    "TasteCode audio inference is unavailable.",
			Detail:     err.Error(),
			Retryable:  true,
			Suggestion: "Start TasteCode audio inference from Settings or configure TASTECODE_AUDIO_INFERENCE_URL.",
		})
		return
	}
	cfg := s.audioInferenceConfig()
	if strings.TrimSpace(cfg.STTModel) != "" {
		_ = writer.WriteField("model", strings.TrimSpace(cfg.STTModel))
	}
	if err := writer.Close(); err != nil {
		writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, "voice_proxy_failed", "Failed to finalize voice transcription request."))
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, baseURL+"/v1/audio/transcriptions", &body)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, "voice_proxy_failed", "Failed to create voice transcription request."))
		return
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	client := http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, APIError{
			Code:       "voice_service_unavailable",
			Message:    "TasteCode audio inference is unavailable.",
			Detail:     err.Error(),
			Retryable:  true,
			Suggestion: "Start TasteCode audio inference from Settings or configure TASTECODE_AUDIO_INFERENCE_URL.",
		})
		return
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxVoiceTranscribeBytes))
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, apiErrorFrom(err, "voice_service_failed", "Failed to read MLX Whisper response."))
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeAPIError(w, http.StatusBadGateway, APIError{
			Code:      "voice_service_failed",
			Message:   "MLX Whisper transcription failed.",
			Detail:    string(payload),
			Retryable: true,
		})
		return
	}

	var decoded voiceTranscribeResponse
	if err := json.Unmarshal(payload, &decoded); err != nil {
		writeAPIError(w, http.StatusBadGateway, apiErrorFrom(err, "voice_service_invalid_response", "MLX Whisper returned invalid JSON."))
		return
	}
	if strings.TrimSpace(decoded.Text) == "" {
		decoded.OK = true
		writeJSON(w, http.StatusOK, decoded)
		return
	}
	decoded.OK = true
	writeJSON(w, http.StatusOK, decoded)
}

// Server.handleAttachmentUpload implements a browser-safe generic upload endpoint for chat
// attachments. Flutter web cannot hand local file paths to the runtime, so this route persists
// multipart bytes in a runtime-owned temporary file and returns that server-local path.
func (s *Server) handleAttachmentUpload(w http.ResponseWriter, r *http.Request) {
	s.handleRuntimeUpload(w, r, runtimeUploadOptions{
		invalidCode:       "invalid_attachment_upload",
		invalidMessage:    "Attachment upload must be multipart form data with a file field.",
		requiredCode:      "attachment_file_required",
		requiredMessage:   "An attachment file is required.",
		tempDirPattern:    "tastecode_ui_attachment_uploads_",
		defaultFileName:   "attachment",
		failedCode:        "attachment_upload_failed",
		createDirMessage:  "Failed to create temporary attachment upload directory.",
		createFileMessage: "Failed to create temporary attachment upload file.",
		saveMessage:       "Failed to save uploaded attachment.",
		finalizeMessage:   "Failed to finalize uploaded attachment.",
		emptyCode:         "empty_attachment_upload",
		emptyMessage:      "Uploaded attachment was empty.",
	})
}

// Server.handleVoiceUpload implements a small browser-safe upload endpoint for
// live microphone recordings that must be consumed by local MCP servers via an
// audio_path argument.
func (s *Server) handleVoiceUpload(w http.ResponseWriter, r *http.Request) {
	s.handleRuntimeUpload(w, r, runtimeUploadOptions{
		invalidCode:       "invalid_voice_upload",
		invalidMessage:    "Voice upload must be multipart form data with a file field.",
		requiredCode:      "voice_file_required",
		requiredMessage:   "A voice audio file is required.",
		tempDirPattern:    "tastecode_ui_voice_uploads_",
		defaultFileName:   "recording.webm",
		failedCode:        "voice_upload_failed",
		createDirMessage:  "Failed to create temporary voice upload directory.",
		createFileMessage: "Failed to create temporary voice upload file.",
		saveMessage:       "Failed to save uploaded voice audio.",
		finalizeMessage:   "Failed to finalize uploaded voice audio.",
		emptyCode:         "empty_voice_upload",
		emptyMessage:      "Uploaded voice audio was empty.",
		convert:           runtimeVoiceUploadConverter,
		convertMessage:    "Failed to convert uploaded voice audio to WAV.",
	})
}

type runtimeUploadOptions struct {
	invalidCode       string
	invalidMessage    string
	requiredCode      string
	requiredMessage   string
	tempDirPattern    string
	defaultFileName   string
	failedCode        string
	createDirMessage  string
	createFileMessage string
	saveMessage       string
	finalizeMessage   string
	emptyCode         string
	emptyMessage      string
	convert           runtimeUploadConvertFunc
	convertMessage    string
}

func (s *Server) handleRuntimeUpload(w http.ResponseWriter, r *http.Request, opts runtimeUploadOptions) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxVoiceTranscribeBytes)
	if err := r.ParseMultipartForm(maxVoiceTranscribeBytes); err != nil {
		writeAPIError(w, http.StatusBadRequest, APIError{
			Code:    opts.invalidCode,
			Message: opts.invalidMessage,
			Detail:  err.Error(),
		})
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, APIError{
			Code:    opts.requiredCode,
			Message: opts.requiredMessage,
			Field:   "file",
		})
		return
	}
	defer file.Close()

	dir, err := os.MkdirTemp("", opts.tempDirPattern)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, opts.failedCode, opts.createDirMessage))
		return
	}

	name := sanitizeRuntimeUploadFileName(header.Filename, opts.defaultFileName)
	path := filepath.Join(dir, name)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		_ = os.RemoveAll(dir)
		writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, opts.failedCode, opts.createFileMessage))
		return
	}
	size, copyErr := io.Copy(out, file)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.RemoveAll(dir)
		if copyErr != nil {
			writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(copyErr, opts.failedCode, opts.saveMessage))
		} else {
			writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(closeErr, opts.failedCode, opts.finalizeMessage))
		}
		return
	}
	if size <= 0 {
		_ = os.RemoveAll(dir)
		writeAPIError(w, http.StatusBadRequest, APIError{
			Code:    opts.emptyCode,
			Message: opts.emptyMessage,
			Field:   "file",
		})
		return
	}

	contentType := strings.TrimSpace(header.Header.Get("Content-Type"))
	if opts.convert != nil {
		convertedPath, convertedName, convertedContentType, cleanupInput, err := opts.convert(path)
		if err != nil {
			_ = os.RemoveAll(dir)
			writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, opts.failedCode, opts.convertMessage))
			return
		}
		if cleanupInput && convertedPath != path {
			_ = os.Remove(path)
		}
		path = convertedPath
		if strings.TrimSpace(convertedName) != "" {
			name = convertedName
		} else {
			name = filepath.Base(path)
		}
		if strings.TrimSpace(convertedContentType) != "" {
			contentType = convertedContentType
		}
		if info, statErr := os.Stat(path); statErr == nil {
			size = info.Size()
		}
	}

	writeJSON(w, http.StatusOK, runtimeUploadResponse{
		OK:          true,
		Path:        path,
		Name:        name,
		ContentType: contentType,
		Size:        size,
	})
}

func prepareVoiceTranscriptionUpload(file multipart.File, filename string) (multipart.File, string, error) {
	if strings.EqualFold(filepath.Ext(filename), ".wav") {
		return nil, "", nil
	}
	tempDir, err := os.MkdirTemp("", "tastecode_ui_voice_transcribe_")
	if err != nil {
		return nil, "", err
	}
	cleanupOnError := true
	defer func() {
		if cleanupOnError {
			_ = os.RemoveAll(tempDir)
		}
	}()

	inputName := sanitizeVoiceUploadFileName(filename)
	if inputName == "" {
		inputName = "recording.webm"
	}
	inputPath := filepath.Join(tempDir, inputName)
	out, err := os.OpenFile(inputPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, "", err
	}
	if _, err := io.Copy(out, file); err != nil {
		_ = out.Close()
		return nil, "", err
	}
	if err := out.Close(); err != nil {
		return nil, "", err
	}

	outputPath, _, _, cleanupInput, err := runtimeVoiceUploadConverter(inputPath)
	if err != nil {
		return nil, "", err
	}
	if cleanupInput && outputPath != inputPath {
		_ = os.Remove(inputPath)
	}
	converted, err := os.Open(outputPath)
	if err != nil {
		return nil, "", err
	}
	cleanupOnError = false
	return converted, tempDir, nil
}

func convertRuntimeVoiceUploadToWAV(inputPath string) (string, string, string, bool, error) {
	if strings.EqualFold(filepath.Ext(inputPath), ".wav") {
		return inputPath, filepath.Base(inputPath), "audio/wav", false, nil
	}
	outputPath := strings.TrimSuffix(inputPath, filepath.Ext(inputPath)) + ".wav"
	if outputPath == inputPath {
		outputPath = inputPath + ".wav"
	}
	cmd := exec.Command("ffmpeg",
		"-hide_banner",
		"-loglevel", "error",
		"-y",
		"-i", inputPath,
		"-vn",
		"-acodec", "pcm_s16le",
		"-ar", "16000",
		"-ac", "1",
		outputPath,
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if detail != "" {
			return "", "", "", false, fmt.Errorf("ffmpeg audio conversion failed: %w: %s", err, detail)
		}
		return "", "", "", false, fmt.Errorf("ffmpeg audio conversion failed: %w", err)
	}
	if info, err := os.Stat(outputPath); err != nil {
		return "", "", "", false, err
	} else if info.Size() <= 0 {
		return "", "", "", false, fmt.Errorf("ffmpeg produced an empty WAV file")
	}
	return outputPath, filepath.Base(outputPath), "audio/wav", true, nil
}

func sanitizeRuntimeUploadFileName(name string, fallback string) string {
	base := strings.TrimSpace(filepath.Base(name))
	base = unsafeVoiceUploadFileNamePattern.ReplaceAllString(base, "_")
	base = strings.Join(strings.Fields(base), " ")
	if base == "" || base == "." || base == ".." {
		base = strings.TrimSpace(fallback)
	}
	if base == "" || base == "." || base == ".." {
		return "upload"
	}
	if len(base) > 120 {
		base = base[len(base)-120:]
	}
	return base
}

func sanitizeVoiceUploadFileName(name string) string {
	return sanitizeRuntimeUploadFileName(name, "recording.webm")
}

// Server.handleAudioInferenceSpeak implements the handle audio inference speak operation for the Server receiver.
func (s *Server) handleAudioInferenceSpeak(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}

	var req struct {
		Text   string  `json:"text"`
		Voice  string  `json:"voice,omitempty"`
		Model  string  `json:"model,omitempty"`
		Speed  float64 `json:"speed,omitempty"`
		Format string  `json:"format,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, APIError{
			Code:    "invalid_speak_request",
			Message: "A JSON body with a 'text' field is required.",
		})
		return
	}

	text := strings.TrimSpace(req.Text)
	if text == "" {
		writeAPIError(w, http.StatusBadRequest, APIError{
			Code:    "empty_text",
			Message: "'text' must not be empty.",
		})
		return
	}

	baseURL, _, err := s.readyAudioInferenceBaseURL(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, APIError{
			Code:       "voice_service_unavailable",
			Message:    "TasteCode audio inference is unavailable.",
			Detail:     err.Error(),
			Retryable:  true,
			Suggestion: "Start TasteCode audio inference from Settings or configure TASTECODE_AUDIO_INFERENCE_URL.",
		})
		return
	}

	ttsModel := strings.TrimSpace(req.Model)
	if ttsModel == "" {
		cfg := s.audioInferenceConfig()
		ttsModel = cfg.TTSModel
	}

	ttsVoice := strings.TrimSpace(req.Voice)
	if ttsVoice == "" {
		cfg := s.audioInferenceConfig()
		ttsVoice = cfg.TTSVoice
	}

	speed := req.Speed
	if speed <= 0 || speed > 5 {
		speed = 1.0
	}

	format := strings.TrimSpace(req.Format)
	if format == "" {
		format = "wav"
	}

	bodyMap := map[string]interface{}{
		"input":           text,
		"model":           ttsModel,
		"voice":           ttsVoice,
		"response_format": format,
		"speed":           speed,
	}

	bodyBytes, err := json.Marshal(bodyMap)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, "speak_encode_failed", "Failed to encode speak request."))
		return
	}

	ttsURL := baseURL + "/v1/audio/speech"
	client := http.Client{Timeout: 45 * time.Second}
	resp, err := client.Post(ttsURL, "application/json", bytes.NewReader(bodyBytes))
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, APIError{
			Code:       "voice_service_unavailable",
			Message:    "TasteCode audio inference is unavailable.",
			Detail:     err.Error(),
			Retryable:  true,
			Suggestion: "Start TasteCode audio inference from Settings or configure TASTECODE_AUDIO_INFERENCE_URL.",
		})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		payload, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		writeAPIError(w, http.StatusBadGateway, APIError{
			Code:      "voice_service_failed",
			Message:   "TTS synthesis failed.",
			Detail:    string(payload),
			Retryable: true,
		})
		return
	}

	contentType := "audio/mpeg"
	switch format {
	case "wav":
		contentType = "audio/wav"
	case "flac":
		contentType = "audio/flac"
	case "opus":
		contentType = "audio/ogg"
	default:
		contentType = "audio/mpeg"
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Text-Length", strconv.Itoa(len(text)))
	io.Copy(w, resp.Body)
}
