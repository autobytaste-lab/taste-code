// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package webui provides HTTP security middleware for the TasteCode runtime API.
package webui

import (
	"crypto/subtle"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

// Security configuration constants
const (
	// DefaultMaxRequestBodySize is the maximum request body size in bytes (10 MB).
	DefaultMaxRequestBodySize = 10 * 1024 * 1024

	// MaxRequestBodySizeEnv is the environment variable to override the max body size.
	MaxRequestBodySizeEnv = "TASTECODE_MAX_REQUEST_BODY_SIZE"
)

// SecurityConfig holds the security-related configuration for the web UI server.
type SecurityConfig struct {
	// ContentSecurityPolicy is the Content-Security-Policy header value.
	// Empty means no CSP header is set.
	ContentSecurityPolicy string

	// StrictTransportSecurityMaxAge is the max-age for HSTS in seconds.
	// 0 or negative means no HSTS header is set.
	StrictTransportSecurityMaxAge int

	// RequireHTTPS when true redirects HTTP to HTTPS (requires TLS config).
	RequireHTTPS bool

	// FrameOptions is the X-Frame-Options header value.
	// Defaults to "DENY" if empty.
	FrameOptions string

	// ReferrerPolicy is the Referrer-Policy header value.
	// Defaults to "strict-origin-when-cross-origin" if empty.
	ReferrerPolicy string

	// ContentTypeOptions is the X-Content-Type-Options header value.
	// Defaults to "nosniff" if empty.
	ContentTypeOptions string

	// PermissionsPolicy is the Permissions-Policy header value.
	// Empty means no Permissions-Policy header is set.
	PermissionsPolicy string

	// CrossOriginOpenerPolicy is the Cross-Origin-Opener-Policy header value.
	// Empty means no Cross-Origin-Opener-Policy header is set.
	CrossOriginOpenerPolicy string

	// CrossOriginEmbedderPolicy is the Cross-Origin-Embedder-Policy header value.
	// Empty means no Cross-Origin-Embedder-Policy header is set.
	CrossOriginEmbedderPolicy string

	// CrossOriginResourcePolicy is the Cross-Origin-Resource-Policy header value.
	// Empty means no Cross-Origin-Resource-Policy header is set.
	CrossOriginResourcePolicy string

	// MaxRequestBodySize is the maximum request body size in bytes.
	// 0 means DefaultMaxRequestBodySize is used.
	MaxRequestBodySize int64
}

// DefaultSecurityConfig returns the default secure security configuration.
func DefaultSecurityConfig() SecurityConfig {
	return SecurityConfig{
		ContentSecurityPolicy:     defaultContentSecurityPolicy(),
		FrameOptions:              "DENY",
		ReferrerPolicy:            "strict-origin-when-cross-origin",
		ContentTypeOptions:        "nosniff",
		PermissionsPolicy:         "camera=(), microphone=(), geolocation=()",
		CrossOriginOpenerPolicy:   "same-origin-allow-popups",
		CrossOriginEmbedderPolicy: "",
		CrossOriginResourcePolicy: "same-origin",
		MaxRequestBodySize:        0, // will use DefaultMaxRequestBodySize
	}
}

// defaultSecurityConfigFromEnv reads security configuration from environment variables.
// It returns a SecurityConfig with sensible defaults that can be overridden by env vars.
func defaultSecurityConfigFromEnv() SecurityConfig {
	cfg := DefaultSecurityConfig()

	// Allow disabling CSP via env (e.g., for development)
	if v := strings.TrimSpace(os.Getenv("TASTECODE_CSP_DISABLED")); v == "1" || v == "true" {
		cfg.ContentSecurityPolicy = ""
	}

	// Custom CSP override
	if v := strings.TrimSpace(os.Getenv("TASTECODE_CSP")); v != "" && cfg.ContentSecurityPolicy != "" {
		cfg.ContentSecurityPolicy = v
	}

	// HSTS max-age from env (0 disables HSTS)
	if v := strings.TrimSpace(os.Getenv("TASTECODE_HSTS_MAX_AGE")); v != "" {
		var parsed int
		if _, err := fmt.Sscanf(v, "%d", &parsed); err == nil && parsed >= 0 {
			cfg.StrictTransportSecurityMaxAge = parsed
		}
	}

	// Require HTTPS redirect
	if v := strings.TrimSpace(os.Getenv("TASTECODE_REQUIRE_HTTPS")); v == "1" || v == "true" {
		cfg.RequireHTTPS = true
	}

	// Custom frame options
	if v := strings.TrimSpace(os.Getenv("TASTECODE_FRAME_OPTIONS")); v != "" {
		cfg.FrameOptions = v
	}

	// Custom referrer policy
	if v := strings.TrimSpace(os.Getenv("TASTECODE_REFERRER_POLICY")); v != "" {
		cfg.ReferrerPolicy = v
	}

	// Custom permissions policy
	if v := strings.TrimSpace(os.Getenv("TASTECODE_PERMISSIONS_POLICY")); v != "" {
		cfg.PermissionsPolicy = v
	}

	// Custom cross-origin opener policy
	if v := strings.TrimSpace(os.Getenv("TASTECODE_COOP")); v != "" {
		cfg.CrossOriginOpenerPolicy = v
	}

	// Custom cross-origin resource policy
	if v := strings.TrimSpace(os.Getenv("TASTECODE_CORP")); v != "" {
		cfg.CrossOriginResourcePolicy = v
	}

	// Request body size limit
	if v := strings.TrimSpace(os.Getenv(MaxRequestBodySizeEnv)); v != "" {
		var parsed int64
		if _, err := fmt.Sscanf(v, "%d", &parsed); err == nil && parsed > 0 {
			cfg.MaxRequestBodySize = parsed
		}
	}

	return cfg
}

// defaultContentSecurityPolicy returns a restrictive CSP for the TasteCode web UI.
// This CSP is designed to allow the Flutter web app to function while preventing XSS.
// The 'unsafe-eval' is required by Flutter web's dart2js output, and 'unsafe-inline'
// is needed for Flutter's style injection. We scope them tightly.
func defaultContentSecurityPolicy() string {
	// Flutter web requires:
	// - script-src 'unsafe-eval' (for dart2js compiled code)
	// - style-src 'unsafe-inline' (for Flutter's style injection)
	// - worker-src blob: (for service worker / isolate workers)
	// We restrict connect-src to self and the API server.
	apiHost := "http://127.0.0.1:8765"
	if v := strings.TrimSpace(os.Getenv("TASTECODE_PUBLIC_BASE_URL")); v != "" {
		apiHost = v
	}
	return fmt.Sprintf(
		"default-src 'self'; "+
			"script-src 'self' 'unsafe-eval' 'unsafe-inline'; "+
			"style-src 'self' 'unsafe-inline'; "+
			"img-src 'self' data: blob: https:; "+
			"font-src 'self' data:; "+
			"connect-src 'self' %s ws: wss:; "+
			"worker-src 'self' blob:; "+
			"frame-ancestors 'none'; "+
			"form-action 'self'; "+
			"base-uri 'self'; "+
			"object-src 'none'",
		apiHost,
	)
}

// withSecurityHeaders adds security-related HTTP headers to every response.
func withSecurityHeaders(cfg SecurityConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Content-Security-Policy
			if cfg.ContentSecurityPolicy != "" {
				w.Header().Set("Content-Security-Policy", cfg.ContentSecurityPolicy)
			}

			// Strict-Transport-Security (only for HTTPS responses)
			if cfg.StrictTransportSecurityMaxAge > 0 && r.TLS != nil {
				hstsValue := fmt.Sprintf("max-age=%d; includeSubDomains; preload", cfg.StrictTransportSecurityMaxAge)
				w.Header().Set("Strict-Transport-Security", hstsValue)
			}

			// X-Frame-Options
			frameOpts := cfg.FrameOptions
			if frameOpts == "" {
				frameOpts = "DENY"
			}
			w.Header().Set("X-Frame-Options", frameOpts)

			// X-Content-Type-Options
			ctOpts := cfg.ContentTypeOptions
			if ctOpts == "" {
				ctOpts = "nosniff"
			}
			w.Header().Set("X-Content-Type-Options", ctOpts)

			// Referrer-Policy
			refPolicy := cfg.ReferrerPolicy
			if refPolicy == "" {
				refPolicy = "strict-origin-when-cross-origin"
			}
			w.Header().Set("Referrer-Policy", refPolicy)

			// Permissions-Policy
			if cfg.PermissionsPolicy != "" {
				w.Header().Set("Permissions-Policy", cfg.PermissionsPolicy)
			}

			// Cross-Origin-Opener-Policy
			if cfg.CrossOriginOpenerPolicy != "" {
				w.Header().Set("Cross-Origin-Opener-Policy", cfg.CrossOriginOpenerPolicy)
			}

			// Cross-Origin-Embedder-Policy
			if cfg.CrossOriginEmbedderPolicy != "" {
				w.Header().Set("Cross-Origin-Embedder-Policy", cfg.CrossOriginEmbedderPolicy)
			}

			// Cross-Origin-Resource-Policy
			if cfg.CrossOriginResourcePolicy != "" {
				w.Header().Set("Cross-Origin-Resource-Policy", cfg.CrossOriginResourcePolicy)
			}

			next.ServeHTTP(w, r)
		})
	}
}

// withRequestBodyLimit wraps an http.Handler and limits the request body size.
// This prevents large payload attacks on the API.
func withRequestBodyLimit(maxBytes int64) func(http.Handler) http.Handler {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxRequestBodySize
	}

	// Allow env override
	if v := strings.TrimSpace(os.Getenv(MaxRequestBodySizeEnv)); v != "" {
		var parsed int64
		if _, err := fmt.Sscanf(v, "%d", &parsed); err == nil && parsed > 0 {
			maxBytes = parsed
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Only limit API request bodies, not static file requests
			if strings.HasPrefix(r.URL.Path, "/api/") && (r.Method == "POST" || r.Method == "PUT" || r.Method == "PATCH") {
				r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// enforceContentType validates that POST/PUT/PATCH requests to /api/ have
// an appropriate Content-Type header. This prevents MIME-type confusion attacks.
func enforceContentType(allowedTypes ...string) func(http.Handler) http.Handler {
	if len(allowedTypes) == 0 {
		allowedTypes = []string{"application/json", "multipart/form-data", "text/plain"}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") && (r.Method == "POST" || r.Method == "PUT" || r.Method == "PATCH") {
				contentType := strings.TrimSpace(r.Header.Get("Content-Type"))
				if contentType == "" {
					// Allow empty Content-Type for requests with no body (e.g., GET-like POSTs)
					next.ServeHTTP(w, r)
					return
				}
				// Strip charset and boundary parameters for comparison
				baseType := contentType
				if idx := strings.IndexByte(baseType, ';'); idx >= 0 {
					baseType = strings.TrimSpace(baseType[:idx])
				}
				allowed := false
				for _, allowedType := range allowedTypes {
					if strings.EqualFold(baseType, allowedType) ||
						strings.HasPrefix(strings.ToLower(baseType), strings.ToLower(allowedType)) {
						allowed = true
						break
					}
				}
				if !allowed {
					writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{
						"error": fmt.Sprintf("unsupported Content-Type: %s", contentType),
					})
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// withHTTPSRedirect redirects HTTP requests to HTTPS when the server is
// configured with TLS. It checks the X-Forwarded-Proto header for offloaded TLS.
func withHTTPSRedirect(cfg SecurityConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if cfg.RequireHTTPS {
				// Check if the request is already HTTPS
				isHTTPS := r.TLS != nil
				if !isHTTPS {
					// Check for proxy-forwarded protocol
					fwdProto := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")))
					if fwdProto == "https" {
						isHTTPS = true
					}
				}
				if !isHTTPS {
					// Redirect to HTTPS
					host := r.Host
					// Strip port if redirecting to 443
					redirectURL := "https://" + host + r.URL.RequestURI()
					http.Redirect(w, r, redirectURL, http.StatusMovedPermanently)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// withTLSConfig wraps a TLS listener-level configuration marker.
// This is a helper for the server config, not a middleware function.
type TLSConfig struct {
	// CertFile is the path to the TLS certificate PEM file.
	CertFile string
	// KeyFile is the path to the TLS private key PEM file.
	KeyFile string
	// MinVersion is the minimum TLS version (e.g., "1.2" or "1.3").
	// Defaults to TLS 1.2 if empty.
	MinVersion string
}

// TLSConfigFromEnv reads TLS configuration from environment variables.
func TLSConfigFromEnv() (TLSConfig, bool) {
	certFile := strings.TrimSpace(os.Getenv("TASTECODE_TLS_CERT_FILE"))
	keyFile := strings.TrimSpace(os.Getenv("TASTECODE_TLS_KEY_FILE"))
	if certFile == "" || keyFile == "" {
		return TLSConfig{}, false
	}
	minVersion := strings.TrimSpace(os.Getenv("TASTECODE_TLS_MIN_VERSION"))
	if minVersion == "" {
		minVersion = "1.2"
	}
	return TLSConfig{
		CertFile:   certFile,
		KeyFile:    keyFile,
		MinVersion: minVersion,
	}, true
}

// SecureCompare performs a constant-time comparison of two strings.
// Returns true if they are equal.
func SecureCompare(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// SafeResponseWriter wraps http.ResponseWriter to prevent accidental header
// writes after the status code has been sent.
type SafeResponseWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

// WriteHeader implements http.ResponseWriter.WriteHeader with safety checks.
func (s *SafeResponseWriter) WriteHeader(code int) {
	if s.wroteHeader {
		return
	}
	s.wroteHeader = true
	s.ResponseWriter.WriteHeader(code)
}

// Write implements http.ResponseWriter.Write with safety checks.
func (s *SafeResponseWriter) Write(b []byte) (int, error) {
	if !s.wroteHeader {
		s.WriteHeader(http.StatusOK)
	}
	return s.ResponseWriter.Write(b)
}

// withBodyReadLimitReader wraps the request body with a MaxBytesReader for
// additional safety beyond the middleware-level limit.
func withBodyReadLimitReader(r *http.Request, maxBytes int64) io.ReadCloser {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxRequestBodySize
	}
	return http.MaxBytesReader(nil, r.Body, maxBytes)
}
