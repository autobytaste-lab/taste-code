package webui

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"
)

const defaultWhisperMLXURL = "http://127.0.0.1:8766"
const maxVoiceTranscribeBytes = 64 << 20

type voiceTranscribeResponse struct {
	OK       bool                     `json:"ok"`
	Text     string                   `json:"text"`
	Language string                   `json:"language,omitempty"`
	Model    string                   `json:"model,omitempty"`
	Segments []map[string]interface{} `json:"segments,omitempty"`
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
	part, err := writer.CreateFormFile("file", header.Filename)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, "voice_proxy_failed", "Failed to prepare voice transcription request."))
		return
	}
	if _, err := io.Copy(part, file); err != nil {
		writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, "voice_proxy_failed", "Failed to read uploaded voice audio."))
		return
	}
	language := strings.TrimSpace(r.FormValue("language"))
	if language == "" {
		language = "auto"
	}
	_ = writer.WriteField("language", language)
	if err := writer.Close(); err != nil {
		writeAPIError(w, http.StatusInternalServerError, apiErrorFrom(err, "voice_proxy_failed", "Failed to finalize voice transcription request."))
		return
	}

	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("TASTECODE_WHISPER_MLX_URL")), "/")
	if baseURL == "" {
		baseURL = defaultWhisperMLXURL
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
			Message:    "MLX Whisper service is unavailable.",
			Detail:     err.Error(),
			Retryable:  true,
			Suggestion: "Start go/plugins/voice/services/whisper_mlx/run.sh or set TASTECODE_WHISPER_MLX_URL.",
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
