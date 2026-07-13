// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"net/http"
	httppprof "net/http/pprof"
	"strings"
)

// Server.handleRuntimePprof implements the handle runtime pprof operation for the Server receiver.
func (s *Server) handleRuntimePprof(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(s.cfg.RuntimePprofToken) == "" || bearerToken(r) != strings.TrimSpace(s.cfg.RuntimePprofToken) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	suffix := strings.TrimPrefix(r.URL.Path, "/admin/runtime/debug/pprof")
	switch suffix {
	case "", "/":
		httppprof.Index(w, r)
	case "/cmdline":
		httppprof.Cmdline(w, r)
	case "/profile":
		httppprof.Profile(w, r)
	case "/symbol":
		httppprof.Symbol(w, r)
	case "/trace":
		httppprof.Trace(w, r)
	default:
		httppprof.Handler(strings.TrimPrefix(suffix, "/")).ServeHTTP(w, r)
	}
}
