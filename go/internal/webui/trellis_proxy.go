// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"
)

const defaultTrellisBaseURL = "http://192.168.100.103:7861"

func trellisBaseURL() string {
	for _, key := range []string{
		"TASTECODE_TRELLIS_API_BASE",
		"TASTECODE_TRELLIS_PUBLIC_API_BASE",
	} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return strings.TrimRight(value, "/")
		}
	}
	return defaultTrellisBaseURL
}

func (s *Server) handleTrellisProxy(w http.ResponseWriter, r *http.Request) {
	base, err := url.Parse(trellisBaseURL())
	if err != nil || base.Scheme == "" || base.Host == "" {
		http.Error(w, "TRELLIS proxy is not configured", http.StatusServiceUnavailable)
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(base)
	proxy.Transport = &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ResponseHeaderTimeout: 45 * time.Minute,
		IdleConnTimeout:       90 * time.Second,
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "TRELLIS upstream unavailable: "+err.Error(), http.StatusBadGateway)
	}
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.URL.Scheme = base.Scheme
		req.URL.Host = base.Host
		req.URL.Path = strings.TrimPrefix(r.URL.Path, "/api/trellis")
		if req.URL.Path == "" {
			req.URL.Path = "/"
		}
		req.Host = base.Host
	}
	proxy.ServeHTTP(w, r)
}
