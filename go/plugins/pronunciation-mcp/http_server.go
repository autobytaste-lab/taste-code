package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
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
	mux.Handle("/v1/learning/pronunciation/speech", r.withHTTPGuards(http.HandlerFunc(r.httpLearningSpeechHandler), true))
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

// httpLearningSpeechHandler proxies TTS requests to the Python learning API.
func (r *Runtime) httpLearningSpeechHandler(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST")
		return
	}
	if !r.requireHTTPAuth(w, req) {
		return
	}
	targetURL := r.learningAPIURL("/v1/learning/pronunciation/speech")
	if targetURL == "" {
		writeHTTPError(w, http.StatusServiceUnavailable, "LEARNING_API_UNCONFIGURED", "learning API URL is not configured")
		return
	}
	proxyReq, err := http.NewRequestWithContext(req.Context(), http.MethodPost, targetURL, req.Body)
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "PROXY_CREATE_FAILED", err.Error())
		return
	}
	proxyReq.Header.Set("Content-Type", "application/json")
	httpClient := &http.Client{Timeout: r.cfg.HTTPTimeout}
	resp, err := httpClient.Do(proxyReq)
	if err != nil {
		writeHTTPError(w, http.StatusBadGateway, "LEARNING_API_UNREACHABLE", err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		writeHTTPError(w, resp.StatusCode, "SPEECH_FAILED", strings.TrimSpace(string(body)))
		return
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "audio/wav"
	}
	audio, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "AUDIO_READ_FAILED", err.Error())
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(audio)
}

func (r *Runtime) learningAPIURL(path string) string {
	base := strings.TrimSpace(r.cfg.ModelURL)
	if base == "" {
		base = strings.TrimSpace(r.cfg.LocalAPIURL)
	}
	if base == "" {
		return ""
	}
	base = strings.TrimSuffix(base, "/transcribe")
	base = strings.TrimSuffix(base, "/")
	return base + path
}

func (r *Runtime) httpLearningAudioCheckHandler(w http.ResponseWriter, req *http.Request, kind string) {
	if req.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST")
		return
	}
	// Proxy the multipart request directly to the Python learning API,
	// which returns the rich PronunciationCheckResponse with full
	// scores, teacher_notes, word-level IPA/phoneme data, etc.
	targetURL := r.learningAPIURL("/v1/learning/" + kind + "/check")
	if targetURL == "" {
		writeHTTPError(w, http.StatusServiceUnavailable, "LEARNING_API_UNCONFIGURED", "learning API URL is not configured")
		return
	}
	defer req.Body.Close()
	proxyReq, err := http.NewRequestWithContext(req.Context(), http.MethodPost, targetURL, req.Body)
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "PROXY_CREATE_FAILED", err.Error())
		return
	}
	proxyReq.Header.Set("Content-Type", req.Header.Get("Content-Type"))
	httpClient := &http.Client{Timeout: r.cfg.HTTPTimeout}
	resp, err := httpClient.Do(proxyReq)
	if err != nil {
		writeHTTPError(w, http.StatusBadGateway, "LEARNING_API_UNREACHABLE", err.Error())
		return
	}
	defer resp.Body.Close()
	// Relay the Python learning API response directly to the frontend.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "RESPONSE_READ_FAILED", err.Error())
		return
	}
	if resp.StatusCode != http.StatusOK {
		writeHTTPError(w, resp.StatusCode, "LEARNING_CHECK_FAILED", strings.TrimSpace(string(body)))
		return
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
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
		// For static asset requests, only send the 401 header with no body
		// to avoid browser MIME type errors (e.g., application/json for .css).
		if isStaticAssetPath(req.URL.Path) {
			w.WriteHeader(http.StatusUnauthorized)
		} else {
			writeHTTPError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid username or password")
		}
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
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' https://static.cloudflareinsights.com; style-src 'self' 'unsafe-inline'; img-src 'self' data:; media-src 'self' blob:; connect-src 'self' https://cloudflareinsights.com; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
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
	// Allow same-origin requests (browser may send Origin header
	// when HTML tags use the "crossorigin" attribute).
	if r.isSameOrigin(origin, req) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Add("Vary", "Origin")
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
		if r.isSameOrigin(origin, req) {
			return true
		}
		return r.originAllowed(origin)
	}
	referer := strings.TrimSpace(req.Header.Get("Referer"))
	if referer != "" {
		if r.isSameOrigin(referer, req) {
			return true
		}
		return r.originAllowed(referer)
	}
	return true
}

func (r *Runtime) isSameOrigin(url string, req *http.Request) bool {
	scheme := "http"
	if req.TLS != nil {
		scheme = "https"
	} else if fp := req.Header.Get("X-Forwarded-Proto"); fp == "https" {
		scheme = "https"
	}
	expected := fmt.Sprintf("%s://%s", scheme, req.Host)
	if url == expected {
		return true
	}
	expectedWithSlash := expected + "/"
	return strings.HasPrefix(url, expectedWithSlash)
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

// isStaticAssetPath returns true for request paths that look like
// static web assets (e.g., .css, .js, .png, .svg, .ico, .woff2).
// These are returned without a JSON body on 401 to avoid MIME type
// errors in the browser (e.g., application/json for a .css request).
func isStaticAssetPath(path string) bool {
	switch filepath.Ext(path) {
	case ".css", ".js", ".mjs", ".ts", ".tsx",
		".png", ".jpg", ".jpeg", ".gif", ".svg", ".ico", ".webp",
		".woff", ".woff2", ".ttf", ".eot",
		".json", ".map",
		".html", ".htm":
		return true
	}
	return false
}

func writeHTTPError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, toolResponse{Success: false, Error: &toolError{Code: code, Message: redactSecrets(message)}})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
