// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import "net/http"

// Server.registerVLLMMonitorRoutes registers remote vLLM host monitoring routes.
func (s *Server) registerVLLMMonitorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/vllm/monitor/status", s.handleVLLMMonitorStatus)
}
