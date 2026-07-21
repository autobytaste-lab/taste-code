// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"
)

const defaultVietnameseTranscriberBaseURL = "http://192.168.100.103:8767"

func vietnameseTranscriberBaseURL() string {
	for _, key := range []string{
		"TASTECODE_VIETNAMESE_TRANSCRIBER_API_BASE",
		"TASTECODE_VIETNAMESE_TRANSCRIBER_PUBLIC_API_BASE",
	} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return strings.TrimRight(value, "/")
		}
	}
	return defaultVietnameseTranscriberBaseURL
}

func vietnameseTranscriberAPIKey() string {
	for _, key := range []string{
		"TASTECODE_VIETNAMESE_TRANSCRIBER_API_KEY",
		"TASTECODE_CODES_TRANSCRIBER_API_KEY",
		"TRANSCRIBE_API_KEY",
	} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return ""
}

func (s *Server) handleVietnameseTranscriberProxy(w http.ResponseWriter, r *http.Request) {
	base, err := url.Parse(vietnameseTranscriberBaseURL())
	if err != nil || base.Scheme == "" || base.Host == "" {
		http.Error(w, "Vietnamese transcriber proxy is not configured", http.StatusServiceUnavailable)
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(base)
	proxy.Transport = &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ResponseHeaderTimeout: 2 * time.Hour,
		IdleConnTimeout:       90 * time.Second,
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "Vietnamese transcriber upstream unavailable: "+err.Error(), http.StatusBadGateway)
	}
	proxy.ModifyResponse = func(resp *http.Response) error {
		if resp.StatusCode == http.StatusUnauthorized && vietnameseTranscriberAPIKey() == "" {
			_ = resp.Body.Close()
			message := "Vietnamese transcriber upstream requires a bearer token; configure TRANSCRIBE_API_KEY or TASTECODE_VIETNAMESE_TRANSCRIBER_API_KEY for the TasteCode runtime proxy."
			resp.StatusCode = http.StatusServiceUnavailable
			resp.Status = "503 Service Unavailable"
			resp.Header.Set("Content-Type", "text/plain; charset=utf-8")
			resp.Body = io.NopCloser(bytes.NewBufferString(message))
			resp.ContentLength = int64(len(message))
		}
		return nil
	}
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.URL.Scheme = base.Scheme
		req.URL.Host = base.Host
		req.URL.Path = strings.TrimPrefix(r.URL.Path, "/api/transcriber")
		if req.URL.Path == "" {
			req.URL.Path = "/"
		}
		req.Host = base.Host
		if token := vietnameseTranscriberAPIKey(); token != "" {
			// Do not forward a TasteCode runtime/session bearer token to the
			// transcriber. The upstream service expects its own API key.
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	proxy.ServeHTTP(w, r)
}
