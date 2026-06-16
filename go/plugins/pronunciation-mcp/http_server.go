package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type httpCheckRequest struct {
	AudioPath    string `json:"audio_path,omitempty"`
	AudioBase64  string `json:"audio_base64,omitempty"`
	ExpectedText string `json:"expected_text,omitempty"`
	ContentType  string `json:"content_type,omitempty"`
	Language     string `json:"language,omitempty"`
}

func (r *Runtime) ServeHTTP(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", r.httpHealthHandler)
	mux.Handle("/status", r.withHTTPGuards(http.HandlerFunc(r.httpStatusHandler), true))
	mux.Handle("/check", r.withHTTPGuards(http.HandlerFunc(r.httpCheckHandler), true))
	mux.Handle("/v1/learning/pronunciation/check", r.withHTTPGuards(http.HandlerFunc(r.httpLearningPronunciationCheckHandler), true))
	mux.Handle("/v1/learning/speaking/check", r.withHTTPGuards(http.HandlerFunc(r.httpLearningSpeakingCheckHandler), true))
	if r.cfg.HTTPServeUI {
		mux.Handle("/", r.withHTTPGuards(r.httpUIHandler(), false))
	}

	addr := net.JoinHostPort(r.cfg.HTTPHost, fmt.Sprintf("%d", r.cfg.HTTPPort))
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       r.cfg.HTTPTimeout,
		WriteTimeout:      r.cfg.HTTPTimeout,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 * 1024,
	}

	errc := make(chan error, 1)
	go func() {
		err := srv.ListenAndServe()
		if err == http.ErrServerClosed {
			err = nil
		}
		errc <- err
	}()

	fmt.Printf("pronunciation HTTP server listening on http://%s\n", addr)
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return <-errc
	case err := <-errc:
		return err
	}
}

func (r *Runtime) httpHealthHandler(w http.ResponseWriter, req *http.Request) {
	r.setSecurityHeaders(w)
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use GET")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"status": "ok",
		},
	})
}

func (r *Runtime) httpStatusHandler(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use GET")
		return
	}
	if !r.requireHTTPAuth(w, req) {
		return
	}
	writeJSON(w, http.StatusOK, toolResponse{Success: true, Data: r.svc.Status("http")})
}

func (r *Runtime) httpCheckHandler(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST")
		return
	}
	if !r.requireHTTPAuth(w, req) {
		return
	}
	defer req.Body.Close()
	var input httpCheckRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, r.cfg.MaxAudioBytes+1024*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "REQUEST_INVALID", err.Error())
		return
	}
	payload, status := r.runHTTPCheck(req.Context(), input)
	writeJSON(w, status, payload)
}

func (r *Runtime) httpLearningPronunciationCheckHandler(w http.ResponseWriter, req *http.Request) {
	r.httpLearningAudioCheckHandler(w, req, "pronunciation")
}

func (r *Runtime) httpLearningSpeakingCheckHandler(w http.ResponseWriter, req *http.Request) {
	r.httpLearningAudioCheckHandler(w, req, "speaking")
}

func (r *Runtime) httpLearningAudioCheckHandler(w http.ResponseWriter, req *http.Request, kind string) {
	if req.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST")
		return
	}
	defer req.Body.Close()
	if err := req.ParseMultipartForm(r.cfg.MaxAudioBytes + 1024*1024); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "REQUEST_INVALID", err.Error())
		return
	}
	audio, header, err := readMultipartAudio(req.MultipartForm, r.cfg.MaxAudioBytes)
	if err != nil {
		writeHTTPError(w, http.StatusBadRequest, "AUDIO_INPUT_INVALID", err.Error())
		return
	}
	expected := strings.TrimSpace(req.FormValue("target_text"))
	if expected == "" {
		expected = strings.TrimSpace(req.FormValue("prompt"))
	}
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = contentTypeForAudioSource(header.Filename)
	}
	payload, status := r.runHTTPCheck(req.Context(), httpCheckRequest{
		AudioBase64:  base64.StdEncoding.EncodeToString(audio),
		ExpectedText: expected,
		ContentType:  contentType,
		Language:     strings.TrimSpace(req.FormValue("language")),
	})
	if status != http.StatusOK || !payload.Success {
		writeJSON(w, status, payload)
		return
	}
	assessment, _ := payload.Data["assessment"].(map[string]any)
	writeJSON(w, http.StatusOK, learningPayload(kind, expected, assessment))
}

func (r *Runtime) runHTTPCheck(ctx context.Context, input httpCheckRequest) (toolResponse, int) {
	if strings.TrimSpace(input.AudioPath) != "" && !r.cfg.HTTPAllowAudioPath {
		return toolResponse{Success: false, Error: &toolError{Code: "AUDIO_PATH_DISABLED", Message: "audio_path is disabled in HTTP mode; upload audio bytes instead"}}, http.StatusBadRequest
	}
	svcReq := PronunciationCheckRequest{
		AudioPath:    strings.TrimSpace(input.AudioPath),
		AudioBase64:  strings.TrimSpace(input.AudioBase64),
		ExpectedText: strings.TrimSpace(input.ExpectedText),
		ContentType:  strings.TrimSpace(input.ContentType),
		Language:     strings.TrimSpace(input.Language),
	}
	result := r.svc.Check(ctx, svcReq)
	if result.Error != nil {
		if result.ErrorCode == "AUDIO_TOO_LARGE" || result.ErrorCode == "AUDIO_INPUT_INVALID" {
			return toolResponse{Success: false, Error: &toolError{Code: result.ErrorCode, Message: redactSecrets(result.Error.Error())}}, http.StatusBadRequest
		}
		return toolResponse{Success: false, Error: &toolError{Code: "CHECK_FAILED", Message: redactSecrets(result.Error.Error())}}, http.StatusInternalServerError
	}
	data := map[string]any{
		"assessment":        result.Assessment,
		"assessment_source": "python",
	}
	if svcReq.Language != "" {
		data["language"] = svcReq.Language
	}
	return toolResponse{Success: true, Data: data}, http.StatusOK
}

func readMultipartAudio(form *multipart.Form, maxBytes int64) ([]byte, *multipart.FileHeader, error) {
	if form == nil || form.File == nil {
		return nil, nil, fmt.Errorf("missing multipart audio file")
	}
	files := form.File["audio"]
	if len(files) == 0 {
		return nil, nil, fmt.Errorf("missing multipart field: audio")
	}
	header := files[0]
	if header.Size > maxBytes {
		return nil, nil, fmt.Errorf("audio file is %d bytes; maximum is %d", header.Size, maxBytes)
	}
	file, err := header.Open()
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, nil, fmt.Errorf("audio file exceeds maximum of %d bytes", maxBytes)
	}
	return data, header, nil
}

func learningPayload(kind, expected string, assessment map[string]any) map[string]any {
	recognized, _ := assessment["recognized_text"].(string)
	score, _ := assessment["score"].(float64)
	if score == 0 {
		if scoreInt, ok := assessment["score"].(int); ok {
			score = float64(scoreInt)
		}
	}
	feedback := map[string]any{
		"summary":       "Pronunciation assessment complete.",
		"pronunciation": "Review the word-level notes and practice the highlighted sounds.",
		"next_practice": "Repeat the target sentence slowly, then at natural speed.",
	}
	if recs, ok := assessment["recommendations"].([]any); ok && len(recs) > 0 {
		parts := make([]string, 0, len(recs))
		for _, rec := range recs {
			if s, ok := rec.(string); ok && s != "" {
				parts = append(parts, s)
			}
		}
		if len(parts) > 0 {
			feedback["next_practice"] = strings.Join(parts, " ")
		}
	}
	payload := map[string]any{
		"kind":                    kind,
		"recognized_text":         recognized,
		"scores":                  map[string]any{"overall": score},
		"feedback":                feedback,
		"pronunciation_breakdown": map[string]any{"words": []any{}},
		"metadata":                map[string]any{},
	}
	if kind == "pronunciation" {
		payload["target_text"] = expected
		payload["words"] = []any{}
	} else {
		payload["prompt"] = expected
		payload["recording"] = map[string]any{"replay_available": false}
	}
	return payload
}

func (r *Runtime) withHTTPGuards(next http.Handler, requireOrigin bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.setSecurityHeaders(w)
		if req.Method == http.MethodOptions {
			r.handlePreflight(w, req)
			return
		}
		if requireOrigin && !r.validRequestOrigin(req) {
			writeHTTPError(w, http.StatusForbidden, "ORIGIN_FORBIDDEN", "request origin is not allowed")
			return
		}
		if !r.applyCORS(w, req) {
			writeHTTPError(w, http.StatusForbidden, "ORIGIN_FORBIDDEN", "request origin is not allowed")
			return
		}
		if req.Method == http.MethodPost {
			req.Body = http.MaxBytesReader(w, req.Body, r.cfg.MaxAudioBytes+1024*1024)
		}
		next.ServeHTTP(w, req)
	})
}

func (r *Runtime) requireHTTPAuth(w http.ResponseWriter, req *http.Request) bool {
	if !r.httpAuthConfigured() {
		writeHTTPError(w, http.StatusServiceUnavailable, "AUTH_NOT_CONFIGURED", "authentication is not configured")
		return false
	}
	username, password, ok := req.BasicAuth()
	if !ok || !r.validHTTPBasicCredentials(username, password) {
		w.Header().Set("WWW-Authenticate", `Basic realm="pronunciation", charset="UTF-8"`)
		writeHTTPError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid username or password")
		return false
	}
	return true
}

func (r *Runtime) httpAuthConfigured() bool {
	return r.cfg.AuthUsername != "" && validSHA256Hex(r.cfg.AuthPasswordSHA256)
}

func (r *Runtime) validHTTPBasicCredentials(username, password string) bool {
	if !r.httpAuthConfigured() {
		return false
	}
	passwordHash := sha256.Sum256([]byte(password))
	passwordHashHex := hex.EncodeToString(passwordHash[:])
	usernameOK := subtle.ConstantTimeCompare([]byte(username), []byte(r.cfg.AuthUsername)) == 1
	passwordOK := subtle.ConstantTimeCompare([]byte(passwordHashHex), []byte(r.cfg.AuthPasswordSHA256)) == 1
	return usernameOK && passwordOK
}

func (r *Runtime) setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Permissions-Policy", "camera=(), geolocation=(), payment=(), usb=(), serial=()")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; media-src 'self' blob:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	if r.cfg.HTTPRequireHTTPS {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}
}

func (r *Runtime) handlePreflight(w http.ResponseWriter, req *http.Request) {
	r.setSecurityHeaders(w)
	if !r.applyCORS(w, req) {
		writeHTTPError(w, http.StatusForbidden, "ORIGIN_FORBIDDEN", "request origin is not allowed")
		return
	}
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	w.Header().Set("Access-Control-Max-Age", "600")
	w.WriteHeader(http.StatusNoContent)
}

func (r *Runtime) applyCORS(w http.ResponseWriter, req *http.Request) bool {
	origin := strings.TrimSpace(req.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	if !r.originAllowed(origin) {
		return false
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Credentials", "true")
	w.Header().Add("Vary", "Origin")
	return true
}

func (r *Runtime) validRequestOrigin(req *http.Request) bool {
	origin := strings.TrimSpace(req.Header.Get("Origin"))
	if origin != "" {
		return r.originAllowed(origin)
	}
	referer := strings.TrimSpace(req.Header.Get("Referer"))
	if referer != "" {
		return r.originAllowed(referer)
	}
	return true
}

func (r *Runtime) originAllowed(origin string) bool {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if origin == "" {
		return true
	}
	for _, allowed := range r.cfg.HTTPAllowedOrigins {
		if origin == strings.TrimRight(allowed, "/") {
			return true
		}
	}
	return false
}

func (r *Runtime) httpUIHandler() http.Handler {
	dir := r.cfg.HTTPUIDir
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !r.requireHTTPAuth(w, req) {
			return
		}
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use GET")
			return
		}
		if dir == "" {
			writeHTTPError(w, http.StatusNotFound, "UI_NOT_CONFIGURED", "web UI directory is not configured")
			return
		}
		clean := filepath.Clean("/" + req.URL.Path)
		path := filepath.Join(dir, strings.TrimPrefix(clean, "/"))
		if !pathWithinDir(dir, path) {
			writeHTTPError(w, http.StatusForbidden, "PATH_FORBIDDEN", "invalid UI path")
			return
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			path = filepath.Join(dir, "index.html")
			info, err = os.Stat(path)
		}
		if err != nil || info.IsDir() {
			writeHTTPError(w, http.StatusNotFound, "UI_NOT_FOUND", "web UI assets are not built")
			return
		}
		file, err := os.Open(path)
		if err != nil {
			writeHTTPError(w, http.StatusNotFound, "UI_NOT_FOUND", "web UI asset is not readable")
			return
		}
		defer file.Close()
		http.ServeContent(w, req, filepath.Base(path), info.ModTime(), file)
	})
}

func pathWithinDir(dir, path string) bool {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absDir, absPath)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../") && !filepath.IsAbs(rel)
}

func validSHA256Hex(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func writeHTTPError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, toolResponse{Success: false, Error: &toolError{Code: code, Message: redactSecrets(message)}})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
